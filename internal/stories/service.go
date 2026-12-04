package stories

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/diegovhdev/yortale/internal/auth"
)

const (
	explorePageSize = 20
	// maxFilterTags limita cuántos tags se usan en cada filtro de explorar (incluir y excluir).
	maxFilterTags = 10
	// maxTagSuggestions es cuántas sugerencias se ofrecen mientras el autor escribe un tag.
	maxTagSuggestions = 10
	maxChapterRunes   = 200_000
	// minPublishWords es lo mínimo que debe tener un capítulo para publicarse (HU6), para que
	// no se publiquen avances de una línea. Un borrador puede guardarse más corto.
	minPublishWords = 100
	// minSynopsisWords es lo mínimo que debe tener la sinopsis para publicar la historia (ver
	// synopsisError). Los borradores pueden tenerla más corta o vacía.
	minSynopsisWords = 20
	// maxSlugAttempts limita cuántos sufijos (-2, -3...) se prueban si el autor repite título.
	maxSlugAttempts = 50
	// cacheTTL es cuánto se guardan en memoria los géneros y los idiomas. Lo que cambia un
	// administrador se ve al momento (ver cached.reset); lo cambiado a mano en la base de
	// datos, en unos minutos sin reiniciar el servidor.
	cacheTTL = 10 * time.Minute
	// newestTTL es cuánto se guardan las novedades de la columna lateral, que salen en casi
	// todas las páginas. Crear, editar o borrar una historia las recarga al momento; ocultarla
	// por moderación, en como mucho este tiempo.
	newestTTL = time.Minute
)

type storyStore interface {
	Create(ctx context.Context, p StoryParams) (Story, error)
	Update(ctx context.Context, id int64, p StoryParams) (story Story, oldCover string, err error)
	Get(ctx context.Context, id int64) (Story, error)
	ListPublished(ctx context.Context, f ExploreFilter, limit, offset int) ([]Story, error)
	ListByAuthor(ctx context.Context, authorID int64) ([]Story, error)
	ListPublishedByAuthor(ctx context.Context, authorID int64) ([]Story, error)
	ListPublishedByIDs(ctx context.Context, ids []int64) ([]Story, error)
	Delete(ctx context.Context, id, authorID int64) (coverURL string, err error)
	ListGenres(ctx context.Context) ([]Genre, error)
	CreateGenre(ctx context.Context, g Genre) error
	UpdateGenre(ctx context.Context, g Genre) error
	GetTag(ctx context.Context, slug string) (Tag, error)
	SuggestTags(ctx context.Context, slug string, limit int) ([]Tag, error)
	RecordRead(ctx context.Context, userID, storyID, chapterID int64) error
}

type chapterStore interface {
	ListByStory(ctx context.Context, storyID int64, includeDrafts bool) ([]Chapter, error)
	ListForReading(ctx context.Context, storyID, chapterID int64, includeDrafts bool) ([]Chapter, error)
	Get(ctx context.Context, id int64) (Chapter, error)
	Create(ctx context.Context, storyID int64, p ChapterParams) (Chapter, error)
	Update(ctx context.Context, id int64, p ChapterParams) (Chapter, error)
	Delete(ctx context.Context, id int64) error
	Move(ctx context.Context, id int64, delta int) error
}

type languageStore interface {
	List(ctx context.Context) ([]Language, error)
	Create(ctx context.Context, l Language) error
	Update(ctx context.Context, l Language) error
}

// authorStore busca a los autores para su perfil público. Lo cumple *auth.Service.
type authorStore interface {
	UserByUsername(ctx context.Context, username string) (auth.User, error)
}

// Notifier avisa a los seguidores de un autor cuando publica una historia. Lo cumple
// *notifications.Service, que solo avisa si la historia ya está publicada y visible, y como
// mucho una vez por historia y seguidor, así que se puede llamar de más. No devuelve error porque
// un aviso fallido no debe impedir publicar.
type Notifier interface {
	StoryPublished(ctx context.Context, storyID int64)
}

type Service struct {
	stories   storyStore
	chapters  chapterStore
	languages languageStore
	authors   authorStore
	covers    CoverStore // nil si no hay servicio de imágenes configurado
	notifier  Notifier   // nil: no se avisa a nadie (en las pruebas)

	genreCache    cached[Genre]
	languageCache cached[Language]
	newestCache   cached[Story]
}

// NewService crea el servicio. covers puede ser nil: entonces las historias se guardan sin
// portada y el formulario no ofrece subirla.
func NewService(stories storyStore, chapters chapterStore, languages languageStore, authors authorStore, covers CoverStore) *Service {
	return &Service{stories: stories, chapters: chapters, languages: languages, authors: authors, covers: covers,
		newestCache: cached[Story]{ttl: newestTTL}}
}

// SetNotifier hace que el servicio avise a los seguidores del autor al publicar una historia.
func (s *Service) SetNotifier(n Notifier) { s.notifier = n }

// notifyIfFirstPublished avisa a los seguidores del autor si before (la historia antes del
// cambio) aún no se había publicado nunca y el cambio la publica. published dice si el cambio
// puede haberla publicado (un capítulo publicado, o salir del borrador).
func (s *Service) notifyIfFirstPublished(ctx context.Context, before Story, published bool) {
	if published && before.PublishedAt == nil && s.notifier != nil {
		s.notifier.StoryPublished(ctx, before.ID)
	}
}

// CoversEnabled dice si se pueden subir portadas.
func (s *Service) CoversEnabled() bool { return s.covers != nil }

// cached guarda en memoria una lista que cambia poco (géneros, idiomas) durante ttl, o
// cacheTTL si ttl es cero.
type cached[T any] struct {
	mu      sync.Mutex
	ttl     time.Duration
	items   []T
	expires time.Time
}

// get devuelve la lista desde la memoria, o la carga con load si no está o ya caducó. Cada
// llamada recibe su propia copia, así que puede modificarla.
func (c *cached[T]) get(ctx context.Context, load func(context.Context) ([]T, error)) ([]T, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.items == nil || time.Now().After(c.expires) {
		items, err := load(ctx)
		if err != nil {
			return nil, err
		}
		ttl := c.ttl
		if ttl == 0 {
			ttl = cacheTTL
		}
		c.items, c.expires = items, time.Now().Add(ttl)
	}
	return slices.Clone(c.items), nil
}

// reset hace que la próxima llamada a get vuelva a cargar la lista.
func (c *cached[T]) reset() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.items = nil
}

func isAuthor(user *auth.User, s Story) bool {
	return user != nil && user.ID == s.AuthorID
}

func isStaff(user *auth.User) bool {
	return user != nil && user.IsStaff()
}

// ---------- Historias ----------

// StoryInput son los valores del formulario de historia, tal como llegan.
type StoryInput struct {
	Title         string
	Synopsis      string
	Kind          string
	GenreIDs      []string // en el orden en que se muestran; los vacíos se ignoran
	Language      string
	ContentRating string
	Warnings      []string
	Tags          []string     // nombres, uno por valor o varios separados por comas
	Status        string       // se ignora al crear: toda historia empieza como borrador
	Cover         *CoverUpload // la imagen elegida; nil si no se eligió ninguna
	RemoveCover   bool         // al editar, quitar la portada (si además se elige una, gana la nueva)
}

// Genres devuelve todos los géneros, activos o no, desde la memoria mientras no pase cacheTTL
// o un administrador cambie alguno.
func (s *Service) Genres(ctx context.Context) ([]Genre, error) {
	return s.genreCache.get(ctx, s.stories.ListGenres)
}

// Languages devuelve todos los idiomas, activos o no, desde la memoria mientras no pase
// cacheTTL o un administrador cambie alguno.
func (s *Service) Languages(ctx context.Context) ([]Language, error) {
	return s.languageCache.get(ctx, s.languages.List)
}

// Create valida los datos y crea la historia como borrador. Devuelve auth.ValidationErrors si hay errores.
func (s *Service) Create(ctx context.Context, authorID int64, in StoryInput) (Story, error) {
	in.Status = StatusDraft
	p, err := s.validateStory(ctx, in, Story{})
	var verrs auth.ValidationErrors
	if err != nil && !errors.As(err, &verrs) {
		return Story{}, err
	}
	cover := s.checkCover(in.Cover, &verrs)
	if len(verrs) > 0 {
		return Story{}, verrs
	}

	p.AuthorID = authorID
	if p.CoverURL, err = s.uploadCover(ctx, cover); err != nil {
		return Story{}, err
	}
	story, err := saveWithUniqueSlug(Slugify(p.Title), func(slug string) (Story, error) {
		p.Slug = slug
		return s.stories.Create(ctx, p)
	})
	if err != nil {
		s.deleteCover(ctx, p.CoverURL)
		return Story{}, err
	}
	s.newestCache.reset()
	return story, nil
}

// Update valida los datos y actualiza la historia, que debe ser del autor.
// El slug solo se recalcula si cambia el título; los enlaces viejos siguen funcionando
// porque la historia se busca por id y se redirige a la URL nueva.
func (s *Service) Update(ctx context.Context, authorID, id int64, in StoryInput) (Story, error) {
	current, err := s.ForAuthor(ctx, authorID, id)
	if err != nil {
		return Story{}, err
	}
	p, err := s.validateStory(ctx, in, current)
	var verrs auth.ValidationErrors
	if err != nil && !errors.As(err, &verrs) {
		return Story{}, err
	}
	if p.Status != StatusDraft && current.ChapterCount == 0 {
		if verrs == nil {
			verrs = auth.ValidationErrors{}
		}
		verrs["status"] = "Publica al menos un capítulo antes de sacar la historia del borrador."
	}
	cover := s.checkCover(in.Cover, &verrs)
	if len(verrs) > 0 {
		return Story{}, verrs
	}

	p.AuthorID = authorID
	p.ChangeCover = cover != nil || in.RemoveCover
	if p.CoverURL, err = s.uploadCover(ctx, cover); err != nil {
		return Story{}, err
	}
	save := func(slug string) (Story, error) {
		p.Slug = slug
		story, oldCover, err := s.stories.Update(ctx, id, p)
		if err == nil && p.ChangeCover && oldCover != p.CoverURL {
			s.deleteCover(ctx, oldCover)
		}
		return story, err
	}
	var story Story
	if p.Title == current.Title {
		story, err = save(current.Slug)
	} else {
		story, err = saveWithUniqueSlug(Slugify(p.Title), save)
	}
	if err != nil {
		s.deleteCover(ctx, p.CoverURL)
		return Story{}, err
	}
	s.newestCache.reset()
	s.notifyIfFirstPublished(ctx, current, p.Status != StatusDraft)
	return story, nil
}

// checkCover comprueba la imagen elegida y devuelve sus bytes, o nil si no se eligió ninguna o
// no sirve (entonces deja el motivo en verrs, que crea si hace falta).
func (s *Service) checkCover(c *CoverUpload, verrs *auth.ValidationErrors) []byte {
	if c == nil {
		return nil
	}
	msg := "Ahora mismo no se pueden subir portadas. Guarda la historia sin ella y añádela más tarde."
	var data []byte
	if s.covers != nil {
		data, msg = readCover(c)
	}
	if msg != "" {
		if *verrs == nil {
			*verrs = auth.ValidationErrors{}
		}
		(*verrs)[coverField] = msg
		return nil
	}
	return data
}

// uploadCover sube la portada ya comprobada y devuelve su URL ("" si no hay). Si el servicio de
// imágenes falla, el error va al campo de la portada, para que el autor pueda reintentar o
// guardar sin ella sin perder lo demás.
func (s *Service) uploadCover(ctx context.Context, data []byte) (string, error) {
	if data == nil {
		return "", nil
	}
	url, err := s.covers.Upload(ctx, coverDir, data, storedCoverWidth, storedCoverHeight)
	if err != nil {
		slog.Error("subir portada", "err", err)
		return "", auth.ValidationErrors{coverField: "No pudimos subir la portada. Inténtalo de nuevo en un momento, o guarda la historia sin ella."}
	}
	return url, nil
}

// deleteCover borra una portada que ya no se usa. Si falla solo se registra: la historia ya
// está guardada, y una imagen huérfana no se ve en ningún sitio.
func (s *Service) deleteCover(ctx context.Context, url string) {
	if url == "" || s.covers == nil {
		return
	}
	// Se borra aunque el autor haya cerrado la página: la historia ya no apunta a la imagen.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 15*time.Second)
	defer cancel()
	if err := s.covers.Delete(ctx, url); err != nil {
		slog.Error("borrar portada", "url", url, "err", err)
	}
}

// saveWithUniqueSlug prueba base, base-2, base-3... hasta que el slug no choque con otra
// historia del mismo autor (UNIQUE (author_id, slug)).
func saveWithUniqueSlug(base string, save func(slug string) (Story, error)) (Story, error) {
	for i := 1; i <= maxSlugAttempts; i++ {
		slug := base
		if i > 1 {
			slug = fmt.Sprintf("%s-%d", base, i)
		}
		story, err := save(slug)
		if !errors.Is(err, ErrSlugTaken) {
			return story, err
		}
	}
	return Story{}, fmt.Errorf("no se encontró un slug libre para %q", base)
}

// validateStory comprueba los datos de la historia. current es como está guardada (vacía al
// crearla): su idioma y sus géneros se aceptan aunque un administrador los haya desactivado.
func (s *Service) validateStory(ctx context.Context, in StoryInput, current Story) (StoryParams, error) {
	p := StoryParams{
		Title:         strings.TrimSpace(in.Title),
		Synopsis:      normalizeText(in.Synopsis),
		Kind:          in.Kind,
		Language:      in.Language,
		ContentRating: in.ContentRating,
		Status:        in.Status,
	}

	errs := auth.ValidationErrors{}
	switch n := utf8.RuneCountInString(p.Title); {
	case n == 0:
		errs["title"] = "Escribe un título."
	case n > 200:
		errs["title"] = "El título no puede tener más de 200 caracteres."
	}
	if utf8.RuneCountInString(p.Synopsis) > 4000 {
		errs["synopsis"] = "La sinopsis no puede tener más de 4000 caracteres."
	} else if p.Status != StatusDraft {
		if msg := synopsisError(p.Synopsis); msg != "" {
			errs["synopsis"] = msg
		}
	}
	if !validOption(Kinds, p.Kind) {
		errs["kind"] = "Elige si la historia es original o un fanfic."
	}
	if !validOption(ContentRatings, p.ContentRating) {
		errs["content_rating"] = "Elige una clasificación de la lista."
	}
	if !validOption(Statuses, p.Status) {
		errs["status"] = "Elige un estado de la lista."
	}

	validateWarnings(in.Warnings, &p, errs)
	validateTags(in.Tags, &p, errs)
	if err := s.validateGenres(ctx, in.GenreIDs, genreIDs(current.Genres), &p, errs); err != nil {
		return StoryParams{}, err
	}
	langs, err := s.Languages(ctx)
	if err != nil {
		return StoryParams{}, err
	}
	if !validOption(languageOptions(langs, current.Language), p.Language) {
		errs["language"] = "Elige un idioma de la lista."
	}

	if len(errs) > 0 {
		return p, errs
	}
	return p, nil
}

// synopsisError explica por qué la sinopsis no basta para publicar la historia, o devuelve ""
// si basta. Un borrador puede guardarse con cualquier sinopsis: el mínimo se pide cuando la
// historia va a verse, al sacarla del borrador desde su formulario (validateStory) o al
// publicar su primer capítulo (publishBlocker).
func synopsisError(synopsis string) string {
	switch words := countWords(synopsis); {
	case words == 0:
		return fmt.Sprintf("Para publicar la historia, escribe una sinopsis de al menos %d palabras.", minSynopsisWords)
	case words < minSynopsisWords:
		return fmt.Sprintf("Para publicar la historia, la sinopsis necesita al menos %d palabras (tiene %d), "+
			"para que los lectores sepan de qué trata.", minSynopsisWords, words)
	}
	return ""
}

// publishBlocker explica por qué un capítulo de la historia no puede publicarse todavía, o
// devuelve "" si puede. Solo afecta a los borradores: publicar un capítulo saca la historia del
// borrador (touchStory), así que antes debe tener una sinopsis suficiente.
func publishBlocker(story Story) string {
	if !story.IsDraft() {
		return ""
	}
	return synopsisError(story.Synopsis)
}

// downgradeIfBlocked convierte la publicación en un borrador si la historia aún no puede
// publicarse: el autor no pierde lo que escribió, y el handler le explica qué falta al ver que
// pidió publicar y el capítulo no quedó publicado (ver Handler.chapterSaved).
func downgradeIfBlocked(story Story, p *ChapterParams) {
	if p.Publish && publishBlocker(story) != "" {
		p.Publish = false
	}
}

// validateGenres pasa a p.GenreIDs los géneros elegidos, en el orden en que llegan: con JS, el
// orden en que el autor los marcó; sin JS, el alfabético del formulario. Los vacíos se ignoran.
// Todos los errores van al campo genres.
// keep son los géneros que la historia ya tiene, que se aceptan aunque estén inactivos.
func (s *Service) validateGenres(ctx context.Context, ids []string, keep []int16, p *StoryParams, errs auth.ValidationErrors) error {
	var genres []Genre
	for _, raw := range ids {
		if raw == "" {
			continue
		}
		id, err := strconv.ParseInt(raw, 10, 16)
		if err != nil {
			errs[genresField] = "Elige géneros de la lista."
			continue
		}
		if genres == nil {
			if genres, err = s.Genres(ctx); err != nil {
				return err
			}
			genres = selectableGenres(genres, keep)
		}
		genreID := int16(id)
		switch {
		case !hasGenre(genres, genreID):
			errs[genresField] = "Elige géneros de la lista."
		case slices.Contains(p.GenreIDs, genreID):
			errs[genresField] = "No repitas géneros."
		default:
			p.GenreIDs = append(p.GenreIDs, genreID)
		}
	}
	if len(p.GenreIDs) > maxGenres {
		errs[genresField] = fmt.Sprintf("Elige como máximo %d géneros.", maxGenres)
	}
	return nil
}

// validateWarnings pasa a p.Warnings las advertencias marcadas, sin repetir y en el orden de
// ContentWarnings. Los vacíos se ignoran. Todos los errores van al campo warnings.
func validateWarnings(values []string, p *StoryParams, errs auth.ValidationErrors) {
	for _, v := range values {
		if v != "" && !validWarning(v) {
			errs[warningsField] = "Elige advertencias de la lista."
			return
		}
	}
	for _, w := range ContentWarnings {
		if slices.Contains(values, w.Value) {
			p.Warnings = append(p.Warnings, w.Value)
		}
	}
	switch {
	case len(p.Warnings) == 0:
		errs[warningsField] = "Elige al menos una opción. Si no aplica ninguna advertencia, márcalo."
	case slices.Contains(p.Warnings, WarningNone) && len(p.Warnings) > 1:
		errs[warningsField] = "«No aplica ninguna» no se puede combinar con otras advertencias."
	}
}

// validateTags pasa a p.Tags los tags del autor, en su orden y sin repetir: si dos dan el
// mismo slug se queda el primero. Todos los errores van al campo tags.
func validateTags(values []string, p *StoryParams, errs auth.ValidationErrors) {
	for _, name := range cleanTagNames(values) {
		slug := TagSlug(name)
		switch {
		case utf8.RuneCountInString(name) > maxTagRunes:
			errs[tagsField] = fmt.Sprintf("Cada tag puede tener como máximo %d caracteres, y «%s» se pasa.", maxTagRunes, excerpt(name, 30))
		case slug == "":
			errs[tagsField] = fmt.Sprintf("«%s» no sirve como tag: necesita al menos una letra o un número.", name)
		case !hasTag(p.Tags, slug):
			p.Tags = append(p.Tags, Tag{Name: name, Slug: slug})
		}
	}
	if len(p.Tags) > maxTags {
		errs[tagsField] = fmt.Sprintf("Puedes poner como máximo %d tags.", maxTags)
	}
}

// cleanTagNames separa por comas lo que llega del campo de tags (con JS, un valor por tag;
// sin JS, todos en un mismo texto) y limpia cada nombre: sin espacios sobrantes ni # delante.
// Los vacíos se descartan.
func cleanTagNames(values []string) []string {
	var names []string
	for _, v := range values {
		for part := range strings.SplitSeq(v, ",") {
			name := strings.Join(strings.Fields(strings.TrimLeft(strings.TrimSpace(part), "#")), " ")
			if name != "" {
				names = append(names, name)
			}
		}
	}
	return names
}

// tagFilterSlugs convierte el texto de un filtro de tags de explorar en slugs, sin repetir y
// como mucho maxFilterTags. Es un filtro, así que lo que no sirve se ignora en vez de dar error.
func tagFilterSlugs(text string) []string {
	var slugs []string
	for _, name := range cleanTagNames([]string{text}) {
		slug := TagSlug(name)
		if slug != "" && !slices.Contains(slugs, slug) && len(slugs) < maxFilterTags {
			slugs = append(slugs, slug)
		}
	}
	return slugs
}

func hasTag(tags []Tag, slug string) bool {
	for _, t := range tags {
		if t.Slug == slug {
			return true
		}
	}
	return false
}

func hasGenre(genres []Genre, id int16) bool {
	for _, g := range genres {
		if g.ID == id {
			return true
		}
	}
	return false
}

// normalizeText unifica los saltos de línea (los navegadores envían \r\n) y quita espacios sobrantes.
func normalizeText(s string) string {
	return strings.TrimSpace(strings.ReplaceAll(s, "\r\n", "\n"))
}

// Visible devuelve la historia si el usuario puede verla: los borradores solo los ve su autor,
// y las ocultas por moderación, su autor y el equipo de moderación. viewer es nil para los visitantes.
func (s *Service) Visible(ctx context.Context, viewer *auth.User, id int64) (Story, error) {
	story, err := s.stories.Get(ctx, id)
	if err != nil {
		return Story{}, err
	}
	author := isAuthor(viewer, story)
	if (story.IsDraft() && !author) || (story.IsHidden() && !author && !isStaff(viewer)) {
		return Story{}, ErrNotFound
	}
	return story, nil
}

// Story devuelve la historia sin comprobar quién la pide, borradores incluidos.
// Solo para el equipo de moderación, que necesita ver cualquier historia reportada.
func (s *Service) Story(ctx context.Context, id int64) (Story, error) {
	return s.stories.Get(ctx, id)
}

// ForAuthor devuelve la historia solo si authorID es su autor.
func (s *Service) ForAuthor(ctx context.Context, authorID, id int64) (Story, error) {
	story, err := s.stories.Get(ctx, id)
	if err != nil {
		return Story{}, err
	}
	if story.AuthorID != authorID {
		return Story{}, ErrNotFound
	}
	return story, nil
}

// StoryPage reúne lo que muestra la página de una historia.
func (s *Service) StoryPage(ctx context.Context, viewer *auth.User, id int64) (StoryView, error) {
	story, err := s.Visible(ctx, viewer, id)
	if err != nil {
		return StoryView{}, err
	}
	author := isAuthor(viewer, story)
	chapters, err := s.chapters.ListByStory(ctx, story.ID, author)
	if err != nil {
		return StoryView{}, err
	}
	return StoryView{Story: story, Chapters: chapters, IsAuthor: author, IsStaff: isStaff(viewer)}, nil
}

func (s *Service) Delete(ctx context.Context, authorID, id int64) error {
	cover, err := s.stories.Delete(ctx, id, authorID)
	if err != nil {
		return err
	}
	s.newestCache.reset()
	s.deleteCover(ctx, cover)
	return nil
}

func (s *Service) ByAuthor(ctx context.Context, authorID int64) ([]Story, error) {
	return s.stories.ListByAuthor(ctx, authorID)
}

// ExploreFilter son los parámetros de la página de explorar.
type ExploreFilter struct {
	Query    string
	GenreIDs []int16 // la historia debe tener todos, en cualquier orden; vacío no filtra
	Kind     string  // "" para todos los tipos
	// ExcludeWarnings oculta las historias que tengan alguna de estas advertencias; vacío no filtra.
	ExcludeWarnings []string
	Tags            []string // slugs; la historia debe tenerlos todos
	ExcludeTags     []string // slugs; la historia no puede tener ninguno
	// UpdatedSince deja las historias con un capítulo publicado desde esa fecha (o, si no
	// tienen ninguno, publicadas desde entonces); PublishedSince, las publicadas por primera
	// vez desde esa fecha. La fecha cero no filtra.
	UpdatedSince   time.Time
	PublishedSince time.Time
	Sort           string // uno de los valores de ExploreSorts
	Page           int    // empieza en 1
}

func (s *Service) Explore(ctx context.Context, f ExploreFilter) (stories []Story, hasNext bool, err error) {
	if f.Page < 1 {
		f.Page = 1
	}
	// Se pide uno de más para saber si hay página siguiente.
	stories, err = s.stories.ListPublished(ctx, f, explorePageSize+1, (f.Page-1)*explorePageSize)
	if err != nil {
		return nil, false, err
	}
	if len(stories) > explorePageSize {
		return stories[:explorePageSize], true, nil
	}
	return stories, false, nil
}

// RecentlyUpdated devuelve las n historias publicadas con un capítulo nuevo más reciente,
// para la página de inicio.
func (s *Service) RecentlyUpdated(ctx context.Context, n int) ([]Story, error) {
	return s.stories.ListPublished(ctx, ExploreFilter{Sort: SortUpdated}, n, 0)
}

// Newest devuelve las n historias publicadas por primera vez más recientemente, para las
// novedades de la columna lateral. Se guardan en memoria durante newestTTL; n no debe cambiar
// entre llamadas (la caché guarda una sola lista).
func (s *Service) Newest(ctx context.Context, n int) ([]Story, error) {
	return s.newestCache.get(ctx, func(ctx context.Context) ([]Story, error) {
		return s.stories.ListPublished(ctx, ExploreFilter{Sort: SortNewest}, n, 0)
	})
}

// PublishedByIDs devuelve las historias de ids que cualquiera puede ver (publicadas y no
// ocultas), en el orden de ids. La usa la biblioteca para dibujar las que guardó el lector:
// una historia que vuelve a borrador o que la moderación oculta deja de salir, sin que se
// pierda de su lista.
func (s *Service) PublishedByIDs(ctx context.Context, ids []int64) ([]Story, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	return s.stories.ListPublishedByIDs(ctx, ids)
}

// ---------- Tags ----------

// TagPage es la página de un tag: el tag y una página de sus historias publicadas.
// Devuelve ErrNotFound si no existe ningún tag con ese slug.
func (s *Service) TagPage(ctx context.Context, slug string, page int) (TagView, error) {
	tag, err := s.stories.GetTag(ctx, slug)
	if err != nil {
		return TagView{}, err
	}
	v := TagView{Tag: tag, Page: max(page, 1)}
	v.Stories, v.HasNext, err = s.Explore(ctx, ExploreFilter{Tags: []string{tag.Slug}, Page: v.Page})
	if err != nil {
		return TagView{}, err
	}
	return v, nil
}

// SuggestTags devuelve tags que se parecen a lo que el autor está escribiendo, los más
// usados primero. Sin letras ni números no hay nada que buscar.
func (s *Service) SuggestTags(ctx context.Context, query string) ([]Tag, error) {
	slug := TagSlug(query)
	if slug == "" {
		return []Tag{}, nil
	}
	return s.stories.SuggestTags(ctx, slug, maxTagSuggestions)
}

// ---------- Perfil del autor ----------

// AuthorPage reúne lo que muestra el perfil público de un autor: sus datos y sus historias
// publicadas (los borradores no salen, ni siquiera para el propio autor, porque es la vista
// pública; los suyos los ve en «Mis historias»).
func (s *Service) AuthorPage(ctx context.Context, viewer *auth.User, username string) (AuthorView, error) {
	author, err := s.authors.UserByUsername(ctx, username)
	if errors.Is(err, auth.ErrNotFound) {
		return AuthorView{}, ErrNotFound
	}
	if err != nil {
		return AuthorView{}, err
	}
	stories, err := s.stories.ListPublishedByAuthor(ctx, author.ID)
	if err != nil {
		return AuthorView{}, err
	}
	v := AuthorView{Author: author, Stories: stories, IsOwner: viewer != nil && viewer.ID == author.ID,
		CanModerate: isStaff(viewer)}
	for _, st := range stories {
		v.TotalReads += st.ReadsCount
	}
	return v, nil
}

// ---------- Capítulos ----------

type ChapterInput struct {
	Title   string
	Content string
	Publish bool
}

func validateChapter(in ChapterInput) (ChapterParams, error) {
	p := ChapterParams{
		Title:   strings.TrimSpace(in.Title),
		Content: normalizeText(in.Content),
		Publish: in.Publish,
	}
	p.WordCount = countWords(p.Content)

	errs := auth.ValidationErrors{}
	switch n := utf8.RuneCountInString(p.Title); {
	case n == 0:
		errs["title"] = "Escribe un título."
	case n > 200:
		errs["title"] = "El título no puede tener más de 200 caracteres."
	}
	switch n := utf8.RuneCountInString(p.Content); {
	case n == 0:
		errs["content"] = "El capítulo está vacío."
	case n > maxChapterRunes:
		errs["content"] = "El capítulo no puede tener más de 200 000 caracteres. Divídelo en varios."
	case p.Publish && p.WordCount < minPublishWords:
		errs["content"] = fmt.Sprintf("Para publicar, el capítulo necesita al menos %d palabras (tiene %d). "+
			"Puedes guardarlo sin publicar y seguir más tarde.", minPublishWords, p.WordCount)
	}
	if len(errs) > 0 {
		return p, errs
	}
	return p, nil
}

// CreateChapter y UpdateChapter guardan el capítulo. Si in.Publish pero la historia aún no
// puede publicarse (publishBlocker), lo guardan como borrador en lugar de dar error.
// Publicar coloca el capítulo justo detrás del último publicado (ver ChapterRepository).
func (s *Service) CreateChapter(ctx context.Context, authorID, storyID int64, in ChapterInput) (Story, Chapter, error) {
	story, err := s.ForAuthor(ctx, authorID, storyID)
	if err != nil {
		return Story{}, Chapter{}, err
	}
	p, err := validateChapter(in)
	if err != nil {
		return story, Chapter{}, err
	}
	downgradeIfBlocked(story, &p)
	c, err := s.chapters.Create(ctx, story.ID, p)
	if err == nil {
		s.notifyIfFirstPublished(ctx, story, p.Publish)
	}
	return story, c, err
}

// ChapterForAuthor devuelve el capítulo y su historia solo si authorID es el autor.
func (s *Service) ChapterForAuthor(ctx context.Context, authorID, chapterID int64) (Story, Chapter, error) {
	c, err := s.chapters.Get(ctx, chapterID)
	if err != nil {
		return Story{}, Chapter{}, err
	}
	story, err := s.ForAuthor(ctx, authorID, c.StoryID)
	if err != nil {
		return Story{}, Chapter{}, err
	}
	return story, c, nil
}

// VisibleChapter devuelve el capítulo y su historia si viewer puede leerlos, con las mismas
// reglas que ReadChapter pero sin registrar la lectura. Lo usa el paquete comments.
func (s *Service) VisibleChapter(ctx context.Context, viewer *auth.User, chapterID int64) (Story, Chapter, error) {
	c, err := s.chapters.Get(ctx, chapterID)
	if err != nil {
		return Story{}, Chapter{}, err
	}
	story, err := s.Visible(ctx, viewer, c.StoryID)
	if err != nil {
		return Story{}, Chapter{}, err
	}
	if !c.IsPublished && !isAuthor(viewer, story) {
		return Story{}, Chapter{}, ErrNotFound
	}
	return story, c, nil
}

func (s *Service) UpdateChapter(ctx context.Context, authorID, chapterID int64, in ChapterInput) (Story, Chapter, error) {
	story, c, err := s.ChapterForAuthor(ctx, authorID, chapterID)
	if err != nil {
		return Story{}, Chapter{}, err
	}
	p, err := validateChapter(in)
	if err != nil {
		return story, c, err
	}
	downgradeIfBlocked(story, &p)
	updated, err := s.chapters.Update(ctx, chapterID, p)
	if errors.Is(err, ErrNotLastPublished) {
		return story, c, auth.ValidationErrors{"publish": "Solo el último capítulo publicado puede volver a " +
			"borrador, para no dejar huecos en lo que ya leen los lectores."}
	}
	if err == nil {
		s.notifyIfFirstPublished(ctx, story, p.Publish)
	}
	return story, updated, err
}

// PublishChapter publica un borrador tal como está guardado, desde el índice de capítulos.
// Aplica las mismas reglas que el formulario: si el texto no llega al mínimo devuelve los
// errores de validación, y si la historia aún no puede publicarse (publishBlocker) deja el
// capítulo como estaba, sin error; el handler lo detecta porque sigue sin publicar.
func (s *Service) PublishChapter(ctx context.Context, authorID, chapterID int64) (Story, Chapter, error) {
	story, c, err := s.ChapterForAuthor(ctx, authorID, chapterID)
	if err != nil {
		return Story{}, Chapter{}, err
	}
	if c.IsPublished || publishBlocker(story) != "" {
		return story, c, nil
	}
	p, err := validateChapter(ChapterInput{Title: c.Title, Content: c.Content, Publish: true})
	if err != nil {
		return story, c, err
	}
	c, err = s.chapters.Update(ctx, chapterID, p)
	if err == nil {
		s.notifyIfFirstPublished(ctx, story, true)
	}
	return story, c, err
}

func (s *Service) DeleteChapter(ctx context.Context, authorID, chapterID int64) (Story, error) {
	story, _, err := s.ChapterForAuthor(ctx, authorID, chapterID)
	if err != nil {
		return Story{}, err
	}
	return story, s.chapters.Delete(ctx, chapterID)
}

// MoveChapter sube (up = true) o baja el capítulo una posición, sin cruzar publicados con
// borradores (ErrMixedMove).
func (s *Service) MoveChapter(ctx context.Context, authorID, chapterID int64, up bool) (Story, error) {
	story, _, err := s.ChapterForAuthor(ctx, authorID, chapterID)
	if err != nil {
		return Story{}, err
	}
	delta := 1
	if up {
		delta = -1
	}
	return story, s.chapters.Move(ctx, chapterID, delta)
}

// ReadChapter devuelve el capítulo con su historia y sus vecinos, y registra la lectura.
// Los capítulos sin publicar solo los ve el autor.
func (s *Service) ReadChapter(ctx context.Context, viewer *auth.User, storyID, chapterID int64) (ChapterView, error) {
	story, err := s.Visible(ctx, viewer, storyID)
	if err != nil {
		return ChapterView{}, err
	}
	author := isAuthor(viewer, story)
	// Una sola consulta trae el índice y el texto del capítulo pedido. Si el capítulo es de
	// otra historia, o es un borrador y no lo pide el autor, no está en la lista.
	chapters, err := s.chapters.ListForReading(ctx, story.ID, chapterID, author)
	if err != nil {
		return ChapterView{}, err
	}
	i := slices.IndexFunc(chapters, func(c Chapter) bool { return c.ID == chapterID })
	if i < 0 {
		return ChapterView{}, ErrNotFound
	}
	c := chapters[i]
	v := ChapterView{Story: story, Chapter: c, IsAuthor: author, IsStaff: isStaff(viewer)}
	if i > 0 {
		v.Prev = &chapters[i-1]
	}
	if i < len(chapters)-1 {
		v.Next = &chapters[i+1]
	}

	// Las lecturas del equipo revisando una historia oculta no cuentan.
	if viewer != nil && !author && c.IsPublished && !story.IsHidden() {
		// Que falle el contador no debe impedir leer: se registra el error y se sigue.
		if err := s.stories.RecordRead(ctx, viewer.ID, story.ID, c.ID); err != nil {
			slog.Error("registrar lectura", "err", err, "story_id", story.ID, "chapter_id", c.ID)
		}
	}
	return v, nil
}

// ---------- Idiomas ----------

// LanguageInput son los valores del formulario de idioma, tal como llegan. Code solo se usa
// al crear: después no cambia nunca, porque las historias apuntan a él.
type LanguageInput struct {
	Code   string
	Name   string
	Active bool
}

func isAdmin(user *auth.User) bool {
	return user != nil && user.IsAdmin()
}

// Language busca un idioma por su código para editarlo. Solo para administradores; a
// cualquier otro le responde ErrNotFound, como si no existiera.
func (s *Service) Language(ctx context.Context, user *auth.User, code string) (Language, error) {
	if !isAdmin(user) {
		return Language{}, ErrNotFound
	}
	langs, err := s.Languages(ctx)
	if err != nil {
		return Language{}, err
	}
	for _, l := range langs {
		if l.Code == code {
			return l, nil
		}
	}
	return Language{}, ErrNotFound
}

// CreateLanguage agrega un idioma. Devuelve auth.ValidationErrors si hay errores.
func (s *Service) CreateLanguage(ctx context.Context, user *auth.User, in LanguageInput) error {
	if !isAdmin(user) {
		return ErrNotFound
	}
	l := Language{Code: normalizeLanguageCode(in.Code), Name: strings.TrimSpace(in.Name), Active: in.Active}
	errs := auth.ValidationErrors{}
	if !languageCodePattern.MatchString(l.Code) {
		errs["code"] = "Escribe un código ISO 639 de 2 o 3 letras, con una región opcional: es, ast, pt-BR."
	}
	validateLanguageName(l.Name, errs)
	if len(errs) > 0 {
		return errs
	}
	return s.saveLanguage(ctx, l, s.languages.Create)
}

// UpdateLanguage cambia el nombre del idioma y si está activo. Devuelve auth.ValidationErrors
// si hay errores y ErrNotFound si el idioma no existe.
func (s *Service) UpdateLanguage(ctx context.Context, user *auth.User, code string, in LanguageInput) error {
	if !isAdmin(user) {
		return ErrNotFound
	}
	l := Language{Code: code, Name: strings.TrimSpace(in.Name), Active: in.Active}
	errs := auth.ValidationErrors{}
	validateLanguageName(l.Name, errs)
	if len(errs) > 0 {
		return errs
	}
	return s.saveLanguage(ctx, l, s.languages.Update)
}

// saveLanguage guarda el idioma, traduce los duplicados a errores de su campo y vacía la caché
// para que el cambio se vea en el formulario de historias al momento.
func (s *Service) saveLanguage(ctx context.Context, l Language, save func(context.Context, Language) error) error {
	err := save(ctx, l)
	switch {
	case errors.Is(err, ErrLanguageExists):
		return auth.ValidationErrors{"code": "Ya hay un idioma con ese código."}
	case errors.Is(err, ErrLanguageNameTaken):
		return auth.ValidationErrors{"name": "Ya hay un idioma con ese nombre."}
	case err != nil:
		return err
	}
	s.languageCache.reset()
	return nil
}

func validateLanguageName(name string, errs auth.ValidationErrors) {
	switch n := utf8.RuneCountInString(name); {
	case n == 0:
		errs["name"] = "Escribe el nombre del idioma."
	case n > maxLanguageNameRunes:
		errs["name"] = fmt.Sprintf("El nombre no puede tener más de %d caracteres.", maxLanguageNameRunes)
	}
}

// normalizeLanguageCode acepta el código escrito de cualquier forma ("PT_br", " Es ") y lo
// deja como lo guarda la tabla: idioma en minúsculas y región en mayúsculas (pt-BR).
func normalizeLanguageCode(code string) string {
	lang, region, found := strings.Cut(strings.ReplaceAll(strings.TrimSpace(code), "_", "-"), "-")
	if !found {
		return strings.ToLower(lang)
	}
	return strings.ToLower(lang) + "-" + strings.ToUpper(region)
}

// ---------- Géneros ----------

// GenreInput son los valores del formulario de género, tal como llegan.
type GenreInput struct {
	Name   string
	Active bool
}

// Genre busca un género por su id para editarlo. Solo para administradores; a cualquier otro
// le responde ErrNotFound, como si no existiera.
func (s *Service) Genre(ctx context.Context, user *auth.User, id int16) (Genre, error) {
	if !isAdmin(user) {
		return Genre{}, ErrNotFound
	}
	genres, err := s.Genres(ctx)
	if err != nil {
		return Genre{}, err
	}
	for _, g := range genres {
		if g.ID == id {
			return g, nil
		}
	}
	return Genre{}, ErrNotFound
}

// CreateGenre agrega un género. Devuelve auth.ValidationErrors si hay errores.
func (s *Service) CreateGenre(ctx context.Context, user *auth.User, in GenreInput) error {
	if !isAdmin(user) {
		return ErrNotFound
	}
	return s.saveGenre(ctx, Genre{Active: in.Active}, in, s.stories.CreateGenre)
}

// UpdateGenre renombra el género o cambia si está activo. Devuelve auth.ValidationErrors si
// hay errores y ErrNotFound si el género no existe.
func (s *Service) UpdateGenre(ctx context.Context, user *auth.User, id int16, in GenreInput) error {
	if !isAdmin(user) {
		return ErrNotFound
	}
	return s.saveGenre(ctx, Genre{ID: id, Active: in.Active}, in, s.stories.UpdateGenre)
}

// saveGenre valida el nombre, calcula el slug, guarda el género y vacía la caché para que el
// cambio se vea al momento en el formulario de historias y en explorar.
func (s *Service) saveGenre(ctx context.Context, g Genre, in GenreInput, save func(context.Context, Genre) error) error {
	g.Name = strings.TrimSpace(in.Name)
	g.Slug = TagSlug(g.Name)
	switch n := utf8.RuneCountInString(g.Name); {
	case n == 0:
		return auth.ValidationErrors{"name": "Escribe el nombre del género."}
	case n > maxGenreNameRunes:
		return auth.ValidationErrors{"name": fmt.Sprintf("El nombre no puede tener más de %d caracteres.", maxGenreNameRunes)}
	case g.Slug == "":
		return auth.ValidationErrors{"name": "El nombre necesita al menos una letra o un número."}
	}
	err := save(ctx, g)
	switch {
	case errors.Is(err, ErrGenreNameTaken):
		return auth.ValidationErrors{"name": "Ya hay un género con ese nombre (sin contar tildes ni mayúsculas)."}
	case err != nil:
		return err
	}
	s.genreCache.reset()
	return nil
}

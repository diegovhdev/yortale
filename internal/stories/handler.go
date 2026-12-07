package stories

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/a-h/templ"
	"github.com/diegovhdev/yortale/internal/auth"
	"github.com/diegovhdev/yortale/internal/platform/httpx"
)

type Handler struct {
	stories  *Service
	comments CommentSection
	library  LibraryHooks
	follows  FollowHooks
}

// CommentSection dibuja los comentarios al pie de un capítulo. Lo cumple *comments.Handler:
// comments importa stories, así que stories solo conoce esta interfaz. Si falla, devuelve
// un aviso en lugar de un error, porque los comentarios no deben impedir leer.
type CommentSection interface {
	ChapterSection(r *http.Request, v ChapterView) templ.Component
}

// LibraryHooks es lo que dibuja library dentro de las páginas de stories. Lo cumple
// *library.Handler, por la misma razón que CommentSection. Si algo falla, no dibuja nada: no
// debe impedir leer ni ver un perfil.
//   - StoryButton: los botones para seguir la historia (biblioteca) y marcarla como favorita,
//     en la página de la historia y al final de cada capítulo.
//   - ProfileFavorites: la pestaña «Favoritas» del perfil público de user, o nil si quien mira
//     no puede verlas (son privadas) o no se pudieron cargar: entonces el perfil no la muestra.
type LibraryHooks interface {
	StoryButton(r *http.Request, s Story) templ.Component
	ProfileFavorites(r *http.Request, user auth.User) templ.Component
}

// FollowHooks es lo que dibuja follows en el perfil público. Lo cumple *follows.Handler, por la
// misma razón que CommentSection. ProfileFollow es el número de seguidores de user con el botón
// para seguirle, o nil si no se pudo cargar: entonces el perfil no lo muestra.
type FollowHooks interface {
	ProfileFollow(r *http.Request, user auth.User) templ.Component
}

// NewHandler crea el handler. library y follows pueden ser nil (en las pruebas): entonces no hay
// botones, ni favoritas ni seguidores en los perfiles.
func NewHandler(stories *Service, comments CommentSection, library LibraryHooks, follows FollowHooks) *Handler {
	return &Handler{stories: stories, comments: comments, library: library, follows: follows}
}

// libraryButton es el botón de biblioteca para s, o nada si no hay biblioteca.
func (h *Handler) libraryButton(r *http.Request, s Story) templ.Component {
	if h.library == nil {
		return templ.NopComponent
	}
	return h.library.StoryButton(r, s)
}

const genericError = "Algo salió mal. Inténtalo de nuevo en un momento."

// pathID lee un id numérico de la ruta, por ejemplo {id} en /stories/{id}/edit.
func pathID(r *http.Request, name string) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue(name), 10, 64)
	return id, err == nil && id > 0
}

// fail responde a los errores que no son de validación: 404 si no existe (o no es visible),
// 500 en cualquier otro caso.
func fail(w http.ResponseWriter, err error, msg string) {
	if errors.Is(err, ErrNotFound) {
		http.Error(w, "Página no encontrada", http.StatusNotFound)
		return
	}
	slog.Error(msg, "err", err)
	http.Error(w, "Error interno", http.StatusInternalServerError)
}

func notFound(w http.ResponseWriter) {
	http.Error(w, "Página no encontrada", http.StatusNotFound)
}

// ---------- Explorar ----------

// GET /stories
func (h *Handler) Explore(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	view := ExploreView{
		Query: strings.TrimSpace(q.Get("q")),
		Kind:  q.Get("kind"),
		Page:  1,
		// El botón «Filtros» del buscador de la cabecera envía filters=1.
		ShowFilters: q.Get("filters") != "",
	}
	if runes := []rune(view.Query); len(runes) > 200 {
		view.Query = string(runes[:200])
	}
	if p, err := strconv.Atoi(q.Get("page")); err == nil && p > 1 {
		view.Page = p
	}

	if !validOption(Kinds, view.Kind) {
		view.Kind = ""
	}
	// Como el resto de filtros, un periodo u orden desconocido se ignora.
	if view.Updated = q.Get("updated"); !validOption(DatePeriods, view.Updated) {
		view.Updated = ""
	}
	if view.Published = q.Get("published"); !validOption(DatePeriods, view.Published) {
		view.Published = ""
	}
	if view.Sort = q.Get("sort"); !validOption(ExploreSorts, view.Sort) {
		view.Sort = SortRelevance
	}
	now := time.Now()
	filter := ExploreFilter{Query: view.Query, Kind: view.Kind, Page: view.Page, Sort: view.Sort,
		UpdatedSince: periodStart(view.Updated, now), PublishedSince: periodStart(view.Published, now)}
	// Es un filtro y no un formulario que se guarda, así que los valores raros se ignoran en vez
	// de dar error: ids que no son números, repetidos y los que pasan de maxGenres.
	for _, raw := range q["genre"] {
		id, err := strconv.ParseInt(raw, 10, 16)
		if err != nil || slices.Contains(filter.GenreIDs, int16(id)) || len(filter.GenreIDs) == maxGenres {
			continue
		}
		filter.GenreIDs = append(filter.GenreIDs, int16(id))
		view.GenreIDs = append(view.GenreIDs, strconv.Itoa(int(id)))
	}
	for _, w := range excludableWarnings() {
		if slices.Contains(q["exclude"], w.Value) {
			filter.ExcludeWarnings = append(filter.ExcludeWarnings, w.Value)
		}
	}
	view.ExcludeWarnings = filter.ExcludeWarnings
	view.Tags = strings.TrimSpace(q.Get("tags"))
	view.ExcludeTags = strings.TrimSpace(q.Get("exclude_tags"))
	filter.Tags = tagFilterSlugs(view.Tags)
	filter.ExcludeTags = tagFilterSlugs(view.ExcludeTags)

	genres, err := h.stories.Genres(r.Context())
	if err != nil {
		fail(w, err, "listar géneros")
		return
	}
	// Un género inactivo sigue filtrando (los enlaces de las historias que lo tienen llevan aquí),
	// así que se muestra mientras esté marcado.
	view.Genres = selectableGenres(genres, filter.GenreIDs)
	if view.Stories, view.HasNext, err = h.stories.Explore(r.Context(), filter); err != nil {
		fail(w, err, "explorar historias")
		return
	}
	// Con htmx (buscar, filtrar o cambiar de página dentro de Explorar), solo los resultados.
	if httpx.IsPartial(r) {
		httpx.Render(w, r, http.StatusOK, ExploreResultsFragment(view))
		return
	}
	httpx.Render(w, r, http.StatusOK, ExplorePage(view))
}

// ---------- Tags ----------

// GET /tags/{slug}
func (h *Handler) ShowTag(w http.ResponseWriter, r *http.Request) {
	// Se acepta cualquier forma del tag (/tags/Época Victoriana) y se redirige a su slug.
	slug := r.PathValue("slug")
	if canonical := TagSlug(slug); canonical != slug {
		if canonical == "" {
			notFound(w)
			return
		}
		http.Redirect(w, r, Tag{Slug: canonical}.URL(), http.StatusMovedPermanently)
		return
	}
	page := 1
	if p, err := strconv.Atoi(r.URL.Query().Get("page")); err == nil && p > 1 {
		page = p
	}
	view, err := h.stories.TagPage(r.Context(), slug, page)
	if err != nil {
		fail(w, err, "mostrar tag")
		return
	}
	// Con htmx (cambiar de página), solo las historias.
	if httpx.IsPartial(r) {
		httpx.Render(w, r, http.StatusOK, TagResults(view))
		return
	}
	httpx.Render(w, r, http.StatusOK, TagPage(view))
}

// GET /api/tags?q=…
// Sugerencias para el campo de tags del formulario de historia, en JSON: [{name, slug, uses}].
func (h *Handler) SuggestTags(w http.ResponseWriter, r *http.Request) {
	tags, err := h.stories.SuggestTags(r.Context(), r.URL.Query().Get("q"))
	if err != nil {
		fail(w, err, "sugerir tags")
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	if err := json.NewEncoder(w).Encode(tags); err != nil {
		slog.Error("escribir sugerencias de tags", "err", err)
	}
}

// GET /my/stories
func (h *Handler) MyStories(w http.ResponseWriter, r *http.Request) {
	user := auth.CurrentUser(r.Context())
	stories, err := h.stories.ByAuthor(r.Context(), user.ID)
	if err != nil {
		fail(w, err, "listar mis historias")
		return
	}
	httpx.Render(w, r, http.StatusOK, MyStoriesPage(user, stories))
}

// ---------- Perfil del autor ----------

// GET /users/{username}
func (h *Handler) AuthorProfile(w http.ResponseWriter, r *http.Request) {
	view, err := h.stories.AuthorPage(r.Context(), auth.CurrentUser(r.Context()), r.PathValue("username"))
	if err != nil {
		fail(w, err, "mostrar perfil del autor")
		return
	}
	// El username no distingue mayúsculas (citext); si se escribió distinto, se redirige
	// a la forma guardada para que cada perfil tenga una sola URL.
	if r.PathValue("username") != view.Author.Username {
		target := view.Author.ProfileURL()
		if r.URL.RawQuery != "" {
			target += "?" + r.URL.RawQuery
		}
		http.Redirect(w, r, target, http.StatusMovedPermanently)
		return
	}
	// Las dos pestañas se cargan y se envían juntas; ?tab= solo elige cuál se ve al abrir la
	// página (sin JS, las pestañas son enlaces a ?tab=; con JS se cambia sin pedir nada).
	var favorites templ.Component
	if h.library != nil {
		favorites = h.library.ProfileFavorites(r, view.Author)
	}
	var follow templ.Component
	if h.follows != nil {
		follow = h.follows.ProfileFollow(r, view.Author)
	}
	tab := profileTabStories
	if favorites != nil && r.URL.Query().Get("tab") == profileTabFavorites {
		tab = profileTabFavorites
	}
	httpx.Render(w, r, http.StatusOK, AuthorPage(view, follow, favorites, tab))
}

// ---------- Ver ----------

// GET /stories/{id}  — sin slug: redirige a la URL canónica.
func (h *Handler) RedirectToStory(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r, "id")
	if !ok {
		notFound(w)
		return
	}
	story, err := h.stories.Visible(r.Context(), auth.CurrentUser(r.Context()), id)
	if err != nil {
		fail(w, err, "buscar historia")
		return
	}
	http.Redirect(w, r, story.URL(), http.StatusMovedPermanently)
}

// GET /stories/{id}/{slug}
func (h *Handler) Show(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r, "id")
	if !ok {
		notFound(w)
		return
	}
	view, err := h.stories.StoryPage(r.Context(), auth.CurrentUser(r.Context()), id)
	if err != nil {
		fail(w, err, "mostrar historia")
		return
	}
	// Se busca solo por id; si el slug no coincide (título cambiado, enlace mal copiado)
	// se redirige a la URL correcta.
	if r.PathValue("slug") != view.Story.Slug {
		http.Redirect(w, r, view.Story.URL(), http.StatusMovedPermanently)
		return
	}
	httpx.Render(w, r, http.StatusOK, StoryPage(view, h.libraryButton(r, view.Story)))
}

// ---------- Crear y editar ----------

func storyFormValues(r *http.Request, f *StoryForm) {
	f.Title = r.PostFormValue("title")
	f.Synopsis = r.PostFormValue("synopsis")
	f.Kind = r.PostFormValue("kind")
	f.GenreIDs = r.PostForm[genresField]
	f.Language = r.PostFormValue("language")
	f.ContentRating = r.PostFormValue("content_rating")
	f.Warnings = r.PostForm[warningsField]
	f.Tags = r.PostForm[tagsField]
	f.Status = r.PostFormValue("status")
	f.RemoveCover = r.PostFormValue(removeCoverField) != ""
}

// storyUploadTimeout es lo que puede tardar en llegar y responderse el formulario de historia,
// que puede traer una portada: el ReadTimeout del servidor (15 s) cortaría una imagen de unos
// MB subida desde un móvil con mala conexión.
const storyUploadTimeout = 2 * time.Minute

// parseStoryForm lee el formulario de historia, que llega como multipart/form-data por la
// portada, y devuelve la imagen elegida (nil si no hay). ok es false si ya se respondió con un
// error. Quien lo llama debe llamar a cleanup, que borra los temporales de la subida.
func parseStoryForm(w http.ResponseWriter, r *http.Request) (cover *CoverUpload, cleanup func(), ok bool) {
	rc := http.NewResponseController(w)
	deadline := time.Now().Add(storyUploadTimeout)
	_ = rc.SetReadDeadline(deadline) // si el servidor no lo permite, quedan los plazos generales
	_ = rc.SetWriteDeadline(deadline)

	cleanup = func() {}
	r.Body = http.MaxBytesReader(w, r.Body, maxStoryFormBytes)
	err := r.ParseMultipartForm(maxStoryFormBytes)
	if r.MultipartForm != nil {
		cleanup = func() { _ = r.MultipartForm.RemoveAll() }
	}
	var tooBig *http.MaxBytesError
	switch {
	case errors.As(err, &tooBig):
		cleanup()
		http.Error(w, "El formulario es demasiado grande: la portada puede pesar como mucho 5 MB.", http.StatusRequestEntityTooLarge)
		return nil, nil, false
	case err != nil && !errors.Is(err, http.ErrNotMultipart):
		cleanup()
		http.Error(w, "Formulario inválido", http.StatusBadRequest)
		return nil, nil, false
	}

	file, header, err := r.FormFile(coverField)
	if err != nil {
		// http.ErrMissingFile: no se eligió imagen (o el formulario no es multipart).
		return nil, cleanup, true
	}
	removeTemp := cleanup // cleanup es el valor de retorno: el cierre no puede llamarse a sí mismo
	return &CoverUpload{File: file, Size: header.Size}, func() { file.Close(); removeTemp() }, true
}

// storyChoices carga los géneros y los idiomas del formulario de historia.
func (h *Handler) storyChoices(r *http.Request) (storyChoices, error) {
	genres, err := h.stories.Genres(r.Context())
	if err != nil {
		return storyChoices{}, err
	}
	langs, err := h.stories.Languages(r.Context())
	if err != nil {
		return storyChoices{}, err
	}
	return storyChoices{Genres: genres, Languages: langs}, nil
}

// GET /stories/new
func (h *Handler) New(w http.ResponseWriter, r *http.Request) {
	choices, err := h.storyChoices(r)
	if err != nil {
		fail(w, err, "listar géneros e idiomas")
		return
	}
	httpx.Render(w, r, http.StatusOK, NewStoryPage(newStoryForm(choices, h.stories.CoversEnabled())))
}

// POST /stories
func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	cover, cleanup, ok := parseStoryForm(w, r)
	if !ok {
		return
	}
	defer cleanup()
	user := auth.CurrentUser(r.Context())
	choices, err := h.storyChoices(r)
	if err != nil {
		fail(w, err, "listar géneros e idiomas")
		return
	}
	form := newStoryForm(choices, h.stories.CoversEnabled())
	storyFormValues(r, &form)
	in := form.Input()
	in.Cover = cover

	story, err := h.stories.Create(r.Context(), user.ID, in)
	if err != nil {
		h.renderStoryFormError(w, r, err, form, cover != nil, "crear historia")
		return
	}
	httpx.Redirect(w, r, story.URL())
}

// GET /stories/{id}/edit
func (h *Handler) Edit(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r, "id")
	if !ok {
		notFound(w)
		return
	}
	user := auth.CurrentUser(r.Context())
	story, err := h.stories.ForAuthor(r.Context(), user.ID, id)
	if err != nil {
		fail(w, err, "buscar historia")
		return
	}
	choices, err := h.storyChoices(r)
	if err != nil {
		fail(w, err, "listar géneros e idiomas")
		return
	}
	httpx.Render(w, r, http.StatusOK, EditStoryPage(editStoryForm(story, choices, h.stories.CoversEnabled())))
}

// POST /stories/{id}/edit
func (h *Handler) Update(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r, "id")
	if !ok {
		notFound(w)
		return
	}
	cover, cleanup, ok := parseStoryForm(w, r)
	if !ok {
		return
	}
	defer cleanup()
	user := auth.CurrentUser(r.Context())
	story, err := h.stories.ForAuthor(r.Context(), user.ID, id)
	if err != nil {
		fail(w, err, "buscar historia")
		return
	}
	choices, err := h.storyChoices(r)
	if err != nil {
		fail(w, err, "listar géneros e idiomas")
		return
	}
	form := editStoryForm(story, choices, h.stories.CoversEnabled())
	storyFormValues(r, &form)
	in := form.Input()
	in.Cover = cover

	story, err = h.stories.Update(r.Context(), user.ID, id, in)
	if err != nil {
		h.renderStoryFormError(w, r, err, form, cover != nil, "actualizar historia")
		return
	}
	httpx.Redirect(w, r, story.URL())
}

// renderStoryFormError vuelve a mostrar el formulario: 422 con los errores por campo,
// o 500 con un mensaje general. Un 404 (historia ajena o borrada) se responde como tal.
// sentCover indica que el autor eligió una portada: el navegador no la conserva al mostrar el
// formulario de nuevo (salvo con htmx, ver coverPicker), así que se le pide que la vuelva a elegir.
func (h *Handler) renderStoryFormError(w http.ResponseWriter, r *http.Request, err error, form StoryForm, sentCover bool, msg string) {
	status := http.StatusUnprocessableEntity
	var verrs auth.ValidationErrors
	switch {
	case errors.As(err, &verrs):
		form.Errors = verrs
	case errors.Is(err, ErrNotFound):
		notFound(w)
		return
	default:
		slog.Error(msg, "err", err)
		form.General = genericError
		status = http.StatusInternalServerError
	}
	form.CoverLost = sentCover && form.Errors[coverField] == ""

	switch {
	case httpx.IsHTMX(r):
		httpx.Render(w, r, status, StoryFormFragment(form))
	case form.IsNew:
		httpx.Render(w, r, status, NewStoryPage(form))
	default:
		httpx.Render(w, r, status, EditStoryPage(form))
	}
}

// ---------- Borrar ----------

// GET /stories/{id}/delete
func (h *Handler) ConfirmDelete(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r, "id")
	if !ok {
		notFound(w)
		return
	}
	story, err := h.stories.ForAuthor(r.Context(), auth.CurrentUser(r.Context()).ID, id)
	if err != nil {
		fail(w, err, "buscar historia")
		return
	}
	httpx.Render(w, r, http.StatusOK, ConfirmDeletePage(confirmDeleteStory(story)))
}

// POST /stories/{id}/delete
func (h *Handler) Delete(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r, "id")
	if !ok {
		notFound(w)
		return
	}
	if err := h.stories.Delete(r.Context(), auth.CurrentUser(r.Context()).ID, id); err != nil {
		fail(w, err, "borrar historia")
		return
	}
	httpx.Redirect(w, r, "/my/stories")
}

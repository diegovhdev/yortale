package library

import (
	"context"
	"errors"

	"github.com/diegovhdev/yortale/internal/auth"
	"github.com/diegovhdev/yortale/internal/stories"
)

const (
	pageSize = 20
	// profileFavorites es cuántas favoritas salen en el perfil público; el resto, en su página.
	profileFavorites = 6
)

type store interface {
	Add(ctx context.Context, userID, storyID int64, kind listKind) error
	Remove(ctx context.Context, userID, storyID int64, kind listKind) error
	Membership(ctx context.Context, userID, storyID int64) (Membership, error)
	FavoritesCount(ctx context.Context, storyID int64) (int64, error)
	List(ctx context.Context, userID int64, limit, offset int) ([]Progress, error)
	History(ctx context.Context, userID int64, limit, offset int) ([]Progress, error)
	Favorites(ctx context.Context, userID int64, limit, offset int) ([]int64, error)
	FavoritesPublic(ctx context.Context, userID int64) (bool, error)
	SetFavoritesPublic(ctx context.Context, userID int64, public bool) error
	Latest(ctx context.Context, userID int64) (p Progress, pending int, ok bool, err error)
}

// storyFinder busca historias con las reglas de visibilidad de stories. Lo cumple *stories.Service.
type storyFinder interface {
	Visible(ctx context.Context, viewer *auth.User, id int64) (stories.Story, error)
	PublishedByIDs(ctx context.Context, ids []int64) ([]stories.Story, error)
}

// userFinder busca al dueño de unas favoritas por su username. Lo cumple *auth.Service.
type userFinder interface {
	UserByUsername(ctx context.Context, username string) (auth.User, error)
}

type Service struct {
	store   store
	stories storyFinder
	users   userFinder
}

func NewService(store store, stories storyFinder, users userFinder) *Service {
	return &Service{store: store, stories: stories, users: users}
}

// CanAdd dice si user puede guardar s en su biblioteca o en sus favoritas: hace falta una
// cuenta, y que la historia esté publicada, no esté oculta y no sea suya (sus lecturas no
// cuentan como progreso, y marcar las propias inflaría el contador).
func CanAdd(user *auth.User, s stories.Story) bool {
	return user != nil && user.ID != s.AuthorID && !s.IsDraft() && !s.IsHidden()
}

// add comprueba que user puede guardar la historia (ver CanAdd) y la añade a la lista kind.
// Devuelve stories.ErrNotFound si no puede verla y ErrCannotAdd si la ve pero no puede guardarla.
func (s *Service) add(ctx context.Context, user *auth.User, storyID int64, kind listKind) error {
	story, err := s.stories.Visible(ctx, user, storyID)
	if err != nil {
		return err
	}
	if !CanAdd(user, story) {
		return ErrCannotAdd
	}
	return s.store.Add(ctx, user.ID, storyID, kind)
}

// Add guarda la historia en la biblioteca de user (ver add).
func (s *Service) Add(ctx context.Context, user *auth.User, storyID int64) error {
	return s.add(ctx, user, storyID, kindLibrary)
}

// Remove quita la historia de la biblioteca de user. Se puede quitar siempre, aunque la
// historia ya no se vea (por ejemplo, oculta por moderación).
func (s *Service) Remove(ctx context.Context, user *auth.User, storyID int64) error {
	return s.store.Remove(ctx, user.ID, storyID, kindLibrary)
}

// SetFavorite marca la historia como favorita de user (on) o se lo quita, y devuelve cuántos
// lectores la tienen ahora en sus favoritas. Marcarla sigue las reglas de add; quitarla se
// puede siempre.
func (s *Service) SetFavorite(ctx context.Context, user *auth.User, storyID int64, on bool) (int64, error) {
	var err error
	if on {
		err = s.add(ctx, user, storyID, kindFavorites)
	} else {
		err = s.store.Remove(ctx, user.ID, storyID, kindFavorites)
	}
	if err != nil {
		return 0, err
	}
	return s.store.FavoritesCount(ctx, storyID)
}

// Membership dice si la historia está en la biblioteca de user y en sus favoritas.
func (s *Service) Membership(ctx context.Context, user *auth.User, storyID int64) (Membership, error) {
	return s.store.Membership(ctx, user.ID, storyID)
}

// Page devuelve una página de la biblioteca de user (page empieza en 1).
func (s *Service) Page(ctx context.Context, user *auth.User, page int) (View, error) {
	return s.progressPage(ctx, user, page, "/library", s.store.List)
}

// History devuelve una página de las historias que user leyó y no sigue (page empieza en 1).
func (s *Service) History(ctx context.Context, user *auth.User, page int) (View, error) {
	return s.progressPage(ctx, user, page, "/library/history", s.store.History)
}

func (s *Service) progressPage(ctx context.Context, user *auth.User, page int, base string,
	list func(ctx context.Context, userID int64, limit, offset int) ([]Progress, error)) (View, error) {
	v := View{Page: max(page, 1), Base: base}
	// Se pide una de más para saber si hay página siguiente.
	progress, err := list(ctx, user.ID, pageSize+1, (v.Page-1)*pageSize)
	if err != nil {
		return View{}, err
	}
	if len(progress) > pageSize {
		progress, v.HasNext = progress[:pageSize], true
	}
	if v.Entries, err = s.entries(ctx, progress); err != nil {
		return View{}, err
	}
	return v, nil
}

// Favorites devuelve una página de las favoritas de user, para su biblioteca.
func (s *Service) Favorites(ctx context.Context, user *auth.User, page int) (FavoritesView, error) {
	public, err := s.store.FavoritesPublic(ctx, user.ID)
	if err != nil {
		return FavoritesView{}, err
	}
	v := FavoritesView{Public: public, Page: max(page, 1), Base: "/library/favorites"}
	v.Stories, v.HasNext, err = s.favoritesPage(ctx, user.ID, v.Page, pageSize)
	return v, err
}

// SetFavoritesPublic cambia si las favoritas de user salen en su perfil.
func (s *Service) SetFavoritesPublic(ctx context.Context, user *auth.User, public bool) error {
	return s.store.SetFavoritesPublic(ctx, user.ID, public)
}

// ProfileFavorites son las favoritas de owner en su perfil, tal como las ve viewer: las
// primeras profileFavorites. Si son privadas, solo las ve el propio owner (con un aviso).
func (s *Service) ProfileFavorites(ctx context.Context, viewer *auth.User, owner auth.User) (ProfileFavoritesView, error) {
	v := ProfileFavoritesView{Owner: owner, IsOwner: viewer != nil && viewer.ID == owner.ID, Page: 1}
	public, err := s.store.FavoritesPublic(ctx, owner.ID)
	if err != nil {
		return ProfileFavoritesView{}, err
	}
	v.Private = !public
	if v.Private && !v.IsOwner {
		return v, nil
	}
	v.Stories, v.HasNext, err = s.favoritesPage(ctx, owner.ID, 1, profileFavorites)
	return v, err
}

// PublicFavorites es la página de todas las favoritas de username. Devuelve
// stories.ErrNotFound si la cuenta no existe o si sus favoritas son privadas y viewer no es
// su dueño.
func (s *Service) PublicFavorites(ctx context.Context, viewer *auth.User, username string, page int) (ProfileFavoritesView, error) {
	owner, err := s.users.UserByUsername(ctx, username)
	if errors.Is(err, auth.ErrNotFound) {
		return ProfileFavoritesView{}, stories.ErrNotFound
	}
	if err != nil {
		return ProfileFavoritesView{}, err
	}
	v := ProfileFavoritesView{Owner: owner, IsOwner: viewer != nil && viewer.ID == owner.ID, Page: max(page, 1)}
	public, err := s.store.FavoritesPublic(ctx, owner.ID)
	if err != nil {
		return ProfileFavoritesView{}, err
	}
	v.Private = !public
	if v.Private && !v.IsOwner {
		return ProfileFavoritesView{}, stories.ErrNotFound
	}
	v.Stories, v.HasNext, err = s.favoritesPage(ctx, owner.ID, v.Page, pageSize)
	return v, err
}

// favoritesPage carga una página de size favoritas de userID, en orden.
func (s *Service) favoritesPage(ctx context.Context, userID int64, page, size int) ([]stories.Story, bool, error) {
	ids, err := s.store.Favorites(ctx, userID, size+1, (page-1)*size)
	if err != nil {
		return nil, false, err
	}
	hasNext := len(ids) > size
	if hasNext {
		ids = ids[:size]
	}
	list, err := s.stories.PublishedByIDs(ctx, ids)
	return list, hasNext, err
}

// Latest es lo que muestra la ventana «Biblioteca» de la columna lateral: la historia de la
// biblioteca de user abierta más recientemente (o, si no empezó ninguna, la última que guardó),
// y cuántas otras historias empezadas tienen capítulos sin leer. entry es nil si la biblioteca
// no tiene ninguna historia visible.
func (s *Service) Latest(ctx context.Context, user *auth.User) (entry *Entry, others int, err error) {
	p, pending, ok, err := s.store.Latest(ctx, user.ID)
	if err != nil || !ok {
		return nil, 0, err
	}
	list, err := s.entries(ctx, []Progress{p})
	if err != nil || len(list) == 0 {
		return nil, 0, err
	}
	e := list[0]
	if e.Started && e.Unread > 0 {
		pending-- // pending la cuenta a ella también
	}
	return &e, pending, nil
}

// entries une cada progreso con su historia, en el mismo orden. Una historia que deja de
// verse entre las dos consultas simplemente no sale.
func (s *Service) entries(ctx context.Context, list []Progress) ([]Entry, error) {
	ids := make([]int64, len(list))
	for i, p := range list {
		ids[i] = p.StoryID
	}
	found, err := s.stories.PublishedByIDs(ctx, ids)
	if err != nil {
		return nil, err
	}
	byID := make(map[int64]stories.Story, len(found))
	for _, st := range found {
		byID[st.ID] = st
	}
	entries := make([]Entry, 0, len(list))
	for _, p := range list {
		if st, ok := byID[p.StoryID]; ok {
			entries = append(entries, Entry{Story: st, Progress: p})
		}
	}
	return entries, nil
}

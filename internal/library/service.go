package library

import (
	"context"

	"github.com/diegovhdev/yortale/internal/auth"
	"github.com/diegovhdev/yortale/internal/stories"
)

const pageSize = 20

type store interface {
	Add(ctx context.Context, userID, storyID int64) error
	Remove(ctx context.Context, userID, storyID int64) error
	Contains(ctx context.Context, userID, storyID int64) (bool, error)
	List(ctx context.Context, userID int64, limit, offset int) ([]Progress, error)
	Latest(ctx context.Context, userID int64) (p Progress, pending int, ok bool, err error)
}

// storyFinder busca historias con las reglas de visibilidad de stories. Lo cumple *stories.Service.
type storyFinder interface {
	Visible(ctx context.Context, viewer *auth.User, id int64) (stories.Story, error)
	PublishedByIDs(ctx context.Context, ids []int64) ([]stories.Story, error)
}

type Service struct {
	store   store
	stories storyFinder
}

func NewService(store store, stories storyFinder) *Service {
	return &Service{store: store, stories: stories}
}

// CanAdd dice si user puede guardar s: hace falta una cuenta, y que la historia esté
// publicada, no esté oculta y no sea suya (sus lecturas no cuentan como progreso).
func CanAdd(user *auth.User, s stories.Story) bool {
	return user != nil && user.ID != s.AuthorID && !s.IsDraft() && !s.IsHidden()
}

// Add guarda la historia en la biblioteca de user. Devuelve stories.ErrNotFound si no puede
// verla y ErrCannotAdd si la ve pero no puede guardarla (ver CanAdd).
func (s *Service) Add(ctx context.Context, user *auth.User, storyID int64) error {
	story, err := s.stories.Visible(ctx, user, storyID)
	if err != nil {
		return err
	}
	if !CanAdd(user, story) {
		return ErrCannotAdd
	}
	return s.store.Add(ctx, user.ID, storyID)
}

// Remove quita la historia de la biblioteca de user. Se puede quitar siempre, aunque la
// historia ya no se vea (por ejemplo, oculta por moderación).
func (s *Service) Remove(ctx context.Context, user *auth.User, storyID int64) error {
	return s.store.Remove(ctx, user.ID, storyID)
}

// Contains dice si la historia está en la biblioteca de user.
func (s *Service) Contains(ctx context.Context, user *auth.User, storyID int64) (bool, error) {
	return s.store.Contains(ctx, user.ID, storyID)
}

// Page devuelve una página de la biblioteca de user (page empieza en 1).
func (s *Service) Page(ctx context.Context, user *auth.User, page int) (View, error) {
	v := View{Page: max(page, 1)}
	// Se pide una de más para saber si hay página siguiente.
	list, err := s.store.List(ctx, user.ID, pageSize+1, (v.Page-1)*pageSize)
	if err != nil {
		return View{}, err
	}
	if len(list) > pageSize {
		list, v.HasNext = list[:pageSize], true
	}
	if v.Entries, err = s.entries(ctx, list); err != nil {
		return View{}, err
	}
	return v, nil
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

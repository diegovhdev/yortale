package notifications

import (
	"context"
	"log/slog"

	"github.com/diegovhdev/yortale/internal/auth"
)

const pageSize = 30

type store interface {
	CommentPosted(ctx context.Context, commentID int64) error
	Followed(ctx context.Context, followerID, followedID int64) error
	Unfollowed(ctx context.Context, followerID, followedID int64) error
	StoryPublished(ctx context.Context, storyID int64) error
	List(ctx context.Context, userID int64, limit, offset int) ([]Notification, error)
	UnreadCount(ctx context.Context, userID int64) (int, error)
	MarkRead(ctx context.Context, userID, upToID int64) error
}

type Service struct {
	store store
}

func NewService(store store) *Service {
	return &Service{store: store}
}

// ---------- Crear (lo llaman otras features) ----------
//
// No devuelven error: una notificación que no se pudo crear no debe deshacer ni impedir el
// comentario, el seguimiento o la publicación que la provocó, así que el fallo solo se registra.

// CommentPosted cumple comments.Notifier: avisa de un comentario nuevo a quien escribió el
// comentario al que responde y al autor de la historia.
func (s *Service) CommentPosted(ctx context.Context, commentID int64) {
	logFailure(s.store.CommentPosted(ctx, commentID), "comment_id", commentID)
}

// Followed cumple follows.Notifier: avisa a followedID de su seguidor nuevo.
func (s *Service) Followed(ctx context.Context, followerID, followedID int64) {
	logFailure(s.store.Followed(ctx, followerID, followedID), "follower_id", followerID, "followed_id", followedID)
}

// Unfollowed cumple follows.Notifier: retira el aviso de seguidor si no se había leído.
func (s *Service) Unfollowed(ctx context.Context, followerID, followedID int64) {
	logFailure(s.store.Unfollowed(ctx, followerID, followedID), "follower_id", followerID, "followed_id", followedID)
}

// StoryPublished cumple stories.Notifier: avisa a los seguidores del autor de su historia nueva.
func (s *Service) StoryPublished(ctx context.Context, storyID int64) {
	logFailure(s.store.StoryPublished(ctx, storyID), "story_id", storyID)
}

func logFailure(err error, args ...any) {
	if err != nil {
		slog.Error("crear notificación", append([]any{"err", err}, args...)...)
	}
}

// ---------- Leer ----------

// Page devuelve una página de las notificaciones de user (page empieza en 1) y, si es la
// primera, las marca como leídas: las que eran nuevas salen destacadas esta vez y ya no
// cuentan en la cabecera.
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
	v.Notifications = list
	if v.Page == 1 && len(list) > 0 {
		if err := s.store.MarkRead(ctx, user.ID, list[0].ID); err != nil {
			return View{}, err
		}
	}
	return v, nil
}

// UnreadCount es cuántas notificaciones de user están sin leer.
func (s *Service) UnreadCount(ctx context.Context, user *auth.User) (int, error) {
	return s.store.UnreadCount(ctx, user.ID)
}

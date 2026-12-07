package moderation

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/diegovhdev/yortale/internal/auth"
	"github.com/diegovhdev/yortale/internal/platform/httpx"
)

type CommentReport struct {
	ID               int64
	CommentID        int64
	StoryTitle       string
	ChapterTitle     string
	Body             string
	Deleted          bool
	Reason           string
	Details          string
	ReporterUsername *string
	CreatedAt        time.Time
	AuthorUsername   *string // quien escribió el comentario; nil si su cuenta se borró
}

func (r CommentReport) URL() string { return fmt.Sprintf("/comments/%d", r.CommentID) }
func (r CommentReport) DeleteURL() string {
	return fmt.Sprintf("/moderation/comments/%d/delete", r.CommentID)
}
func (r CommentReport) DismissURL() string {
	return fmt.Sprintf("/moderation/comment-reports/%d/dismiss", r.ID)
}
func (r CommentReport) ReasonLabel() string { return commentReasonLabel(r.Reason) }

// AuthorModerationURL es la página de moderación de quien escribió el comentario ("" si su
// cuenta ya no existe), para suspenderla desde ahí si hace falta.
func (r CommentReport) AuthorModerationURL() string {
	if r.AuthorUsername == nil {
		return ""
	}
	return userModerationURL(*r.AuthorUsername)
}

func (s *Service) CommentReports(ctx context.Context) ([]CommentReport, error) {
	return s.store.CommentReports(ctx, maxCases)
}

func (s *Service) DeleteComment(ctx context.Context, actor *auth.User, id int64) error {
	if actor == nil || !actor.IsStaff() {
		return ErrForbidden
	}
	return s.store.DeleteComment(ctx, actor.ID, id)
}

func (s *Service) DismissCommentReport(ctx context.Context, actor *auth.User, id int64) error {
	if actor == nil || !actor.IsStaff() {
		return ErrForbidden
	}
	return s.store.DismissCommentReport(ctx, actor.ID, id)
}

func (h *Handler) DeleteComment(w http.ResponseWriter, r *http.Request) {
	h.commentAction(w, r, h.mod.DeleteComment)
}

func (h *Handler) DismissCommentReport(w http.ResponseWriter, r *http.Request) {
	h.commentAction(w, r, h.mod.DismissCommentReport)
}

func (h *Handler) commentAction(w http.ResponseWriter, r *http.Request,
	action func(context.Context, *auth.User, int64) error) {
	id, ok := parseID(r.PathValue("id"))
	if !ok {
		notFound(w)
		return
	}
	if err := action(r.Context(), auth.CurrentUser(r.Context()), id); err != nil && !errors.Is(err, ErrNoChange) {
		fail(w, err, "moderar comentario")
		return
	}
	httpx.Redirect(w, r, "/moderation")
}

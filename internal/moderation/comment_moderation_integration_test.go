package moderation

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/diegovhdev/yortale/internal/auth"
	"github.com/diegovhdev/yortale/internal/comments"
	"github.com/diegovhdev/yortale/internal/platform/dbtest"
	"github.com/diegovhdev/yortale/internal/stories"
)

func TestCommentModerationIntegration(t *testing.T) {
	pool := dbtest.New(t)
	ctx := context.Background()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	// La migración es repetible y mantiene los registros existentes.
	_, err := pool.Exec(ctx, `ALTER TABLE moderation_actions DROP CONSTRAINT moderation_actions_action_check;
		ALTER TABLE moderation_actions ADD CONSTRAINT moderation_actions_action_check CHECK
		(action IN ('hide_story','unhide_story','dismiss_reports','suspend_user','unsuspend_user','change_role'))`)
	must(err)
	migration, err := os.ReadFile("../../db/migrations/001_comment_moderation.sql")
	must(err)
	for range 2 {
		_, err = pool.Exec(ctx, string(migration))
		must(err)
	}
	author := withRole(t, pool, "autora", auth.RoleUser)
	reader := withRole(t, pool, "lector", auth.RoleUser)
	mod := withRole(t, pool, "moderador", auth.RoleModerator)
	users := auth.NewService(auth.NewUserRepository(pool), auth.NewSessionRepository(pool), nil)
	storySvc := stories.NewService(stories.NewStoryRepository(pool), stories.NewChapterRepository(pool), stories.NewLanguageRepository(pool), users, nil)
	repo := NewRepository(pool)
	svc := NewService(repo, storySvc, users)
	commentSvc := comments.NewService(comments.NewRepository(pool), storySvc)
	var storyID, chapterID int64
	must(pool.QueryRow(ctx, `INSERT INTO stories (author_id,title,slug,status) VALUES ($1,'Historia','historia','ongoing') RETURNING id`, author.ID).Scan(&storyID))
	must(pool.QueryRow(ctx, `INSERT INTO chapters (story_id,position,title,content,is_published) VALUES ($1,1,'Uno','Texto',true) RETURNING id`, storyID).Scan(&chapterID))
	create := func(body string, parent *int64) int64 {
		t.Helper()
		var id int64
		must(pool.QueryRow(ctx, `INSERT INTO comments (user_id,story_id,chapter_id,body,parent_id) VALUES ($1,$2,$3,$4,$5) RETURNING id`, author.ID, storyID, chapterID, body, parent).Scan(&id))
		return id
	}
	commentID := create("Texto que debe quedar en el historial", nil)
	replyID := create("Respuesta que se conserva", &commentID)
	otherID := create("Otro comentario", nil)
	report := func(id, reporter int64) {
		t.Helper()
		must(repo.CreateReport(ctx, ReportParams{ReporterID: reporter, StoryID: storyID, ChapterID: chapterID, CommentID: id, Reason: "spam"}))
	}
	report(commentID, reader.ID)
	report(commentID, mod.ID)
	report(otherID, reader.ID)
	must(repo.CreateReport(ctx, ReportParams{ReporterID: reader.ID, StoryID: storyID, Reason: "spam"}))
	queue, err := svc.CommentReports(ctx)
	must(err)
	if len(queue) != 3 || queue[0].Body != "Texto que debe quedar en el historial" || queue[0].URL() != fmt.Sprintf("/comments/%d", commentID) {
		t.Fatalf("cola: %+v", queue)
	}
	for _, actor := range []*auth.User{nil, reader} {
		if err := svc.DeleteComment(ctx, actor, commentID); !errors.Is(err, ErrForbidden) {
			t.Fatalf("borrado sin permiso: %v", err)
		}
		if err := svc.DismissCommentReport(ctx, actor, queue[0].ID); !errors.Is(err, ErrForbidden) {
			t.Fatalf("descarte sin permiso: %v", err)
		}
	}
	must(svc.DismissCommentReport(ctx, mod, queue[0].ID))
	queue, err = svc.CommentReports(ctx)
	must(err)
	if len(queue) != 2 {
		t.Fatalf("descartar uno afectó otros: %+v", queue)
	}
	// Un fallo al registrar al moderador revierte también el borrado y el cierre del reporte.
	if err := svc.DeleteComment(ctx, &auth.User{ID: -1, Role: auth.RoleModerator}, commentID); err == nil {
		t.Fatal("se esperaba fallo de FK")
	}
	var deleted bool
	must(pool.QueryRow(ctx, `SELECT deleted_at IS NOT NULL FROM comments WHERE id=$1`, commentID).Scan(&deleted))
	if deleted {
		t.Fatal("el borrado no se revirtió")
	}
	// Dos moderadores no deben registrar dos veces el mismo borrado.
	var wg sync.WaitGroup
	results := make(chan error, 2)
	for range 2 {
		wg.Add(1)
		go func() { defer wg.Done(); results <- svc.DeleteComment(ctx, mod, commentID) }()
	}
	wg.Wait()
	close(results)
	success := 0
	for err := range results {
		if err == nil {
			success++
		} else if !errors.Is(err, ErrNotFound) {
			t.Fatal(err)
		}
	}
	if success != 1 {
		t.Fatalf("borrados exitosos = %d", success)
	}
	queue, err = svc.CommentReports(ctx)
	must(err)
	if len(queue) != 1 || queue[0].CommentID != otherID {
		t.Fatalf("cola tras borrar: %+v", queue)
	}
	var status string
	must(pool.QueryRow(ctx, `SELECT status FROM reports WHERE comment_id=$1 AND reporter_id=$2`, commentID, mod.ID).Scan(&status))
	if status != StatusResolved {
		t.Fatalf("estado = %s", status)
	}
	must(pool.QueryRow(ctx, `SELECT deleted_at IS NOT NULL FROM comments WHERE id=$1`, replyID).Scan(&deleted))
	if deleted {
		t.Fatal("se borró la respuesta")
	}
	if err := repo.CreateReport(ctx, ReportParams{ReporterID: reader.ID, StoryID: storyID, ChapterID: chapterID, CommentID: commentID, Reason: "spam"}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("reportar borrado: %v", err)
	}
	// Las acciones sobre historias no cierran reportes de comentarios.
	must(svc.HideStory(ctx, mod, storyID, "Motivo"))
	queue, err = svc.CommentReports(ctx)
	must(err)
	if len(queue) != 1 {
		t.Fatal("ocultar historia cerró reportes de comentarios")
	}
	must(svc.UnhideStory(ctx, mod, storyID))
	// Borrar desde el capítulo usa el mismo registro de moderación.
	_, err = commentSvc.Delete(ctx, mod, otherID)
	must(err)
	actions, err := repo.Actions(ctx, ActionFilter{StoryID: storyID}, 100, 0)
	must(err)
	deletions := 0
	for _, a := range actions {
		if a.Action == ActionDeleteComment {
			deletions++
			if a.Details == "" || a.ModeratorUsername == nil {
				t.Fatalf("historial incompleto: %+v", a)
			}
		}
	}
	if deletions != 2 {
		t.Fatalf("borrados en historial = %d", deletions)
	}
	_, err = pool.Exec(ctx, `DELETE FROM stories WHERE id=$1`, storyID)
	must(err)
	actions, err = repo.Actions(ctx, ActionFilter{}, 100, 0)
	must(err)
	found := false
	for _, a := range actions {
		if a.Action == ActionDeleteComment && strings.Contains(a.Details, "Texto que debe quedar en el historial") {
			found = true
		}
	}
	if !found {
		t.Fatal("se perdió el historial al borrar la historia")
	}
}

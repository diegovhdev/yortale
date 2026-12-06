package moderation

import (
	"context"
	"errors"
	"testing"

	"github.com/diegovhdev/yortale/internal/platform/dbtest"
)

func TestCommentReportRepositoryIntegration(t *testing.T) {
	pool := dbtest.New(t)
	ctx := context.Background()
	repo := NewRepository(pool)
	authorID := dbtest.CreateUser(t, pool, "autora")
	readerID := dbtest.CreateUser(t, pool, "lector")
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	var storyID, chapterID, commentID, replyID int64
	must(pool.QueryRow(ctx, `INSERT INTO stories (author_id, title, slug, status)
		VALUES ($1, 'Historia', 'historia', 'ongoing') RETURNING id`, authorID).Scan(&storyID))
	must(pool.QueryRow(ctx, `INSERT INTO chapters (story_id, position, title, content, is_published)
		VALUES ($1, 1, 'Uno', 'Texto', true) RETURNING id`, storyID).Scan(&chapterID))
	must(pool.QueryRow(ctx, `INSERT INTO comments (user_id, story_id, chapter_id, body)
		VALUES ($1, $2, $3, 'Comentario') RETURNING id`, authorID, storyID, chapterID).Scan(&commentID))
	must(pool.QueryRow(ctx, `INSERT INTO comments (user_id, story_id, chapter_id, parent_id, body)
		VALUES ($1, $2, $3, $4, 'Respuesta') RETURNING id`, authorID, storyID, chapterID, commentID).Scan(&replyID))

	for _, id := range []int64{commentID, replyID} {
		c, err := repo.ReportableComment(ctx, id)
		must(err)
		if c.ID != id || c.StoryID != storyID || c.ChapterID != chapterID || c.Body == "" ||
			c.AuthorID == nil || *c.AuthorID != authorID || c.ChapterTitle != "Uno" {
			t.Fatalf("contexto del comentario: %+v", c)
		}
	}

	// El capítulo y cada comentario son destinos distintos, aunque pertenezcan al mismo hilo.
	for _, id := range []int64{0, commentID, replyID, commentID, replyID, 0} {
		must(repo.CreateReport(ctx, ReportParams{ReporterID: readerID, StoryID: storyID,
			ChapterID: chapterID, CommentID: id, Reason: "spam"}))
	}
	var total, linked int
	must(pool.QueryRow(ctx, `SELECT count(*), count(*) FILTER (WHERE comment_id IS NOT NULL
		AND story_id = $1 AND chapter_id = $2) FROM reports`, storyID, chapterID).Scan(&total, &linked))
	if total != 3 || linked != 2 {
		t.Fatalf("reportes = %d, vinculados = %d; esperado 3 y 2", total, linked)
	}

	// Cerrar un reporte permite volver a reportar; no afecta a los otros destinos.
	_, err := pool.Exec(ctx, `UPDATE reports SET status = 'dismissed' WHERE comment_id = $1`, commentID)
	must(err)
	must(repo.CreateReport(ctx, ReportParams{ReporterID: readerID, StoryID: storyID,
		ChapterID: chapterID, CommentID: commentID, Reason: "harassment", Details: "Reincidencia"}))
	must(pool.QueryRow(ctx, `SELECT count(*) FROM reports`).Scan(&total))
	if total != 4 {
		t.Fatalf("reportes tras reabrir = %d; esperado 4", total)
	}

	_, err = pool.Exec(ctx, `UPDATE comments SET deleted_at = now() WHERE id = $1`, commentID)
	must(err)
	if _, err := repo.ReportableComment(ctx, commentID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("comentario borrado: %v", err)
	}
	// Una respuesta sigue siendo reportable si solo se borró su comentario principal.
	_, err = repo.ReportableComment(ctx, replyID)
	must(err)
	_, err = pool.Exec(ctx, `UPDATE chapters SET is_published = false WHERE id = $1`, chapterID)
	must(err)
	if _, err := repo.ReportableComment(ctx, replyID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("capítulo borrador: %v", err)
	}
	if _, err := repo.ReportableComment(ctx, -1); !errors.Is(err, ErrNotFound) {
		t.Fatalf("comentario inexistente: %v", err)
	}
}

package server

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"github.com/diegovhdev/yortale/internal/auth"
	"github.com/diegovhdev/yortale/internal/comments"
	"github.com/diegovhdev/yortale/internal/follows"
	"github.com/diegovhdev/yortale/internal/library"
	"github.com/diegovhdev/yortale/internal/moderation"
	"github.com/diegovhdev/yortale/internal/notifications"
	"github.com/diegovhdev/yortale/internal/platform/dbtest"
	"github.com/diegovhdev/yortale/internal/stories"
)

func TestCommentReportsHTTPIntegration(t *testing.T) {
	pool := dbtest.New(t)
	ctx := context.Background()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	authSvc := auth.NewService(auth.NewUserRepository(pool), auth.NewSessionRepository(pool), nil)
	storySvc := stories.NewService(stories.NewStoryRepository(pool), stories.NewChapterRepository(pool), stories.NewLanguageRepository(pool), authSvc, nil)
	commentSvc := comments.NewService(comments.NewRepository(pool), storySvc)
	router := NewRouter(Deps{Auth: authSvc, Stories: storySvc, Comments: commentSvc,
		Follows:       follows.NewService(follows.NewRepository(pool), authSvc),
		Notifications: notifications.NewService(notifications.NewRepository(pool)),
		Library:       library.NewService(library.NewRepository(pool), storySvc, authSvc),
		Moderation:    moderation.NewService(moderation.NewRepository(pool), storySvc, authSvc)})
	author := dbtest.CreateUser(t, pool, "autora")
	reader := dbtest.CreateUser(t, pool, "lectora")
	authorToken, _, err := authSvc.StartSession(ctx, author)
	must(err)
	readerToken, _, err := authSvc.StartSession(ctx, reader)
	must(err)
	story, err := storySvc.Create(ctx, author, stories.StoryInput{Title: "Historia de prueba", Kind: stories.KindOriginal,
		Synopsis: strings.Repeat("Una historia de prueba. ", 5), Language: "es", ContentRating: "general", Warnings: []string{stories.WarningNone}})
	must(err)
	_, chapter, err := storySvc.CreateChapter(ctx, author, story.ID, stories.ChapterInput{
		Title: "Uno", Content: strings.Repeat("Había una vez. ", 40), Publish: true})
	must(err)
	_, comment, err := commentSvc.Create(ctx, &auth.User{ID: reader}, chapter.ID, comments.Input{Body: "Texto <script>alert(1)</script>"})
	must(err)
	do := func(method, path, token string, form url.Values, htmx bool) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader(form.Encode()))
		if token != "" {
			req.AddCookie(&http.Cookie{Name: auth.SessionCookieName, Value: token})
		}
		if form != nil {
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		}
		if htmx {
			req.Header.Set("HX-Request", "true")
		}
		req.Header.Set("Sec-Fetch-Site", "same-origin")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec
	}
	check := func(rec *httptest.ResponseRecorder, code int, wants ...string) {
		t.Helper()
		if rec.Code != code {
			t.Fatalf("estado %d; esperado %d: %s", rec.Code, code, rec.Body.String())
		}
		for _, want := range wants {
			if !strings.Contains(rec.Body.String(), want) {
				t.Errorf("falta %q", want)
			}
		}
	}
	form := url.Values{"story": {strconv.FormatInt(story.ID, 10)}, "chapter": {strconv.FormatInt(chapter.ID, 10)},
		"comment": {strconv.FormatInt(comment.ID, 10)}, "reason": {"other"}}
	check(do("GET", comment.ReportURL(), "", nil, false), http.StatusSeeOther)
	check(do("POST", "/reports", "", form, false), http.StatusSeeOther)
	rec := do("GET", comment.ReportURL(), authorToken, nil, false)
	check(rec, http.StatusOK, "Reportar comentario", "&lt;script&gt;", "Detalles (opcional)", `name="comment"`)
	if strings.Contains(rec.Body.String(), "<script>alert(1)</script>") {
		t.Fatal("texto del comentario sin escapar")
	}
	check(do("GET", comment.ReportURL(), readerToken, nil, false), http.StatusOK, "No puedes reportar tu propio contenido")
	check(do("POST", "/reports", readerToken, form, false), http.StatusForbidden)
	form.Set("comment", "-1")
	check(do("POST", "/reports", authorToken, form, false), http.StatusNotFound)
	form.Set("comment", strconv.FormatInt(comment.ID, 10))
	form.Set("story", "999999")
	check(do("POST", "/reports", authorToken, form, false), http.StatusNotFound)
	check(do("GET", "/reports/new?"+form.Encode(), authorToken, nil, false), http.StatusNotFound)
	form.Set("story", strconv.FormatInt(story.ID, 10))
	for _, htmx := range []bool{false, true} {
		form.Set("details", strings.Repeat("ñ", 1001))
		check(do("POST", "/reports", authorToken, form, htmx), http.StatusUnprocessableEntity, `name="comment"`, "1000 caracteres")
		form.Set("details", "")
		rec = do("POST", "/reports", authorToken, form, htmx)
		want := fmt.Sprintf("/reports/sent?story=%d&comment=%d", story.ID, comment.ID)
		if htmx {
			check(rec, http.StatusOK)
			if rec.Header().Get("HX-Redirect") != want {
				t.Fatal("redirección htmx incorrecta")
			}
		} else {
			check(rec, http.StatusSeeOther)
			if rec.Header().Get("Location") != want {
				t.Fatal("redirección incorrecta")
			}
		}
		check(do("GET", want, authorToken, nil, false), http.StatusOK, "Volver al comentario", comment.URL())
	}
	var count int
	must(pool.QueryRow(ctx, `SELECT count(*) FROM reports WHERE comment_id=$1 AND chapter_id=$2 AND story_id=$3 AND reporter_id=$4`,
		comment.ID, chapter.ID, story.ID, author).Scan(&count))
	if count != 1 {
		t.Fatalf("reportes guardados = %d; esperado 1", count)
	}
	staffID := dbtest.CreateUser(t, pool, "moderadora")
	_, err = pool.Exec(ctx, `UPDATE users SET role='moderator' WHERE id=$1`, staffID)
	must(err)
	staffToken, _, err := authSvc.StartSession(ctx, staffID)
	must(err)
	var reportID int64
	must(pool.QueryRow(ctx, `SELECT id FROM reports WHERE comment_id=$1`, comment.ID).Scan(&reportID))
	deleteURL := fmt.Sprintf("/moderation/comments/%d/delete", comment.ID)
	dismissURL := fmt.Sprintf("/moderation/comment-reports/%d/dismiss", reportID)
	check(do("GET", "/moderation", authorToken, nil, false), http.StatusForbidden)
	check(do("POST", deleteURL, authorToken, url.Values{}, false), http.StatusForbidden)
	check(do("POST", dismissURL, authorToken, url.Values{}, false), http.StatusForbidden)
	check(do("GET", "/moderation", staffToken, nil, false), http.StatusOK,
		"Comentarios reportados", "&lt;script&gt;", comment.URL(), deleteURL, dismissURL)
	check(do("POST", dismissURL, staffToken, url.Values{}, false), http.StatusSeeOther)
	check(do("GET", "/moderation", staffToken, nil, false), http.StatusOK, "No hay reportes pendientes")
	check(do("POST", "/reports", authorToken, form, false), http.StatusSeeOther)
	check(do("POST", deleteURL, staffToken, url.Values{}, false), http.StatusSeeOther)
	check(do("GET", "/moderation", staffToken, nil, false), http.StatusOK, "No hay reportes pendientes")
	check(do("GET", "/moderation/log", staffToken, nil, false), http.StatusOK, "Borró el comentario", "&lt;script&gt;")
	_, _, err = storySvc.UpdateChapter(ctx, author, chapter.ID, stories.ChapterInput{Title: "Uno", Content: "Borrador", Publish: false})
	// La disponibilidad se comprueba otra vez al enviar, aunque el formulario ya estuviera abierto.
	if err != nil {
		t.Fatal(err)
	}
	check(do("GET", comment.ReportURL(), authorToken, nil, false), http.StatusNotFound)
	check(do("POST", "/reports", authorToken, form, false), http.StatusNotFound)
}

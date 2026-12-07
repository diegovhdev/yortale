package server

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"net/url"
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

func TestCoverModerationHTTPIntegration(t *testing.T) {
	pool := dbtest.New(t)
	ctx := context.Background()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	users := auth.NewService(auth.NewUserRepository(pool), auth.NewSessionRepository(pool), nil)
	covers := &memCovers{live: map[string]bool{}}
	storySvc := stories.NewService(stories.NewStoryRepository(pool), stories.NewChapterRepository(pool), stories.NewLanguageRepository(pool), users, covers)
	modSvc := moderation.NewService(moderation.NewRepository(pool), storySvc, users)
	modSvc.SetCoverStore(covers)
	router := NewRouter(Deps{Auth: users, Stories: storySvc, Comments: comments.NewService(comments.NewRepository(pool), storySvc),
		Library: library.NewService(library.NewRepository(pool), storySvc, users), Follows: follows.NewService(follows.NewRepository(pool), users),
		Notifications: notifications.NewService(notifications.NewRepository(pool)), Moderation: modSvc})
	author := dbtest.CreateUser(t, pool, "portadista")
	staff := dbtest.CreateUser(t, pool, "moderadora")
	_, err := pool.Exec(ctx, `UPDATE users SET role='moderator' WHERE id=$1`, staff)
	must(err)
	authorToken, _, err := users.StartSession(ctx, author)
	must(err)
	staffToken, _, err := users.StartSession(ctx, staff)
	must(err)
	var img bytes.Buffer
	must(png.Encode(&img, image.NewRGBA(image.Rect(0, 0, 400, 600))))
	in := stories.StoryInput{Title: "Portada moderada", Kind: stories.KindOriginal, Synopsis: strings.Repeat("Historia de prueba. ", 8), Language: "es", ContentRating: "general", Warnings: []string{stories.WarningNone},
		Cover: &stories.CoverUpload{File: bytes.NewReader(img.Bytes()), Size: int64(img.Len())}}
	story, err := storySvc.Create(ctx, author, in)
	must(err)
	_, _, err = storySvc.CreateChapter(ctx, author, story.ID, stories.ChapterInput{Title: "Uno", Content: strings.Repeat("Había una vez. ", 40), Publish: true})
	must(err)
	oldURL := story.CoverURL
	story, err = storySvc.Visible(ctx, nil, story.ID)
	must(err)
	path := fmt.Sprintf("/moderation/stories/%d/cover/remove", story.ID)
	do := func(method, path, token string, form url.Values, hx bool) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, strings.NewReader(form.Encode()))
		if token != "" {
			req.AddCookie(&http.Cookie{Name: auth.SessionCookieName, Value: token})
		}
		if form != nil {
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		}
		if hx {
			req.Header.Set("HX-Request", "true")
		}
		req.Header.Set("Sec-Fetch-Site", "same-origin")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec
	}
	check := func(rec *httptest.ResponseRecorder, status int, wants ...string) {
		t.Helper()
		if rec.Code != status {
			t.Fatalf("estado=%d; esperado=%d: %s", rec.Code, status, rec.Body.String())
		}
		for _, want := range wants {
			if !strings.Contains(rec.Body.String(), want) {
				t.Errorf("falta %q", want)
			}
		}
	}
	form := url.Values{"cover_url": {oldURL}, "cover_reason": {""}}
	check(do("POST", path, "", form, false), http.StatusSeeOther)
	check(do("POST", path, authorToken, form, false), http.StatusForbidden)
	check(do("GET", story.ModerationURL(), staffToken, nil, false), http.StatusOK, "Portada actual", "Quitar portada", story.CoverSrc())
	for _, hx := range []bool{false, true} {
		check(do("POST", path, staffToken, form, hx), http.StatusUnprocessableEntity, "Indica por qué", `id="cover-moderation"`)
	}
	form.Set("cover_reason", "Imagen inapropiada")
	form.Set("cover_url", "https://example.com/manipulada")
	check(do("POST", path, staffToken, form, true), http.StatusConflict, "La portada cambió", oldURL)
	form.Set("cover_url", oldURL)
	rec := do("POST", path, staffToken, form, true)
	check(rec, http.StatusOK)
	if rec.Header().Get("HX-Redirect") != story.ModerationURL() {
		t.Fatal("redirección incorrecta")
	}
	if covers.live[oldURL] {
		t.Fatal("no se eliminó la imagen del servicio")
	}
	check(do("GET", story.ModerationURL(), staffToken, nil, false), http.StatusOK, "cover-generated", "Quitó la portada", "Imagen inapropiada")
	check(do("GET", story.URL(), "", nil, false), http.StatusOK, "cover-generated", story.Title)
	// El autor puede volver a subir una portada desde el flujo habitual.
	in.Status = "ongoing"
	in.Cover = &stories.CoverUpload{File: bytes.NewReader(img.Bytes()), Size: int64(img.Len())}
	story, err = storySvc.Update(ctx, author, story.ID, in)
	must(err)
	if !story.HasCover() || !covers.live[story.CoverURL] {
		t.Fatal("no se pudo reponer la portada")
	}
	check(do("POST", path, staffToken, form, false), http.StatusConflict, "La portada cambió")
	form.Set("cover_url", story.CoverURL)
	check(do("POST", path, staffToken, form, false), http.StatusSeeOther)
	check(do("GET", story.URL(), "", nil, false), http.StatusOK, "cover-generated")
}

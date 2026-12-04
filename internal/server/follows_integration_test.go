package server

import (
	"context"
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

// TestFollowsIntegration sigue y deja de seguir a una autora desde su perfil, con y sin htmx,
// y comprueba el número de seguidores que ven ella, otra cuenta y un visitante.
func TestFollowsIntegration(t *testing.T) {
	pool := dbtest.New(t)
	ctx := context.Background()
	authSvc := auth.NewService(auth.NewUserRepository(pool), auth.NewSessionRepository(pool), nil)
	storySvc := stories.NewService(stories.NewStoryRepository(pool), stories.NewChapterRepository(pool),
		stories.NewLanguageRepository(pool), authSvc, nil)
	router := NewRouter(Deps{
		Auth:          authSvc,
		Stories:       storySvc,
		Comments:      comments.NewService(comments.NewRepository(pool), storySvc),
		Library:       library.NewService(library.NewRepository(pool), storySvc, authSvc),
		Follows:       follows.NewService(follows.NewRepository(pool), authSvc),
		Notifications: notifications.NewService(notifications.NewRepository(pool)),
		Moderation:    moderation.NewService(moderation.NewRepository(pool), storySvc, authSvc),
	})

	session := func(username string) string {
		t.Helper()
		token, _, err := authSvc.StartSession(ctx, dbtest.CreateUser(t, pool, username))
		if err != nil {
			t.Fatal(err)
		}
		return token
	}
	author, reader := session("autora"), session("lectora")

	do := func(token, method, path string, form url.Values, htmx bool) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader(form.Encode()))
		if token != "" {
			req.AddCookie(&http.Cookie{Name: auth.SessionCookieName, Value: token})
		}
		req.Header.Set("Sec-Fetch-Site", "same-origin")
		if form != nil {
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		}
		if htmx {
			req.Header.Set("HX-Request", "true")
		}
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec
	}
	want := func(rec *httptest.ResponseRecorder, status int, what string, wants ...string) {
		t.Helper()
		if rec.Code != status {
			t.Fatalf("%s: estado %d, se esperaba %d", what, rec.Code, status)
		}
		for _, w := range wants {
			if !strings.Contains(rec.Body.String(), w) {
				t.Errorf("%s no contiene %q", what, w)
			}
		}
	}

	want(do(reader, http.MethodGet, "/users/autora", nil, false), http.StatusOK, "el perfil sin seguirla",
		"0 seguidores", `action="/users/autora/follow"`, `aria-pressed="false"`)

	// Con htmx responde el bloque en su nuevo estado; seguirla dos veces no cuenta dos.
	for range 2 {
		want(do(reader, http.MethodPost, "/users/autora/follow", url.Values{}, true), http.StatusOK,
			"el bloque tras seguirla", "Siguiendo", "1 seguidor<", `action="/users/autora/follow/remove"`)
	}
	want(do(author, http.MethodGet, "/users/autora", nil, false), http.StatusOK, "su propio perfil", "1 seguidor<")
	if body := do(author, http.MethodGet, "/users/autora", nil, false).Body.String(); strings.Contains(body, "/users/autora/follow") {
		t.Error("la autora ve el botón para seguirse a sí misma")
	}
	want(do("", http.MethodGet, "/users/autora", nil, false), http.StatusOK, "el perfil para un visitante",
		"1 seguidor<", `href="/login?next=%2Fusers%2Fautora"`)

	// Sin JS vuelve al perfil, con el username tal como está guardado.
	rec := do(reader, http.MethodPost, "/users/AUTORA/follow/remove", url.Values{}, false)
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/users/autora" {
		t.Fatalf("dejar de seguir sin JS: %d → %q; se esperaba 303 → /users/autora", rec.Code, rec.Header().Get("Location"))
	}
	want(do(reader, http.MethodGet, "/users/autora", nil, false), http.StatusOK, "el perfil tras dejar de seguirla",
		"0 seguidores", `aria-pressed="false"`)

	want(do(reader, http.MethodPost, "/users/lectora/follow", url.Values{}, true), http.StatusForbidden,
		"seguirse a sí misma", "No puedes seguirte a ti mismo")
	want(do(reader, http.MethodPost, "/users/nadie/follow", url.Values{}, true), http.StatusNotFound, "seguir a quien no existe")
	// Sin sesión, seguir lleva a iniciarla.
	if rec := do("", http.MethodPost, "/users/autora/follow", url.Values{}, false); rec.Code != http.StatusSeeOther ||
		!strings.HasPrefix(rec.Header().Get("Location"), "/login") {
		t.Fatalf("seguir sin sesión: %d → %q; se esperaba 303 → /login", rec.Code, rec.Header().Get("Location"))
	}
}

package server

import (
	"context"
	"fmt"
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

// TestLibraryIntegration usa la biblioteca a través del router completo, con y sin htmx:
// el botón de la historia, la página /library, quitar desde ella y el inicio.
func TestLibraryIntegration(t *testing.T) {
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

	authorID := dbtest.CreateUser(t, pool, "escritora")
	token, _, err := authSvc.StartSession(ctx, dbtest.CreateUser(t, pool, "lectora"))
	if err != nil {
		t.Fatal(err)
	}
	story, err := storySvc.Create(ctx, authorID, stories.StoryInput{Title: "La biblioteca", Kind: stories.KindOriginal,
		Synopsis: strings.Repeat("Una historia de prueba. ", 5),
		Language: "es", ContentRating: "general", Warnings: []string{stories.WarningNone}})
	if err != nil {
		t.Fatal(err)
	}
	_, chapter, err := storySvc.CreateChapter(ctx, authorID, story.ID,
		stories.ChapterInput{Title: "Primero", Content: strings.Repeat("Había una vez. ", 40), Publish: true})
	if err != nil {
		t.Fatal(err)
	}
	if story, err = storySvc.Story(ctx, story.ID); err != nil {
		t.Fatal(err)
	}

	do := func(method, path string, form url.Values, htmx bool) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader(form.Encode()))
		req.AddCookie(&http.Cookie{Name: auth.SessionCookieName, Value: token})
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
	wantIn := func(rec *httptest.ResponseRecorder, status int, what string, wants ...string) {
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
	addURL := fmt.Sprintf("/stories/%d/library", story.ID)

	wantIn(do(http.MethodGet, story.URL(), nil, false), http.StatusOK, "la historia", "Añadir a mi biblioteca")
	wantIn(do(http.MethodGet, "/library", nil, false), http.StatusOK, "la biblioteca vacía", "Aún no has guardado")

	// Con htmx responde el botón en su nuevo estado.
	wantIn(do(http.MethodPost, addURL, url.Values{"next": {story.URL()}}, true), http.StatusOK,
		"el botón tras añadir", "En tu biblioteca", addURL+"/remove")

	// Sin JS vuelve a la página de origen (solo rutas del sitio).
	rec := do(http.MethodPost, addURL, url.Values{"next": {"https://otro.example/"}}, false)
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/" {
		t.Fatalf("añadir sin JS: %d → %q; se esperaba 303 → /", rec.Code, rec.Header().Get("Location"))
	}

	wantIn(do(http.MethodGet, "/library", nil, false), http.StatusOK, "la biblioteca",
		"La biblioteca", "Aún no la has empezado", "Empezar a leer", chapter.URL(story))

	// Tras leer el capítulo está al día, y así lo dice la columna lateral.
	wantIn(do(http.MethodGet, chapter.URL(story), nil, false), http.StatusOK, "el capítulo", "En tu biblioteca")
	wantIn(do(http.MethodGet, "/library", nil, false), http.StatusOK, "la biblioteca al día", "Estás al día")
	wantIn(do(http.MethodGet, "/", nil, false), http.StatusOK, "la columna al día", "Último leído", "Al día")

	// Con un capítulo nuevo, la columna lleva a él.
	_, next, err := storySvc.CreateChapter(ctx, authorID, story.ID,
		stories.ChapterInput{Title: "Segundo", Content: strings.Repeat("Y entonces pasó. ", 40), Publish: true})
	if err != nil {
		t.Fatal(err)
	}
	wantIn(do(http.MethodGet, "/", nil, false), http.StatusOK, "la columna con un capítulo nuevo",
		"Seguir →", "1 nuevo", next.URL(story))

	// En la propia biblioteca no sale la ventana «Biblioteca»; leyendo un capítulo, ninguna.
	if body := do(http.MethodGet, "/library", nil, false).Body.String(); strings.Contains(body, "Último leído") {
		t.Error("la biblioteca repite la ventana «Biblioteca»")
	}
	if body := do(http.MethodGet, next.URL(story), nil, false).Body.String(); strings.Contains(body, `class="sidebar"`) {
		t.Error("la lectura de un capítulo muestra la columna lateral")
	}

	// Favorita: con htmx responde el botón con el contador al día; sale en su pestaña, en sus
	// favoritas públicas y primero al ordenar por favoritas, con los dos contadores.
	favURL := fmt.Sprintf("/stories/%d/favorite", story.ID)
	wantIn(do(http.MethodPost, favURL, url.Values{"next": {story.URL()}}, true), http.StatusOK,
		"el botón de favorita", `aria-pressed="true"`, favURL+"/remove", ">1</span>")
	wantIn(do(http.MethodGet, "/library/favorites", nil, false), http.StatusOK, "la pestaña de favoritas",
		"Tus favoritas son <strong>públicas</strong>", story.Title)
	wantIn(do(http.MethodGet, "/users/lectora/favorites", nil, false), http.StatusOK, "las favoritas públicas", story.Title)
	wantIn(do(http.MethodGet, "/stories?sort=favorites", nil, false), http.StatusOK, "explorar por favoritas",
		"1 siguiendo", "1 favorito")
	// Está en la biblioteca, así que no sale entre las leídas fuera de ella.
	wantIn(do(http.MethodGet, "/library/history", nil, false), http.StatusOK, "las leídas recientemente",
		"No tienes lecturas fuera de tu biblioteca")

	// Quitarla desde la biblioteca con htmx sustituye la tarjeta por el aviso con «Deshacer».
	wantIn(do(http.MethodPost, addURL+"/remove", url.Values{"next": {"/library"}, "view": {"library"}}, true),
		http.StatusOK, "el aviso al quitar", "Quitada de tu biblioteca", `action="`+addURL+`"`)
	wantIn(do(http.MethodGet, "/library", nil, false), http.StatusOK, "la biblioteca tras quitarla", "Aún no has guardado")
}

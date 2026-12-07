package server

import (
	"context"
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

// TestNotificationsIntegration crea los cuatro tipos de notificación (seguidor, historia nueva,
// comentario y respuesta) con las features que los provocan, y comprueba el número de la
// cabecera, la página /notifications, que abrirla las marca como leídas y que lo que deja de
// verse (un comentario borrado) deja de contar.
func TestNotificationsIntegration(t *testing.T) {
	pool := dbtest.New(t)
	ctx := context.Background()
	authSvc := auth.NewService(auth.NewUserRepository(pool), auth.NewSessionRepository(pool), nil)
	storySvc := stories.NewService(stories.NewStoryRepository(pool), stories.NewChapterRepository(pool),
		stories.NewLanguageRepository(pool), authSvc, nil)
	commentSvc := comments.NewService(comments.NewRepository(pool), storySvc)
	followSvc := follows.NewService(follows.NewRepository(pool), authSvc)
	notifSvc := notifications.NewService(notifications.NewRepository(pool))
	storySvc.SetNotifier(notifSvc)
	commentSvc.SetNotifier(notifSvc)
	followSvc.SetNotifier(notifSvc)
	router := NewRouter(Deps{
		Auth:          authSvc,
		Stories:       storySvc,
		Comments:      commentSvc,
		Library:       library.NewService(library.NewRepository(pool), storySvc, authSvc),
		Follows:       followSvc,
		Notifications: notifSvc,
		Moderation:    moderation.NewService(moderation.NewRepository(pool), storySvc, authSvc),
	})

	type account struct {
		user  *auth.User
		token string
	}
	newAccount := func(username string) account {
		t.Helper()
		token, _, err := authSvc.StartSession(ctx, dbtest.CreateUser(t, pool, username))
		if err != nil {
			t.Fatal(err)
		}
		u, err := authSvc.UserByUsername(ctx, username)
		if err != nil {
			t.Fatal(err)
		}
		return account{&u, token}
	}
	autora, lectora, otra := newAccount("autora"), newAccount("lectora"), newAccount("otra")

	do := func(a account, method, path string, form url.Values) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader(form.Encode()))
		req.AddCookie(&http.Cookie{Name: auth.SessionCookieName, Value: a.token})
		req.Header.Set("Sec-Fetch-Site", "same-origin")
		if form != nil {
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		}
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec
	}
	// wantUnread comprueba el número de la cabecera en el inicio.
	wantUnread := func(a account, n int) {
		t.Helper()
		body := do(a, http.MethodGet, "/", nil).Body.String()
		has := strings.Contains(body, "user-menu-badge")
		switch {
		case n == 0 && has:
			t.Errorf("%s: la cabecera muestra notificaciones sin leer y no debería", a.user.Username)
		case n > 0 && !strings.Contains(body, strconv.Itoa(n)+" notificaci"):
			t.Errorf("%s: la cabecera no dice %d sin leer", a.user.Username, n)
		}
	}

	// Seguir avisa; seguir y dejar de seguir antes de que lo lea no deja aviso.
	do(lectora, http.MethodPost, "/users/autora/follow", url.Values{})
	do(otra, http.MethodPost, "/users/autora/follow", url.Values{})
	do(otra, http.MethodPost, "/users/autora/follow/remove", url.Values{})
	wantUnread(autora, 1)

	// Publicar la historia (con su primer capítulo) avisa a los seguidores, una sola vez.
	story, err := storySvc.Create(ctx, autora.user.ID, stories.StoryInput{Title: "Avisos", Kind: stories.KindOriginal,
		Synopsis: strings.Repeat("Una historia de prueba. ", 5),
		Language: "es", ContentRating: "general", Warnings: []string{stories.WarningNone}})
	if err != nil {
		t.Fatal(err)
	}
	wantUnread(lectora, 0) // un borrador no avisa
	_, chapter, err := storySvc.CreateChapter(ctx, autora.user.ID, story.ID,
		stories.ChapterInput{Title: "Primero", Content: strings.Repeat("Había una vez. ", 40), Publish: true})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := storySvc.CreateChapter(ctx, autora.user.ID, story.ID,
		stories.ChapterInput{Title: "Segundo", Content: strings.Repeat("Y luego pasó algo. ", 40), Publish: true}); err != nil {
		t.Fatal(err)
	}
	wantUnread(lectora, 1)

	// Comentar avisa a la autora; responder, a quien escribió el comentario (y a la autora si
	// no es ella quien responde).
	_, top, err := commentSvc.Create(ctx, lectora.user, chapter.ID, comments.Input{Body: "¡Me encantó el principio!"})
	if err != nil {
		t.Fatal(err)
	}
	parent := strconv.FormatInt(top.ID, 10)
	if _, _, err := commentSvc.Create(ctx, autora.user, chapter.ID, comments.Input{Body: "¡Gracias!", ParentID: parent}); err != nil {
		t.Fatal(err)
	}
	_, reply, err := commentSvc.Create(ctx, otra.user, chapter.ID, comments.Input{Body: "Coincido.", ParentID: parent})
	if err != nil {
		t.Fatal(err)
	}
	wantUnread(autora, 3)  // seguidora, comentario de lectora, respuesta de otra
	wantUnread(lectora, 3) // historia nueva y dos respuestas
	wantUnread(otra, 0)

	// La página las muestra como nuevas y las marca como leídas.
	rec := do(autora, http.MethodGet, "/notifications", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("/notifications: estado %d", rec.Code)
	}
	for _, want := range []string{"empezó a seguirte", "comentó", "¡Me encantó el principio!", "Coincido.", "Nueva", "is-unread"} {
		if !strings.Contains(rec.Body.String(), want) {
			t.Errorf("las notificaciones de la autora no contienen %q", want)
		}
	}
	wantUnread(autora, 0)
	if body := do(autora, http.MethodGet, "/notifications", nil).Body.String(); strings.Contains(body, "is-unread") {
		t.Error("las notificaciones siguen como nuevas al volver a abrir la página")
	}
	body := do(lectora, http.MethodGet, "/notifications", nil).Body.String()
	for _, want := range []string{"publicó una historia nueva", "Avisos", "respondió a", "/comments/" + strconv.FormatInt(reply.ID, 10)} {
		if !strings.Contains(body, want) {
			t.Errorf("las notificaciones de la lectora no contienen %q", want)
		}
	}

	// Un comentario borrado deja de salir y de contar.
	if _, _, err := commentSvc.Create(ctx, otra.user, chapter.ID, comments.Input{Body: "Lo borraré."}); err != nil {
		t.Fatal(err)
	}
	wantUnread(autora, 1)
	threads, _, err := comments.NewRepository(pool).Threads(ctx, chapter.ID, 1, 0)
	if err != nil || len(threads) == 0 {
		t.Fatalf("buscar el último comentario: %v", err)
	}
	if _, err := commentSvc.Delete(ctx, otra.user, threads[0].ID); err != nil {
		t.Fatal(err)
	}
	wantUnread(autora, 0)
}

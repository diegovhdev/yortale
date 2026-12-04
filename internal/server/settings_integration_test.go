package server

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/png"
	"mime/multipart"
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

// TestSettingsIntegration usa la pestaña de la cuenta y la configuración a través del router
// completo: el menú de la cabecera, la foto de perfil, el nombre de usuario y la contraseña.
func TestSettingsIntegration(t *testing.T) {
	pool := dbtest.New(t)
	ctx := context.Background()
	avatars := &memCovers{live: map[string]bool{}}
	authSvc := auth.NewService(auth.NewUserRepository(pool), auth.NewSessionRepository(pool), avatars)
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

	const password = "contraseña-vieja"
	user, err := authSvc.Register(ctx, auth.RegisterInput{Username: "ajustes", Email: "ajustes@example.com",
		Password: password, PasswordConfirm: password, AcceptTerms: true})
	if err != nil {
		t.Fatal(err)
	}
	dbtest.CreateUser(t, pool, "ocupado")
	token, _, err := authSvc.StartSession(ctx, user.ID)
	if err != nil {
		t.Fatal(err)
	}
	otherToken, _, err := authSvc.StartSession(ctx, user.ID) // otro dispositivo
	if err != nil {
		t.Fatal(err)
	}

	do := func(req *http.Request, token string, htmx bool) *httptest.ResponseRecorder {
		t.Helper()
		if token != "" {
			req.AddCookie(&http.Cookie{Name: auth.SessionCookieName, Value: token})
		}
		req.Header.Set("Sec-Fetch-Site", "same-origin")
		if htmx {
			req.Header.Set("HX-Request", "true")
		}
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec
	}
	get := func(path, token string) string {
		t.Helper()
		rec := do(httptest.NewRequest(http.MethodGet, path, nil), token, false)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s = %d", path, rec.Code)
		}
		return rec.Body.String()
	}
	post := func(path string, form url.Values, htmx bool) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		return do(req, token, htmx)
	}
	postAvatar := func(img []byte, htmx bool) *httptest.ResponseRecorder {
		t.Helper()
		var body bytes.Buffer
		mw := multipart.NewWriter(&body)
		fw, _ := mw.CreateFormFile("avatar", "foto.png")
		_, _ = fw.Write(img)
		_ = mw.Close()
		req := httptest.NewRequest(http.MethodPost, "/settings/avatar", &body)
		req.Header.Set("Content-Type", mw.FormDataContentType())
		return do(req, token, htmx)
	}
	wantIn := func(page, what string, wants ...string) {
		t.Helper()
		for _, w := range wants {
			if !strings.Contains(page, w) {
				t.Errorf("%s no contiene %q", what, w)
			}
		}
	}
	wantStatus := func(rec *httptest.ResponseRecorder, code int, what string) {
		t.Helper()
		if rec.Code != code {
			t.Fatalf("%s = %d, quiero %d: %s", what, rec.Code, code, rec.Body)
		}
	}
	pngOf := func(w, h int) []byte {
		var buf bytes.Buffer
		if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, w, h))); err != nil {
			t.Fatal(err)
		}
		return buf.Bytes()
	}

	// La cabecera: el visitante ve los enlaces de entrar; el usuario, su pestaña con el menú.
	wantIn(get("/", ""), "el inicio sin sesión", `class="guest-links"`, `href="/login"`, `href="/register"`)
	home := get("/", token)
	wantIn(home, "el inicio con sesión", `class="user-menu"`, `href="/settings"`, `href="/my/stories"`,
		`action="/logout"`, "@ajustes", `avatar-generated`)
	if strings.Contains(home, `href="/moderation"`) {
		t.Error("el menú de un usuario normal enlaza al panel de moderación")
	}
	// El buscador de la cabecera va a Explorar; «Filtros» abre allí el desplegable de filtros.
	wantIn(home, "la cabecera", `class="header-search" action="/stories"`, `name="filters" value="1"`)
	if strings.Contains(get("/stories?q=perro", token), `<details class="search-filters" open`) {
		t.Error("los filtros de Explorar se abren sin pedirlo")
	}
	wantIn(get("/stories?q=perro&filters=1", token), "Explorar con filters=1", `<details class="search-filters" open`)
	wantIn(get("/stories?kind=fanfic", token), "Explorar con un filtro activo", `<details class="search-filters" open`)

	if rec := do(httptest.NewRequest(http.MethodGet, "/settings", nil), token, false); rec.Header().Get("Location") != "/settings/profile" {
		t.Errorf("/settings redirige a %q", rec.Header().Get("Location"))
	}

	// Foto de perfil: una demasiado pequeña se rechaza en su campo; una buena se sube y se ve.
	rec := postAvatar(pngOf(100, 100), true)
	wantStatus(rec, http.StatusUnprocessableEntity, "subir una foto pequeña")
	wantIn(rec.Body.String(), "el error de la foto", `id="avatar-form"`, "al menos 128 × 128")
	if strings.Contains(rec.Body.String(), "<html") {
		t.Error("con htmx se devolvió la página completa")
	}
	wantStatus(postAvatar(pngOf(300, 200), false), http.StatusSeeOther, "subir una foto")
	wantIn(get("/settings/profile?saved=avatar", token), "la configuración del perfil",
		"Foto de perfil actualizada", "f_auto/t_avatar_lg/avatars/1", "f_auto/t_avatar_md/avatars/1",
		`action="/settings/avatar/delete"`)
	wantIn(get("/users/ajustes", token), "el perfil público", "f_auto/t_avatar_lg/avatars/1")
	wantStatus(postAvatar(pngOf(200, 200), false), http.StatusSeeOther, "cambiar la foto")
	if avatars.live["https://res.cloudinary.com/test/image/upload/avatars/1"] || !avatars.live["https://res.cloudinary.com/test/image/upload/avatars/2"] {
		t.Errorf("tras cambiar la foto quedan %v; la vieja debía borrarse", avatars.live)
	}
	wantStatus(post("/settings/avatar/delete", nil, false), http.StatusSeeOther, "quitar la foto")
	if len(avatars.live) != 0 {
		t.Errorf("tras quitar la foto quedan %v", avatars.live)
	}
	if strings.Contains(get("/settings/profile", token), "t_avatar_") {
		t.Error("la foto sigue en la página después de quitarla")
	}

	// Nombre de usuario: uno ocupado (sin distinguir mayúsculas) se rechaza; uno libre cambia la URL.
	rec = post("/settings/username", url.Values{"username": {"OCUPADO"}}, true)
	wantStatus(rec, http.StatusUnprocessableEntity, "usar un username ocupado")
	wantIn(rec.Body.String(), "el error del username", "ya está en uso", `value="OCUPADO"`)
	wantStatus(post("/settings/username", url.Values{"username": {"no válido"}}, false), http.StatusUnprocessableEntity, "usar un username inválido")
	rec = post("/settings/username", url.Values{"username": {"Ajustes_Nuevos"}}, false)
	wantStatus(rec, http.StatusSeeOther, "cambiar el username")
	wantIn(get(rec.Header().Get("Location"), token), "la configuración tras cambiar el username",
		"Nombre de usuario cambiado", "/users/Ajustes_Nuevos")
	get("/users/Ajustes_Nuevos", token)
	if rec := do(httptest.NewRequest(http.MethodGet, "/users/ajustes", nil), "", false); rec.Code != http.StatusNotFound {
		t.Errorf("el perfil con el username viejo = %d, quiero 404", rec.Code)
	}

	// Contraseña: la actual tiene que ser correcta; al cambiarla se cierran las otras sesiones.
	rec = post("/settings/password", url.Values{"current_password": {"otra-cosa"},
		"new_password": {"contraseña-nueva"}, "new_password_confirm": {"contraseña-nueva"}}, true)
	wantStatus(rec, http.StatusUnprocessableEntity, "cambiar la contraseña con la actual mal")
	wantIn(rec.Body.String(), "el error de la contraseña", "La contraseña actual no es correcta")
	if strings.Contains(rec.Body.String(), "contraseña-nueva") {
		t.Error("el formulario devuelve la contraseña escrita")
	}
	rec = post("/settings/password", url.Values{"current_password": {password},
		"new_password": {"corta"}, "new_password_confirm": {"otra"}}, false)
	wantStatus(rec, http.StatusUnprocessableEntity, "cambiar la contraseña por una corta")
	wantIn(rec.Body.String(), "los errores de la contraseña nueva", "al menos 8 caracteres", "no coinciden")

	rec = post("/settings/password", url.Values{"current_password": {password},
		"new_password": {"contraseña-nueva"}, "new_password_confirm": {"contraseña-nueva"}}, false)
	wantStatus(rec, http.StatusSeeOther, "cambiar la contraseña")
	wantIn(get(rec.Header().Get("Location"), token), "la configuración tras cambiar la contraseña", "Contraseña cambiada")
	if _, err := authSvc.UserFromSession(ctx, otherToken); !errors.Is(err, auth.ErrNoSession) {
		t.Errorf("la sesión del otro dispositivo sigue abierta (err = %v)", err)
	}
	if _, err := authSvc.Authenticate(ctx, "Ajustes_Nuevos", "contraseña-nueva"); err != nil {
		t.Errorf("no se puede entrar con la contraseña nueva: %v", err)
	}
	if _, err := authSvc.Authenticate(ctx, "Ajustes_Nuevos", password); !errors.Is(err, auth.ErrInvalidCredentials) {
		t.Errorf("la contraseña vieja todavía sirve (err = %v)", err)
	}
}

package server

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/png"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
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

// memCovers es un stories.CoverStore en memoria.
type memCovers struct {
	mu   sync.Mutex
	n    int
	live map[string]bool
}

func (m *memCovers) Upload(_ context.Context, dir string, _ []byte, _, _ int) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.n++
	u := fmt.Sprintf("https://res.cloudinary.com/test/image/upload/%s/%d", dir, m.n)
	m.live[u] = true
	return u, nil
}

func (m *memCovers) Delete(_ context.Context, u string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.live, u)
	return nil
}

// TestCoverFormIntegration envía el formulario de historia como lo haría el navegador
// (multipart, con y sin htmx) a través del router completo: CSRF, sesión y RequireUser.
func TestCoverFormIntegration(t *testing.T) {
	pool := dbtest.New(t)
	ctx := context.Background()
	authSvc := auth.NewService(auth.NewUserRepository(pool), auth.NewSessionRepository(pool), nil)
	covers := &memCovers{live: map[string]bool{}}
	storySvc := stories.NewService(stories.NewStoryRepository(pool), stories.NewChapterRepository(pool),
		stories.NewLanguageRepository(pool), authSvc, covers)
	router := NewRouter(Deps{
		Auth:          authSvc,
		Stories:       storySvc,
		Comments:      comments.NewService(comments.NewRepository(pool), storySvc),
		Library:       library.NewService(library.NewRepository(pool), storySvc, authSvc),
		Follows:       follows.NewService(follows.NewRepository(pool), authSvc),
		Notifications: notifications.NewService(notifications.NewRepository(pool)),
		Moderation:    moderation.NewService(moderation.NewRepository(pool), storySvc, authSvc),
	})
	token, _, err := authSvc.StartSession(ctx, dbtest.CreateUser(t, pool, "portadista"))
	if err != nil {
		t.Fatal(err)
	}

	var img bytes.Buffer
	if err := png.Encode(&img, image.NewRGBA(image.Rect(0, 0, 400, 600))); err != nil {
		t.Fatal(err)
	}
	fields := url.Values{"title": {"Tinta"}, "kind": {"original"}, "language": {"es"},
		"content_rating": {"general"}, "warnings": {"none"}, "status": {"draft"}}

	do := func(method, path string, body io.Reader, contentType string, htmx bool) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, path, body)
		req.AddCookie(&http.Cookie{Name: auth.SessionCookieName, Value: token})
		req.Header.Set("Sec-Fetch-Site", "same-origin")
		if contentType != "" {
			req.Header.Set("Content-Type", contentType)
		}
		if htmx {
			req.Header.Set("HX-Request", "true")
		}
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec
	}
	post := func(path string, vals url.Values, cover []byte, htmx bool) *httptest.ResponseRecorder {
		t.Helper()
		var body bytes.Buffer
		mw := multipart.NewWriter(&body)
		for k, vs := range vals {
			for _, v := range vs {
				_ = mw.WriteField(k, v)
			}
		}
		// Como el navegador: el campo de archivo se envía siempre, vacío si no se eligió nada.
		fw, _ := mw.CreateFormFile("cover", map[bool]string{true: "portada.png", false: ""}[cover != nil])
		_, _ = fw.Write(cover)
		_ = mw.Close()
		return do(http.MethodPost, path, &body, mw.FormDataContentType(), htmx)
	}
	get := func(path string) string {
		t.Helper()
		rec := do(http.MethodGet, path, nil, "", false)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s = %d", path, rec.Code)
		}
		return rec.Body.String()
	}
	wantIn := func(page, what string, wants ...string) {
		t.Helper()
		for _, w := range wants {
			if !strings.Contains(page, w) {
				t.Errorf("%s no contiene %q", what, w)
			}
		}
	}

	form := get("/stories/new")
	wantIn(form, "el formulario nuevo", `enctype="multipart/form-data"`, `type="file"`, `name="cover"`, `hx-preserve`)

	// Crear con portada, sin htmx.
	rec := post("/stories", fields, img.Bytes(), false)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("crear = %d: %s", rec.Code, rec.Body)
	}
	storyURL := rec.Header().Get("Location")
	page := get(storyURL)
	wantIn(page, "la historia", "f_auto/t_cover_sm/covers/1 200w", "f_auto/t_cover_lg/covers/1 600w", "Portada de «Tinta»")
	wantIn(get("/my/stories"), "«Mis historias»", `class="story-card-cover"`, "f_auto/t_cover_sm/covers/1")

	id := strings.Split(storyURL, "/")[2]
	editURL := "/stories/" + id + "/edit"
	wantIn(get(editURL), "el formulario de edición", "Cambiar la imagen", `name="remove_cover"`, "Portada actual")

	// Un error en otro campo: no se sube la imagen y se pide elegirla otra vez.
	bad := url.Values{}
	for k, v := range fields {
		bad[k] = v
	}
	bad.Set("title", "")
	rec = post(editURL, bad, img.Bytes(), false)
	if rec.Code != http.StatusUnprocessableEntity || covers.n != 1 {
		t.Fatalf("editar con error = %d, %d subidas", rec.Code, covers.n)
	}
	wantIn(rec.Body.String(), "el formulario con errores", "Vuelve a elegirla", "Escribe un título.")

	// Una imagen que no es imagen: error en su campo, con htmx (fragmento).
	rec = post(editURL, fields, []byte("no soy un png"), true)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("editar con imagen inválida = %d", rec.Code)
	}
	wantIn(rec.Body.String(), "el fragmento", `id="cover-error"`, "JPG, PNG o WebP")
	if strings.Contains(rec.Body.String(), "<html") {
		t.Error("con htmx se devolvió la página entera")
	}

	// Quitar la portada con htmx.
	remove := url.Values{"remove_cover": {"1"}}
	for k, v := range fields {
		remove[k] = v
	}
	rec = post(editURL, remove, nil, true)
	if rec.Code != http.StatusOK || rec.Header().Get("HX-Redirect") == "" {
		t.Fatalf("quitar portada = %d, HX-Redirect %q", rec.Code, rec.Header().Get("HX-Redirect"))
	}
	wantIn(get(storyURL), "la historia sin portada", "cover-generated")
	if len(covers.live) != 0 {
		t.Errorf("la portada quitada sigue subida: %v", covers.live)
	}

	// Un cuerpo enorme se corta sin leerlo entero.
	huge := make([]byte, 13<<20)
	if rec := post(editURL, fields, huge, false); rec.Code != http.StatusRequestEntityTooLarge {
		t.Errorf("cuerpo de 13 MB = %d, quiero 413", rec.Code)
	}
}

package stories

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/diegovhdev/yortale/internal/auth"
	"github.com/diegovhdev/yortale/internal/platform/dbtest"
)

// TestCoversIntegration recorre la vida de una portada: subirla al crear, no subir nada si el
// formulario tiene errores, cambiarla, quitarla y borrar la historia. En cada paso, la imagen
// que deja de usarse se borra del servicio de imágenes y no queda ninguna huérfana.
func TestCoversIntegration(t *testing.T) {
	pool := dbtest.New(t)
	ctx := context.Background()
	users := auth.NewService(auth.NewUserRepository(pool), auth.NewSessionRepository(pool), nil)
	covers := newFakeCovers()
	svc := NewService(NewStoryRepository(pool), NewChapterRepository(pool), NewLanguageRepository(pool), users, covers)
	author := createUser(t, pool, "ilustradora")
	other := createUser(t, pool, "otra")
	img := pngBytes(t, 400, 600)

	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	coverErr := func(err error) string {
		t.Helper()
		var verrs auth.ValidationErrors
		if !errors.As(err, &verrs) {
			t.Fatalf("se esperaban errores de validación, llegó %v", err)
		}
		return verrs[coverField]
	}
	in := StoryInput{Title: "Tinta", Kind: KindOriginal, Language: "es", ContentRating: "general", Warnings: []string{WarningNone}, Status: StatusDraft}

	// Crear con portada.
	withCover := in
	withCover.Cover = upload(img)
	story, err := svc.Create(ctx, author.ID, withCover)
	must(err)
	if !story.HasCover() || !slices.Equal(covers.live(), []string{story.CoverURL}) {
		t.Fatalf("portada al crear = %q, subidas vivas %v", story.CoverURL, covers.live())
	}
	first := story.CoverURL

	// Un error en otro campo: no se sube nada.
	bad := withCover
	bad.Title = ""
	bad.Cover = upload(img)
	if _, err := svc.Create(ctx, author.ID, bad); coverErr(err) != "" {
		t.Fatalf("error inesperado en la portada: %v", err)
	}
	if covers.n != 1 {
		t.Fatalf("se subió una portada con el formulario inválido (%d subidas)", covers.n)
	}

	// Una imagen inválida es un error de su campo.
	invalid := in
	invalid.Cover = upload([]byte("no es una imagen"))
	if coverErr(func() error { _, err := svc.Create(ctx, author.ID, invalid); return err }()) == "" {
		t.Fatal("se aceptó una portada que no es una imagen")
	}

	// Si Cloudinary falla, el error va a la portada y la historia no se guarda a medias.
	covers.failNext = true
	failed := withCover
	failed.Cover = upload(img)
	if coverErr(func() error { _, err := svc.Update(ctx, author.ID, story.ID, failed); return err }()) == "" {
		t.Fatal("un fallo al subir no llegó al campo de la portada")
	}
	must(func() error { story, err = svc.ForAuthor(ctx, author.ID, story.ID); return err }())
	if story.CoverURL != first {
		t.Fatalf("la portada cambió tras un fallo al subir: %q", story.CoverURL)
	}

	// Editar sin elegir imagen conserva la portada.
	story, err = svc.Update(ctx, author.ID, story.ID, in)
	must(err)
	if story.CoverURL != first {
		t.Fatalf("editar sin imagen cambió la portada a %q", story.CoverURL)
	}

	// Cambiarla borra la anterior.
	change := in
	change.Cover = upload(img)
	story, err = svc.Update(ctx, author.ID, story.ID, change)
	must(err)
	if story.CoverURL == first || !slices.Contains(covers.deleted, first) || !slices.Equal(covers.live(), []string{story.CoverURL}) {
		t.Fatalf("al cambiar: portada %q, borradas %v, vivas %v", story.CoverURL, covers.deleted, covers.live())
	}

	// Otro usuario no puede tocarla, y su intento no sube nada.
	uploads := covers.n
	if _, err := svc.Update(ctx, other.ID, story.ID, change); !errors.Is(err, ErrNotFound) {
		t.Fatalf("otro usuario editó la historia: %v", err)
	}
	if covers.n != uploads {
		t.Fatal("se subió una portada para una historia ajena")
	}

	// Quitarla.
	remove := in
	remove.RemoveCover = true
	second := story.CoverURL
	story, err = svc.Update(ctx, author.ID, story.ID, remove)
	must(err)
	if story.HasCover() || !slices.Contains(covers.deleted, second) || len(covers.live()) != 0 {
		t.Fatalf("al quitar: portada %q, vivas %v", story.CoverURL, covers.live())
	}

	// Borrar la historia borra su portada.
	change.Cover = upload(img) // el lector anterior ya se consumió
	story, err = svc.Update(ctx, author.ID, story.ID, change)
	must(err)
	must(svc.Delete(ctx, author.ID, story.ID))
	if len(covers.live()) != 0 {
		t.Fatalf("quedaron portadas huérfanas: %v", covers.live())
	}

	// Sin servicio de imágenes, elegir una portada es un error claro, no un 500.
	noCovers := NewService(NewStoryRepository(pool), NewChapterRepository(pool), NewLanguageRepository(pool), users, nil)
	if coverErr(func() error { _, err := noCovers.Create(ctx, author.ID, withCover); return err }()) == "" {
		t.Fatal("sin servicio de imágenes se aceptó la portada")
	}
}

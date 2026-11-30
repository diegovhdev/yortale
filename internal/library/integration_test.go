package library

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/diegovhdev/yortale/internal/auth"
	"github.com/diegovhdev/yortale/internal/platform/dbtest"
	"github.com/diegovhdev/yortale/internal/stories"
)

func TestLibraryIntegration(t *testing.T) {
	pool := dbtest.New(t)
	ctx := context.Background()
	users := auth.NewService(auth.NewUserRepository(pool), auth.NewSessionRepository(pool), nil)
	storySvc := stories.NewService(stories.NewStoryRepository(pool), stories.NewChapterRepository(pool), stories.NewLanguageRepository(pool), users, nil)
	svc := NewService(NewRepository(pool), storySvc)

	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	user := func(name string) *auth.User {
		t.Helper()
		u, err := users.UserByUsername(ctx, name)
		must(err)
		return &u
	}
	dbtest.CreateUser(t, pool, "autora")
	dbtest.CreateUser(t, pool, "lector")
	author, reader := user("autora"), user("lector")

	newStory := func(title string) stories.Story {
		t.Helper()
		s, err := storySvc.Create(ctx, author.ID, stories.StoryInput{Title: title, Kind: stories.KindOriginal,
			Synopsis: strings.Repeat("Una historia de prueba. ", 5),
			Language: "es", ContentRating: "general", Warnings: []string{stories.WarningNone}})
		must(err)
		return s
	}
	publish := func(s stories.Story, title string) stories.Chapter {
		t.Helper()
		_, c, err := storySvc.CreateChapter(ctx, author.ID, s.ID,
			stories.ChapterInput{Title: title, Content: strings.Repeat("Había una vez. ", 40), Publish: true})
		must(err)
		return c
	}
	read := func(s stories.Story, c stories.Chapter) {
		t.Helper()
		_, err := storySvc.ReadChapter(ctx, reader, s.ID, c.ID)
		must(err)
	}
	entry := func(storyID int64) Entry {
		t.Helper()
		v, err := svc.Page(ctx, reader, 1)
		must(err)
		for _, e := range v.Entries {
			if e.Story.ID == storyID {
				return e
			}
		}
		t.Fatalf("la historia %d no está en la biblioteca", storyID)
		return Entry{}
	}

	story := newStory("Para seguir")
	draft := newStory("Sin publicar")
	ch1 := publish(story, "Uno")
	ch2 := publish(story, "Dos")

	// Quién puede guardar qué.
	if err := svc.Add(ctx, author, story.ID); !errors.Is(err, ErrCannotAdd) {
		t.Fatalf("el autor guarda su propia historia: err = %v, se esperaba ErrCannotAdd", err)
	}
	if err := svc.Add(ctx, reader, draft.ID); !errors.Is(err, stories.ErrNotFound) {
		t.Fatalf("guardar un borrador ajeno: err = %v, se esperaba ErrNotFound", err)
	}

	// Guardar dos veces no es un error ni la duplica; la lista se crea una sola vez.
	must(svc.Add(ctx, reader, story.ID))
	must(svc.Add(ctx, reader, story.ID))
	var lists, items int
	must(pool.QueryRow(ctx, `SELECT count(*) FROM reading_lists WHERE user_id = $1 AND kind = 'library'`, reader.ID).Scan(&lists))
	must(pool.QueryRow(ctx, `SELECT count(*) FROM reading_list_items`).Scan(&items))
	if lists != 1 || items != 1 {
		t.Fatalf("listas = %d, entradas = %d; se esperaba 1 y 1", lists, items)
	}
	if in, err := svc.Contains(ctx, reader, story.ID); err != nil || !in {
		t.Fatalf("Contains = %v, %v; se esperaba true", in, err)
	}

	// Sin empezar: todos los capítulos sin leer y el siguiente es el primero.
	e := entry(story.ID)
	if e.Started || e.Unread != 2 || e.New != 0 || e.Next == nil || e.Next.ID != ch1.ID {
		t.Fatalf("sin empezar: %+v", e.Progress)
	}
	// Sin empezar ninguna, la última historia es la última guardada, y no hay otras pendientes.
	if got, others, err := svc.Latest(ctx, reader); err != nil || got == nil || got.Story.ID != story.ID || got.Started || others != 0 {
		t.Fatalf("Latest sin empezar = %+v, %d, %v", got, others, err)
	}

	// Leído el primero: queda uno sin leer (que no es nuevo: ya existía).
	read(story, ch1)
	e = entry(story.ID)
	if !e.Started || e.Unread != 1 || e.New != 0 || e.LastRead == nil || e.LastRead.ID != ch1.ID || e.Next == nil || e.Next.ID != ch2.ID {
		t.Fatalf("tras leer el primero: %+v", e.Progress)
	}
	if got, others, err := svc.Latest(ctx, reader); err != nil || got == nil || !got.Started || got.Unread != 1 || others != 0 {
		t.Fatalf("Latest tras leer el primero = %+v, %d, %v", got, others, err)
	}

	// Al día, hasta que se publica un capítulo nuevo.
	read(story, ch2)
	if e = entry(story.ID); !e.UpToDate() || e.Next != nil || e.NextURL() != chapterURL(e.Story, ch2.ID) {
		t.Fatalf("al día: %+v", e.Progress)
	}
	ch3 := publish(story, "Tres")
	if e = entry(story.ID); e.Unread != 1 || e.New != 1 || e.Next == nil || e.Next.ID != ch3.ID {
		t.Fatalf("con un capítulo nuevo: %+v", e.Progress)
	}

	// Si se borra el último leído, cuenta lo publicado después de la última lectura.
	_, err := storySvc.DeleteChapter(ctx, author.ID, ch2.ID)
	must(err)
	if e = entry(story.ID); e.LastRead != nil || e.Unread != 1 || e.Next == nil || e.Next.ID != ch3.ID {
		t.Fatalf("tras borrar el último leído: %+v", e.Progress)
	}

	// Oculta por moderación: deja de salir, pero sigue guardada.
	_, err = pool.Exec(ctx, `UPDATE stories SET hidden_at = now() WHERE id = $1`, story.ID)
	must(err)
	if v, err := svc.Page(ctx, reader, 1); err != nil || len(v.Entries) != 0 {
		t.Fatalf("con la historia oculta: %d entradas, %v; se esperaba ninguna", len(v.Entries), err)
	}
	_, err = pool.Exec(ctx, `UPDATE stories SET hidden_at = NULL WHERE id = $1`, story.ID)
	must(err)
	entry(story.ID)

	// Un borrador que ya existía cuenta como nuevo al publicarse, y también al volver a
	// publicarse después de despublicarlo, aunque ya se hubiera publicado antes de la lectura.
	other := newStory("Con borradores")
	first := publish(other, "Primero")
	draftContent := strings.Repeat("Un borrador antiguo. ", 40)
	_, old, err := storySvc.CreateChapter(ctx, author.ID, other.ID, stories.ChapterInput{Title: "Antiguo", Content: draftContent})
	must(err)
	must(svc.Add(ctx, reader, other.ID))
	read(other, first)
	if e = entry(other.ID); !e.UpToDate() {
		t.Fatalf("con un borrador sin publicar: %+v", e.Progress)
	}
	_, _, err = storySvc.PublishChapter(ctx, author.ID, old.ID)
	must(err)
	if e = entry(other.ID); e.Unread != 1 || e.New != 1 {
		t.Fatalf("tras publicar el borrador: %+v", e.Progress)
	}
	_, _, err = storySvc.UpdateChapter(ctx, author.ID, old.ID, stories.ChapterInput{Title: "Antiguo", Content: draftContent})
	must(err)
	read(other, first) // la lectura queda después de la primera publicación
	if e = entry(other.ID); !e.UpToDate() {
		t.Fatalf("tras despublicarlo: %+v", e.Progress)
	}
	_, _, err = storySvc.PublishChapter(ctx, author.ID, old.ID)
	must(err)
	if e = entry(other.ID); e.Unread != 1 || e.New != 1 {
		t.Fatalf("tras volver a publicarlo: %+v", e.Progress)
	}
	must(svc.Remove(ctx, reader, other.ID))

	// Quitarla.
	must(svc.Remove(ctx, reader, story.ID))
	if in, err := svc.Contains(ctx, reader, story.ID); err != nil || in {
		t.Fatalf("Contains tras quitarla = %v, %v; se esperaba false", in, err)
	}
	if v, err := svc.Page(ctx, reader, 1); err != nil || len(v.Entries) != 0 {
		t.Fatalf("tras quitarla: %d entradas, %v", len(v.Entries), err)
	}
}

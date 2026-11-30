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
	svc := NewService(NewRepository(pool), storySvc, users)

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
	if m, err := svc.Membership(ctx, reader, story.ID); err != nil || !m.InLibrary || m.Favorite {
		t.Fatalf("Membership = %+v, %v; se esperaba solo en la biblioteca", m, err)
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
	if m, err := svc.Membership(ctx, reader, story.ID); err != nil || m.InLibrary {
		t.Fatalf("Membership tras quitarla = %+v, %v; se esperaba fuera de la biblioteca", m, err)
	}
	if v, err := svc.Page(ctx, reader, 1); err != nil || len(v.Entries) != 0 {
		t.Fatalf("tras quitarla: %d entradas, %v", len(v.Entries), err)
	}
}

// TestFavoritesIntegration comprueba las favoritas, los contadores de stories y las leídas
// recientemente.
func TestFavoritesIntegration(t *testing.T) {
	pool := dbtest.New(t)
	ctx := context.Background()
	users := auth.NewService(auth.NewUserRepository(pool), auth.NewSessionRepository(pool), nil)
	storySvc := stories.NewService(stories.NewStoryRepository(pool), stories.NewChapterRepository(pool), stories.NewLanguageRepository(pool), users, nil)
	svc := NewService(NewRepository(pool), storySvc, users)

	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	user := func(name string) *auth.User {
		t.Helper()
		dbtest.CreateUser(t, pool, name)
		u, err := users.UserByUsername(ctx, name)
		must(err)
		return &u
	}
	author, ana, beto := user("autora"), user("ana"), user("beto")

	newStory := func(title string) (stories.Story, stories.Chapter) {
		t.Helper()
		s, err := storySvc.Create(ctx, author.ID, stories.StoryInput{Title: title, Kind: stories.KindOriginal,
			Synopsis: strings.Repeat("Una historia de prueba. ", 5),
			Language: "es", ContentRating: "general", Warnings: []string{stories.WarningNone}})
		must(err)
		_, c, err := storySvc.CreateChapter(ctx, author.ID, s.ID,
			stories.ChapterInput{Title: "Uno", Content: strings.Repeat("Había una vez. ", 40), Publish: true})
		must(err)
		return s, c
	}
	counts := func(id int64) (library, favorites int64) {
		t.Helper()
		s, err := storySvc.Story(ctx, id)
		must(err)
		return s.LibraryCount, s.FavoritesCount
	}
	story, chapter := newStory("Para favoritas")
	other, otherChapter := newStory("Otra")

	// El autor no puede marcar la suya.
	if _, err := svc.SetFavorite(ctx, author, story.ID, true); !errors.Is(err, ErrCannotAdd) {
		t.Fatalf("favorita propia: err = %v, se esperaba ErrCannotAdd", err)
	}

	// Marcarla dos veces cuenta una; cada lector suma uno, y quitarla resta.
	for _, u := range []*auth.User{ana, ana, beto} {
		_, err := svc.SetFavorite(ctx, u, story.ID, true)
		must(err)
	}
	must(svc.Add(ctx, ana, story.ID))
	if lib, fav := counts(story.ID); lib != 1 || fav != 2 {
		t.Fatalf("contadores = %d siguiendo, %d favoritas; se esperaba 1 y 2", lib, fav)
	}
	if n, err := svc.SetFavorite(ctx, beto, story.ID, false); err != nil || n != 1 {
		t.Fatalf("quitar la favorita = %d, %v; se esperaba 1", n, err)
	}
	if n, err := svc.SetFavorite(ctx, beto, story.ID, false); err != nil || n != 1 {
		t.Fatalf("quitarla otra vez = %d, %v; se esperaba 1 (sin restar de más)", n, err)
	}
	if m, err := svc.Membership(ctx, ana, story.ID); err != nil || !m.InLibrary || !m.Favorite {
		t.Fatalf("Membership = %+v, %v; se esperaba en las dos listas", m, err)
	}

	// «Más favoritas» la pone delante.
	list, _, err := storySvc.Explore(ctx, stories.ExploreFilter{Sort: stories.SortFavorites})
	must(err)
	if len(list) != 2 || list[0].ID != story.ID {
		t.Fatalf("orden por favoritas: %v", list)
	}

	// Las favoritas son públicas por defecto: beto ve las de ana en su perfil.
	v, err := svc.ProfileFavorites(ctx, beto, *ana)
	must(err)
	if v.Private || len(v.Stories) != 1 || v.Stories[0].ID != story.ID {
		t.Fatalf("perfil de ana visto por beto: %+v", v)
	}
	// Privadas: beto no las ve (ni en su página), ana sí.
	must(svc.SetFavoritesPublic(ctx, ana, false))
	if v, err = svc.ProfileFavorites(ctx, beto, *ana); err != nil || !v.Private || len(v.Stories) != 0 {
		t.Fatalf("favoritas privadas vistas por beto: %+v, %v", v, err)
	}
	if _, err = svc.PublicFavorites(ctx, beto, "ana", 1); !errors.Is(err, stories.ErrNotFound) {
		t.Fatalf("página de favoritas privadas: err = %v, se esperaba ErrNotFound", err)
	}
	if v, err = svc.PublicFavorites(ctx, ana, "ana", 1); err != nil || len(v.Stories) != 1 {
		t.Fatalf("ana ve sus favoritas privadas: %+v, %v", v, err)
	}

	// Leídas recientemente: las abiertas que no están en la biblioteca.
	_, err = storySvc.ReadChapter(ctx, ana, story.ID, chapter.ID)
	must(err)
	_, err = storySvc.ReadChapter(ctx, ana, other.ID, otherChapter.ID)
	must(err)
	h, err := svc.History(ctx, ana, 1)
	must(err)
	if len(h.Entries) != 1 || h.Entries[0].Story.ID != other.ID || h.Entries[0].LastRead == nil {
		t.Fatalf("leídas recientemente: %+v", h.Entries)
	}
	must(svc.Add(ctx, ana, other.ID))
	if h, err = svc.History(ctx, ana, 1); err != nil || len(h.Entries) != 0 {
		t.Fatalf("leídas recientemente tras seguirla: %d, %v", len(h.Entries), err)
	}
	if lib, _ := counts(other.ID); lib != 1 {
		t.Fatalf("siguiendo = %d; se esperaba 1", lib)
	}
	must(svc.Remove(ctx, ana, other.ID))
	if lib, _ := counts(other.ID); lib != 0 {
		t.Fatalf("siguiendo tras quitarla = %d; se esperaba 0", lib)
	}
}

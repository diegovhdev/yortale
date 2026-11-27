package stories

import (
	"context"
	"slices"
	"testing"

	"github.com/diegovhdev/yortale/internal/auth"
	"github.com/diegovhdev/yortale/internal/platform/dbtest"
)

// TestSearchIntegration comprueba la sintaxis del buscador contra PostgreSQL: todas las palabras
// en cualquier orden con la frase exacta primero, la coma, las comillas, «o», el guion y los tags.
func TestSearchIntegration(t *testing.T) {
	pool := dbtest.New(t)
	ctx := context.Background()
	users := auth.NewService(auth.NewUserRepository(pool), auth.NewSessionRepository(pool), nil)
	svc := NewService(NewStoryRepository(pool), NewChapterRepository(pool), NewLanguageRepository(pool), users, nil)
	author := createUser(t, pool, "buscadora")

	// La sinopsis llega al mínimo de palabras sin usar ninguna de las que se buscan.
	const filler = "Una historia sencilla sobre personas que viven en un pueblo pequeño junto al río y aprenden a convivir cada día"
	publish := func(title, synopsis string, tags ...string) Story {
		t.Helper()
		story, err := svc.Create(ctx, author.ID, StoryInput{Title: title, Synopsis: filler + " " + synopsis,
			Kind: KindOriginal, Language: "es", ContentRating: "general", Warnings: []string{WarningNone}, Tags: tags})
		if err != nil {
			t.Fatal(err)
		}
		if _, _, err := svc.CreateChapter(ctx, author.ID, story.ID, ChapterInput{Title: "Uno", Content: longText, Publish: true}); err != nil {
			t.Fatal(err)
		}
		return story
	}
	together := publish("Un perro grande", "")
	apart := publish("Grande es el mundo", "Con un perro.")
	tagged := publish("El gato negro", "", "Perro guardián")
	english := publish("Now or Never", "")
	romance := publish("Dragón de fuego", "", "Romance")
	dragon := publish("Dragón de hielo", "")

	search := func(query string) []string {
		t.Helper()
		found, _, err := svc.Explore(ctx, ExploreFilter{Query: query, Sort: SortRelevance})
		if err != nil {
			t.Fatalf("buscar %q: %v", query, err)
		}
		titles := make([]string, len(found))
		for i, s := range found {
			titles[i] = s.Title
		}
		return titles
	}
	want := func(query string, titles ...string) {
		t.Helper()
		got := search(query)
		if !slices.Equal(got, titles) {
			t.Errorf("buscar %q = %q, quiero %q", query, got, titles)
		}
	}
	wantSet := func(query string, titles ...string) {
		t.Helper()
		got := search(query)
		slices.Sort(got)
		slices.Sort(titles)
		if !slices.Equal(got, titles) {
			t.Errorf("buscar %q = %q, quiero %q (en cualquier orden)", query, got, titles)
		}
	}

	// Las dos palabras en cualquier sitio; con ellas juntas, primero. La coma no cambia nada.
	want("perro grande", together.Title, apart.Title)
	want("perro, grande", together.Title, apart.Title)
	want("perros grandes", together.Title, apart.Title) // la raíz en español
	want(`"perro grande"`, together.Title)
	// Los tags cuentan, combinados con el título.
	want("guardián", tagged.Title)
	want("gato, guardián", tagged.Title)
	wantSet("perro OR gato", together.Title, apart.Title, tagged.Title)
	// «o» es una palabra (vacía en español), no una alternativa: hacen falta las dos. La historia
	// que solo tiene «perro» no sale (el parecido del título puede traer otras, como siempre).
	if got := search("perro o gato"); !slices.Contains(got, tagged.Title) || slices.Contains(got, apart.Title) {
		t.Errorf("buscar %q = %q: «o» no debe funcionar como OR", "perro o gato", got)
	}
	wantSet("dragón", romance.Title, dragon.Title)
	want("dragón -romance", dragon.Title)
	want("now or never", english.Title)
	want("now OR never", english.Title)

	// Al cambiar los tags, la búsqueda los sigue.
	edit := StoryInput{Title: tagged.Title, Synopsis: filler, Kind: KindOriginal, Language: "es",
		ContentRating: "general", Warnings: []string{WarningNone}, Status: "ongoing", Tags: []string{"Felino"}}
	if _, err := svc.Update(ctx, author.ID, tagged.ID, edit); err != nil {
		t.Fatal(err)
	}
	want("guardián")
	want("felino", tagged.Title)
}

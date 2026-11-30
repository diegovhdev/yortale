package home

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/diegovhdev/yortale/internal/auth"
	"github.com/diegovhdev/yortale/internal/library"
	"github.com/diegovhdev/yortale/internal/stories"
	"github.com/diegovhdev/yortale/web/components"
)

// newestCount es cuántas novedades salen en la ventana «Explorar» de la columna lateral.
const newestCount = 3

// Sidebar es el middleware que prepara la columna lateral del Layout (components.Sidebar).
// Va dentro de auth.LoadUser. No consulta nada por sí mismo: guarda en el contexto la función
// que la carga, y Layout la llama solo si la página la muestra.
//
// En la biblioteca (/library y sus pestañas) no sale la ventana «Biblioteca», que repetiría la
// página; en /stories la ventana «Explorar» se marca como la página actual.
func (h *Handler) Sidebar(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := r.URL.Path
		load := func(ctx context.Context) *components.Sidebar {
			return h.sidebar(ctx, auth.CurrentUser(ctx), path)
		}
		next.ServeHTTP(w, r.WithContext(components.WithSidebar(r.Context(), load)))
	})
}

// sidebar carga las dos ventanas a la vez. Si falla una, se registra el error y sale la
// columna sin ella (o sin novedades): la página no debe dar error por la columna.
func (h *Handler) sidebar(ctx context.Context, user *auth.User, path string) *components.Sidebar {
	sb := &components.Sidebar{ExploreCurrent: path == "/stories"}
	var wg sync.WaitGroup
	if path != "/library" && !strings.HasPrefix(path, "/library/") {
		wg.Go(func() { sb.Library = h.libraryWindow(ctx, user) })
	}
	wg.Go(func() {
		newest, err := h.stories.Newest(ctx, newestCount)
		if err != nil {
			slog.Error("cargar las novedades de la columna lateral", "err", err)
			return
		}
		now := time.Now()
		for _, s := range newest {
			sb.New = append(sb.New, newStory(s, now))
		}
	})
	wg.Wait()
	return sb
}

// libraryWindow es la ventana «Biblioteca»: la historia en curso, o nil si falla al cargarse.
func (h *Handler) libraryWindow(ctx context.Context, user *auth.User) *components.SidebarLibrary {
	if user == nil {
		return &components.SidebarLibrary{Guest: true}
	}
	e, others, err := h.library.Latest(ctx, user)
	if err != nil {
		slog.Error("cargar la biblioteca de la columna lateral", "err", err)
		return nil
	}
	if e == nil {
		return &components.SidebarLibrary{}
	}
	return readingWindow(*e, others)
}

// readingWindow describe la historia en curso: a dónde lleva su enlace y cómo va el lector.
func readingWindow(e library.Entry, others int) *components.SidebarLibrary {
	story := thumbStory(e.Story)
	story.URL = e.NextURL()
	if story.URL == "" { // sin capítulos publicados
		story.URL = e.Story.URL()
	}
	story.Cover = stories.StoryCover(e.Story, "4.25rem")

	l := &components.SidebarLibrary{Story: &story}
	if e.LastRead != nil {
		l.Chapter = e.LastRead.Title
	}
	switch {
	case !e.Started:
		l.Status = "Sin empezar"
		if e.Next != nil {
			l.Action = "Empezar →"
		}
	case e.New > 0:
		l.Status, l.StatusKind, l.Action = e.NewLabel(), components.StatusNew, "Seguir →"
	case e.Unread > 0:
		l.Status, l.StatusKind, l.Action = strconv.Itoa(e.Unread)+" sin leer", components.StatusUnread, "Seguir →"
	default:
		l.Status, l.StatusKind = "Al día", components.StatusDone
	}
	switch {
	case others == 1:
		l.Others = "Y 1 historia más con capítulos sin leer"
	case others > 1:
		l.Others = fmt.Sprintf("Y %d historias más con capítulos sin leer", others)
	}
	return l
}

// newStory es una novedad: enlaza a la historia y dice de quién es, su género y cuándo se publicó.
func newStory(s stories.Story, now time.Time) components.SidebarStory {
	story := thumbStory(s)
	story.URL = s.URL()
	story.Meta = "por " + s.AuthorName
	if len(s.Genres) > 0 {
		story.Meta += " · " + s.Genres[0].Name
	}
	if s.PublishedAt != nil {
		story.Meta += " · " + ago(*s.PublishedAt, now)
	}
	return story
}

func thumbStory(s stories.Story) components.SidebarStory {
	story := components.SidebarStory{Title: s.Title, ThumbTone: s.CoverTone()}
	if s.HasCover() {
		story.ThumbSrc = s.CoverSrc()
	}
	return story
}

// ago dice cuánto hace de t, en corto: «hace 5 min», «hace 3 h», «hace 2 días»…
func ago(t, now time.Time) string {
	d := now.Sub(t)
	const day = 24 * time.Hour
	switch {
	case d < time.Minute:
		return "ahora"
	case d < time.Hour:
		return fmt.Sprintf("hace %d min", int(d.Minutes()))
	case d < day:
		return fmt.Sprintf("hace %d h", int(d.Hours()))
	case d < 2*day:
		return "hace 1 día"
	case d < 30*day:
		return fmt.Sprintf("hace %d días", int(d/day))
	case d < 60*day:
		return "hace 1 mes"
	case d < 365*day:
		return fmt.Sprintf("hace %d meses", int(d/(30*day)))
	}
	return "hace más de un año"
}

package library

import (
	"errors"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/a-h/templ"
	"github.com/diegovhdev/yortale/internal/auth"
	"github.com/diegovhdev/yortale/internal/platform/httpx"
	"github.com/diegovhdev/yortale/internal/stories"
)

type Handler struct {
	library *Service
}

func NewHandler(library *Service) *Handler {
	return &Handler{library: library}
}

const genericError = "No se pudo guardar el cambio. Inténtalo de nuevo en un momento."

// fromLibrary es el valor del campo view cuando se quita una historia desde la propia
// biblioteca: con htmx se sustituye la tarjeta entera, no solo el botón.
const fromLibrary = "library"

func pathID(r *http.Request, name string) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue(name), 10, 64)
	return id, err == nil && id > 0
}

// StoryButton cumple stories.LibraryButton: el botón para guardar o quitar s de la biblioteca.
// A los visitantes les ofrece iniciar sesión; al autor, o si la historia no se puede guardar,
// no se le muestra nada.
func (h *Handler) StoryButton(r *http.Request, s stories.Story) templ.Component {
	user := auth.CurrentUser(r.Context())
	if user == nil {
		if s.IsDraft() || s.IsHidden() {
			return templ.NopComponent
		}
		return LoginPrompt(r.URL.RequestURI())
	}
	if !CanAdd(user, s) {
		return templ.NopComponent
	}
	in, err := h.library.Contains(r.Context(), user, s.ID)
	if err != nil {
		slog.Error("buscar en la biblioteca", "err", err, "story_id", s.ID)
		return templ.NopComponent
	}
	return Button(ButtonState{StoryID: s.ID, InLibrary: in, Next: r.URL.RequestURI()})
}

// GET /library
func (h *Handler) Show(w http.ResponseWriter, r *http.Request) {
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	v, err := h.library.Page(r.Context(), auth.CurrentUser(r.Context()), page)
	if err != nil {
		slog.Error("mostrar la biblioteca", "err", err)
		http.Error(w, "Error interno", http.StatusInternalServerError)
		return
	}
	httpx.Render(w, r, http.StatusOK, LibraryPage(v))
}

// POST /stories/{id}/library
func (h *Handler) Add(w http.ResponseWriter, r *http.Request) {
	h.change(w, r, true)
}

// POST /stories/{id}/library/remove
func (h *Handler) Remove(w http.ResponseWriter, r *http.Request) {
	h.change(w, r, false)
}

// change añade o quita la historia. Con htmx responde el botón en su nuevo estado (o, desde la
// biblioteca, el aviso que sustituye a la tarjeta); sin JS vuelve a la página de origen.
func (h *Handler) change(w http.ResponseWriter, r *http.Request, add bool) {
	storyID, ok := pathID(r, "id")
	if !ok {
		http.NotFound(w, r)
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Formulario inválido", http.StatusBadRequest)
		return
	}
	next := "/library"
	if n := r.PostFormValue("next"); n != "" {
		next = auth.SafeNext(n)
	}
	user := auth.CurrentUser(r.Context())

	var err error
	if add {
		err = h.library.Add(r.Context(), user, storyID)
	} else {
		err = h.library.Remove(r.Context(), user, storyID)
	}
	state := ButtonState{StoryID: storyID, InLibrary: add, Next: next}
	status := http.StatusOK
	switch {
	case errors.Is(err, stories.ErrNotFound):
		http.Error(w, "Historia no encontrada", http.StatusNotFound)
		return
	case errors.Is(err, ErrCannotAdd):
		state.InLibrary = false
		state.Error = "Esta historia no se puede añadir a tu biblioteca."
		status = http.StatusForbidden
	case err != nil:
		slog.Error("cambiar la biblioteca", "err", err, "story_id", storyID, "add", add)
		state.InLibrary = !add
		state.Error = genericError
		status = http.StatusInternalServerError
	}

	if !httpx.IsHTMX(r) {
		if err != nil {
			http.Error(w, state.Error, status)
			return
		}
		httpx.Redirect(w, r, next)
		return
	}
	if !add && r.PostFormValue("view") == fromLibrary {
		if err != nil {
			// La tarjeta dirige los 5xx a su párrafo de error (hx-status:5xx en entryCard).
			httpx.Render(w, r, status, templ.Raw(templ.EscapeString(state.Error)))
			return
		}
		httpx.Render(w, r, http.StatusOK, RemovedEntry(state))
		return
	}
	httpx.Render(w, r, status, Button(state))
}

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

// StoryButton cumple stories.LibraryHooks: los botones para seguir s (guardarla en la
// biblioteca) y marcarla como favorita. A los visitantes les ofrece iniciar sesión; al autor, o
// si la historia no se puede guardar, no se le muestra nada.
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
	m, err := h.library.Membership(r.Context(), user, s.ID)
	if err != nil {
		slog.Error("buscar en las listas del lector", "err", err, "story_id", s.ID)
		return templ.NopComponent
	}
	next := r.URL.RequestURI()
	return ReaderButtons(
		ButtonState{StoryID: s.ID, InLibrary: m.InLibrary, Next: next},
		FavoriteState{StoryID: s.ID, Favorite: m.Favorite, Count: s.FavoritesCount, Next: next},
	)
}

// ProfileFavorites cumple stories.LibraryHooks: la pestaña «Favoritas» del perfil público de
// user. Devuelve nil (el perfil queda sin esa pestaña) si son privadas y quien mira no es su
// dueño, o si no se pudieron cargar.
func (h *Handler) ProfileFavorites(r *http.Request, user auth.User) templ.Component {
	v, err := h.library.ProfileFavorites(r.Context(), auth.CurrentUser(r.Context()), user)
	if err != nil {
		slog.Error("cargar las favoritas del perfil", "err", err, "user_id", user.ID)
		return nil
	}
	if v.Private && !v.IsOwner {
		return nil
	}
	return ProfileFavorites(v)
}

func pageParam(r *http.Request) int {
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	return page
}

// GET /library
func (h *Handler) Show(w http.ResponseWriter, r *http.Request) {
	v, err := h.library.Page(r.Context(), auth.CurrentUser(r.Context()), pageParam(r))
	if err != nil {
		slog.Error("mostrar la biblioteca", "err", err)
		http.Error(w, "Error interno", http.StatusInternalServerError)
		return
	}
	h.renderTab(w, r, "Mi biblioteca", tabFollowing, followingTab(v))
}

// GET /library/history
func (h *Handler) ShowHistory(w http.ResponseWriter, r *http.Request) {
	v, err := h.library.History(r.Context(), auth.CurrentUser(r.Context()), pageParam(r))
	if err != nil {
		slog.Error("mostrar las leídas recientemente", "err", err)
		http.Error(w, "Error interno", http.StatusInternalServerError)
		return
	}
	h.renderTab(w, r, "Leídas recientemente", tabHistory, historyTab(v))
}

// GET /library/favorites
func (h *Handler) ShowFavorites(w http.ResponseWriter, r *http.Request) {
	v, err := h.library.Favorites(r.Context(), auth.CurrentUser(r.Context()), pageParam(r))
	if err != nil {
		slog.Error("mostrar las favoritas", "err", err)
		http.Error(w, "Error interno", http.StatusInternalServerError)
		return
	}
	v.Saved = r.URL.Query().Get("saved") == "visibility"
	h.renderTab(w, r, "Mis favoritas", tabFavorites, favoritesTab(v))
}

// Pestañas de la biblioteca (libraryNav).
const (
	tabFollowing = "following"
	tabFavorites = "favorites"
	tabHistory   = "history"
)

// renderTab dibuja una pestaña de la biblioteca: la página entera, o solo la pestaña cuando la
// pide htmx al pulsarla (navTab). Al volver atrás en el historial, htmx pide la página entera.
func (h *Handler) renderTab(w http.ResponseWriter, r *http.Request, title, current string, body templ.Component) {
	if httpx.IsPartial(r) {
		httpx.Render(w, r, http.StatusOK, LibraryTabFragment(title, current, body))
		return
	}
	httpx.Render(w, r, http.StatusOK, libraryPage(title, current, body))
}

// POST /library/favorites/visibility
// public es "true" para que las favoritas salgan en el perfil y "false" para ocultarlas.
func (h *Handler) SetFavoritesVisibility(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Formulario inválido", http.StatusBadRequest)
		return
	}
	public := r.PostFormValue("public") == "true"
	if err := h.library.SetFavoritesPublic(r.Context(), auth.CurrentUser(r.Context()), public); err != nil {
		slog.Error("cambiar la visibilidad de las favoritas", "err", err)
		http.Error(w, genericError, http.StatusInternalServerError)
		return
	}
	httpx.Redirect(w, r, "/library/favorites?saved=visibility")
}

// GET /users/{username}/favorites
func (h *Handler) PublicFavorites(w http.ResponseWriter, r *http.Request) {
	username := r.PathValue("username")
	v, err := h.library.PublicFavorites(r.Context(), auth.CurrentUser(r.Context()), username, pageParam(r))
	if errors.Is(err, stories.ErrNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		slog.Error("mostrar las favoritas de un usuario", "err", err)
		http.Error(w, "Error interno", http.StatusInternalServerError)
		return
	}
	// El username no distingue mayúsculas (citext): se redirige a la forma guardada.
	if username != v.Owner.Username {
		http.Redirect(w, r, v.PageURL(v.Page), http.StatusMovedPermanently)
		return
	}
	httpx.Render(w, r, http.StatusOK, PublicFavoritesPage(v))
}

// POST /stories/{id}/favorite
func (h *Handler) AddFavorite(w http.ResponseWriter, r *http.Request) {
	h.changeFavorite(w, r, true)
}

// POST /stories/{id}/favorite/remove
func (h *Handler) RemoveFavorite(w http.ResponseWriter, r *http.Request) {
	h.changeFavorite(w, r, false)
}

// changeFavorite marca o desmarca la historia como favorita. Con htmx responde el botón en su
// nuevo estado, con el contador al día; sin JS vuelve a la página de origen.
func (h *Handler) changeFavorite(w http.ResponseWriter, r *http.Request, on bool) {
	storyID, ok := pathID(r, "id")
	if !ok {
		http.NotFound(w, r)
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Formulario inválido", http.StatusBadRequest)
		return
	}
	next := "/library/favorites"
	if n := r.PostFormValue("next"); n != "" {
		next = auth.SafeNext(n)
	}
	count, err := h.library.SetFavorite(r.Context(), auth.CurrentUser(r.Context()), storyID, on)
	state := FavoriteState{StoryID: storyID, Favorite: on, Count: count, Next: next}
	status := http.StatusOK
	switch {
	case errors.Is(err, stories.ErrNotFound):
		http.Error(w, "Historia no encontrada", http.StatusNotFound)
		return
	case errors.Is(err, ErrCannotAdd):
		state.Favorite = false
		state.Error = "Esta historia no se puede marcar como favorita."
		status = http.StatusForbidden
	case err != nil:
		slog.Error("cambiar las favoritas", "err", err, "story_id", storyID, "on", on)
		state.Favorite = !on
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
	if err != nil {
		// Sin el contador al día, el botón no lo muestra.
		state.Count = -1
	}
	httpx.Render(w, r, status, FavoriteButton(state))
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

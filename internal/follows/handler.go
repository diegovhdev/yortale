package follows

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/a-h/templ"
	"github.com/diegovhdev/yortale/internal/auth"
	"github.com/diegovhdev/yortale/internal/platform/httpx"
)

type Handler struct {
	follows *Service
}

func NewHandler(follows *Service) *Handler {
	return &Handler{follows: follows}
}

const genericError = "No se pudo guardar el cambio. Inténtalo de nuevo en un momento."

// ProfileFollow cumple stories.FollowHooks: el número de seguidores del perfil de user y el
// botón para seguirle. Devuelve nil (el perfil queda sin el bloque) si no se pudo cargar.
func (h *Handler) ProfileFollow(r *http.Request, user auth.User) templ.Component {
	b, err := h.follows.ProfileBox(r.Context(), auth.CurrentUser(r.Context()), user)
	if err != nil {
		slog.Error("cargar los seguidores del perfil", "err", err, "user_id", user.ID)
		return nil
	}
	return FollowBox(b)
}

// POST /users/{username}/follow
func (h *Handler) Follow(w http.ResponseWriter, r *http.Request) {
	h.change(w, r, true)
}

// POST /users/{username}/follow/remove
func (h *Handler) Unfollow(w http.ResponseWriter, r *http.Request) {
	h.change(w, r, false)
}

// change sigue o deja de seguir al usuario de la ruta. Con htmx responde el bloque de seguidores
// en su nuevo estado; sin JS vuelve a su perfil.
func (h *Handler) change(w http.ResponseWriter, r *http.Request, on bool) {
	username := r.PathValue("username")
	b, err := h.follows.SetFollow(r.Context(), auth.CurrentUser(r.Context()), username, on)
	status := http.StatusOK
	switch {
	case errors.Is(err, ErrNotFound):
		http.Error(w, "Usuario no encontrado", http.StatusNotFound)
		return
	case errors.Is(err, ErrSelfFollow):
		b.Error = "No puedes seguirte a ti mismo."
		status = http.StatusForbidden
	case err != nil:
		slog.Error("cambiar a quién se sigue", "err", err, "username", username, "on", on)
		b.Username = username
		b.Error = genericError
		status = http.StatusInternalServerError
	}
	if !httpx.IsHTMX(r) {
		if err != nil {
			http.Error(w, b.Error, status)
			return
		}
		httpx.Redirect(w, r, auth.ProfileURL(b.Username))
		return
	}
	httpx.Render(w, r, status, FollowBox(b))
}

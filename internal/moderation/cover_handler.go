package moderation

import (
	"errors"
	"fmt"
	"log/slog"
	"net/http"

	"github.com/diegovhdev/yortale/internal/auth"
	"github.com/diegovhdev/yortale/internal/platform/httpx"
	"github.com/diegovhdev/yortale/internal/stories"
)

type RemoveCoverForm struct {
	ExpectedURL string
	Reason      string
	Errors      map[string]string
	General     string
}

func removeCoverURL(id int64) string { return fmt.Sprintf("/moderation/stories/%d/cover/remove", id) }

func (h *Handler) RemoveCover(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(r.PathValue("id"))
	if !ok {
		notFound(w)
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Formulario inválido", http.StatusBadRequest)
		return
	}
	f := RemoveCoverForm{ExpectedURL: r.PostFormValue("cover_url"), Reason: r.PostFormValue("cover_reason")}
	err := h.mod.RemoveCover(r.Context(), auth.CurrentUser(r.Context()), id, f.ExpectedURL, f.Reason)
	status := http.StatusUnprocessableEntity
	var ve auth.ValidationErrors
	switch {
	case err == nil || errors.Is(err, ErrNoChange):
		httpx.Redirect(w, r, stories.Story{ID: id}.ModerationURL())
		return
	case errors.As(err, &ve):
		f.Errors = ve
	case errors.Is(err, ErrNotFound), errors.Is(err, ErrForbidden):
		fail(w, err, "quitar portada")
		return
	case errors.Is(err, ErrCoverChanged):
		f.General = "La portada cambió. Revisa la imagen actual antes de volver a enviarlo."
		status = http.StatusConflict
	case errors.Is(err, ErrCoverUnavailable):
		f.General = "El servicio de imágenes no está configurado. Contacta al administrador."
		status = http.StatusServiceUnavailable
	default:
		slog.Error("quitar portada", "err", err, "story_id", id)
		f.General = "No se pudo completar la retirada de la portada. Inténtalo de nuevo."
		status = http.StatusInternalServerError
	}
	v, err := h.mod.StoryCase(r.Context(), id)
	if err != nil {
		fail(w, err, "mostrar moderación de portada")
		return
	}
	if f.ExpectedURL != v.Story.CoverURL {
		f.General = "La portada cambió. Revisa la imagen actual antes de volver a enviarlo."
		f.ExpectedURL = v.Story.CoverURL
	}
	v.Cover = f
	if httpx.IsHTMX(r) {
		httpx.Render(w, r, status, CoverModeration(v.Story, f))
		return
	}
	httpx.Render(w, r, status, StoryCasePage(v))
}

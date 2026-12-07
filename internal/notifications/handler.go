package notifications

import (
	"context"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/diegovhdev/yortale/internal/auth"
	"github.com/diegovhdev/yortale/internal/platform/httpx"
	"github.com/diegovhdev/yortale/web/components"
)

type Handler struct {
	notifications *Service
}

func NewHandler(notifications *Service) *Handler {
	return &Handler{notifications: notifications}
}

// Unread es el middleware que deja en el contexto cómo contar las notificaciones sin leer de
// quien tiene la sesión iniciada (components.WithUnreadLoader). Va dentro de auth.LoadUser. La
// consulta solo se hace si se dibuja una página completa: nunca en fragmentos de htmx ni en
// redirecciones. Si falla, la cabecera no muestra el número.
func (h *Handler) Unread(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user := auth.CurrentUser(r.Context())
		if user == nil {
			next.ServeHTTP(w, r)
			return
		}
		ctx := components.WithUnreadLoader(r.Context(), func(ctx context.Context) int {
			n, err := h.notifications.UnreadCount(ctx, user)
			if err != nil {
				slog.Error("contar notificaciones sin leer", "err", err, "user_id", user.ID)
				return 0
			}
			return n
		})
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// GET /notifications
// Abrir la primera página marca las notificaciones como leídas (ver Service.Page). Es un GET
// que cambia algo, como registrar una lectura: lo peor que puede hacer otro sitio que lo
// provoque es dar por leídas las notificaciones.
func (h *Handler) Show(w http.ResponseWriter, r *http.Request) {
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	v, err := h.notifications.Page(r.Context(), auth.CurrentUser(r.Context()), page)
	if err != nil {
		slog.Error("mostrar notificaciones", "err", err)
		http.Error(w, "Error interno", http.StatusInternalServerError)
		return
	}
	// Con htmx, la paginación pide solo la lista; al volver atrás en el historial, la página entera.
	if httpx.IsPartial(r) {
		httpx.Render(w, r, http.StatusOK, NotificationList(v))
		return
	}
	httpx.Render(w, r, http.StatusOK, NotificationsPage(v))
}

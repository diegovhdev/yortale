// Package home contiene la página de inicio y la columna lateral de todas las páginas
// (Biblioteca y Explorar), que junta datos de library y stories.
package home

import (
	"log/slog"
	"net/http"

	"github.com/diegovhdev/yortale/internal/auth"
	"github.com/diegovhdev/yortale/internal/library"
	"github.com/diegovhdev/yortale/internal/platform/httpx"
	"github.com/diegovhdev/yortale/internal/stories"
)

// recentCount es cuántas historias actualizadas recientemente salen en el inicio.
const recentCount = 6

type Handler struct {
	stories *stories.Service
	library *library.Service
}

func NewHandler(stories *stories.Service, library *library.Service) *Handler {
	return &Handler{stories: stories, library: library}
}

// View es lo que muestra la página de inicio. La historia en curso de la biblioteca sale en la
// columna lateral (ver Sidebar), así que el inicio no la repite.
type View struct {
	User   *auth.User // nil para los visitantes
	Recent []stories.Story
}

// GET /
// Si falla el listado, se registra el error y la página sale sin él: el inicio no debe dar
// error por un listado.
func (h *Handler) Home(w http.ResponseWriter, r *http.Request) {
	v := View{User: auth.CurrentUser(r.Context())}
	var err error
	if v.Recent, err = h.stories.RecentlyUpdated(r.Context(), recentCount); err != nil {
		slog.Error("cargar historias recientes", "err", err)
	}
	httpx.Render(w, r, http.StatusOK, HomePage(v))
}

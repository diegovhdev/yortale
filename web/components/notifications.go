package components

import (
	"context"
	"strconv"
	"sync"
)

// UnreadLoader cuenta las notificaciones sin leer de quien mira la página. web/components no
// puede importar el paquete notifications, así que su middleware guarda esta función en el
// contexto (como SidebarLoader) y la cabecera la llama al dibujar una página completa.
type UnreadLoader func(ctx context.Context) int

type unreadKey struct{}

// WithUnreadLoader guarda en el contexto cómo contar las notificaciones sin leer.
func WithUnreadLoader(ctx context.Context, load UnreadLoader) context.Context {
	return context.WithValue(ctx, unreadKey{}, load)
}

func loadUnread(ctx context.Context) int {
	load, _ := ctx.Value(unreadKey{}).(UnreadLoader)
	if load == nil {
		return 0
	}
	return load(ctx)
}

// chrome es lo que la página dibuja alrededor del contenido y sale de la base de datos: la
// columna lateral (nil si la página no la lleva) y las notificaciones sin leer de la cabecera.
type chrome struct {
	sidebar *Sidebar
	unread  int
}

// loadChrome carga la columna lateral (si withSidebar) y el número de notificaciones sin leer a
// la vez, para que la página espere a la consulta más lenta y no a la suma de las dos.
func loadChrome(ctx context.Context, withSidebar bool) chrome {
	var c chrome
	var wg sync.WaitGroup
	if withSidebar {
		wg.Go(func() { c.sidebar = loadSidebar(ctx) })
	}
	c.unread = loadUnread(ctx)
	wg.Wait()
	return c
}

// unreadBadge es el número del aviso de notificaciones: «99+» a partir de 100.
func unreadBadge(n int) string {
	if n > 99 {
		return "99+"
	}
	return strconv.Itoa(n)
}

// unreadLabel es la descripción del aviso para los lectores de pantalla.
func unreadLabel(n int) string {
	if n == 1 {
		return "1 notificación sin leer"
	}
	return strconv.Itoa(n) + " notificaciones sin leer"
}

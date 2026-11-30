package components

import (
	"context"

	"github.com/a-h/templ"
)

// Sidebar es la columna lateral de Layout: la ventana «Biblioteca» y la ventana «Explorar»
// con las novedades. En pantallas estrechas se pliega bajo la cabecera.
//
// web/components no puede importar library ni stories (ellas importan components), así que
// home.Handler.Sidebar guarda en el contexto una función que la carga (WithSidebar), y Layout
// la llama al dibujarse. Así solo se consulta la base de datos en las páginas que la muestran:
// no en los fragmentos htmx, las redirecciones ni las páginas con FocusLayout.
type Sidebar struct {
	// Library es la ventana «Biblioteca»; nil si no se muestra (en la propia biblioteca o si
	// falló al cargarse).
	Library *SidebarLibrary
	// New son las novedades de la ventana «Explorar»: las últimas historias publicadas.
	New []SidebarStory
	// ExploreCurrent marca la ventana «Explorar» como la página actual (en /stories).
	ExploreCurrent bool
}

// SidebarLibrary es la ventana «Biblioteca».
type SidebarLibrary struct {
	// Guest es true para los visitantes: la ventana los invita a iniciar sesión.
	Guest bool
	// Story es la historia de la biblioteca abierta más recientemente; nil si está vacía.
	// Su URL lleva al capítulo por el que va el lector.
	Story *SidebarStory
	// Chapter es el título del último capítulo leído; "" si no empezó o si se borró.
	Chapter string
	// Status resume el progreso: «2 nuevos», «3 sin leer», «Al día» o «Sin empezar».
	Status string
	// StatusKind elige el aspecto de Status: StatusNew, StatusUnread, StatusDone o "".
	StatusKind string
	// Action es el texto del enlace a la historia («Seguir →», «Empezar →»); "" si no tiene.
	Action string
	// Others es una línea al pie («Y 2 historias más con capítulos sin leer»); "" si no hay más.
	Others string
}

// Valores de SidebarLibrary.StatusKind.
const (
	StatusNew    = "new"
	StatusUnread = "unread"
	StatusDone   = "done"
)

// SidebarStory es una historia de la columna lateral.
type SidebarStory struct {
	Title string
	URL   string
	Meta  string // «por autor · género · hace 2 h»; "" si no se muestra
	// Cover es la portada a tamaño de tarjeta (stories.StoryCover), para la historia en curso.
	Cover templ.Component
	// ThumbSrc es la portada pequeña (cover_sm) para las miniaturas, o "" si no tiene: entonces
	// la miniatura es el degradado ThumbTone (cover-tone-N), sin el título.
	ThumbSrc  string
	ThumbTone string
}

// SidebarLoader carga la columna lateral de la página que se está dibujando.
type SidebarLoader func(ctx context.Context) *Sidebar

type sidebarKey struct{}

// WithSidebar guarda en el contexto cómo cargar la columna lateral.
func WithSidebar(ctx context.Context, load SidebarLoader) context.Context {
	return context.WithValue(ctx, sidebarKey{}, load)
}

// loadSidebar carga la columna lateral, o devuelve nil si la petición no la prepara.
func loadSidebar(ctx context.Context) *Sidebar {
	load, _ := ctx.Value(sidebarKey{}).(SidebarLoader)
	if load == nil {
		return nil
	}
	return load(ctx)
}

// statusClass es la clase de la etiqueta de progreso: las mismas que usa la biblioteca.
func (l SidebarLibrary) statusClass() string {
	switch l.StatusKind {
	case StatusNew:
		return "library-new"
	case StatusUnread:
		return "library-unread"
	case StatusDone:
		return "library-up-to-date"
	}
	return "sidebar-status"
}

// drawerLabel es el texto de la barra plegable del móvil.
func (s Sidebar) drawerLabel() string {
	if s.Library == nil {
		return "Explorar"
	}
	return "Biblioteca y Explorar"
}

// Package library es la biblioteca del lector: las historias que sigue (por dónde va en cada
// una y cuántos capítulos nuevos tienen desde el último que leyó), sus favoritas y las que leyó
// sin seguirlas.
//
// La biblioteca y las favoritas son las listas reading_lists de tipo 'library' y 'favorites'
// de cada usuario (como mucho una de cada, por el índice reading_lists_one_system_list). Se
// crean la primera vez que el lector guarda una historia en ellas. La biblioteca es privada;
// las favoritas salen en su perfil salvo que las haga privadas (reading_lists.is_public).
package library

import (
	"fmt"
	"net/url"
	"strconv"
	"time"

	"github.com/diegovhdev/yortale/internal/auth"
	"github.com/diegovhdev/yortale/internal/stories"
)

// ChapterRef es un capítulo dentro de una entrada de la biblioteca: solo lo necesario para enlazarlo.
type ChapterRef struct {
	ID    int64
	Title string
}

// Progress es por dónde va el lector en una historia de su biblioteca, tal como lo calcula el
// repositorio a partir de reading_progress.
type Progress struct {
	StoryID int64
	AddedAt time.Time
	// Started dice si ha leído algún capítulo publicado de la historia.
	Started bool
	// LastRead es el último capítulo que abrió; nil si no empezó o si ese capítulo se borró.
	LastRead *ChapterRef
	// Next es el siguiente capítulo publicado sin leer (el primero, si no empezó); nil si está al día.
	Next *ChapterRef
	// Unread es cuántos capítulos publicados van detrás del último leído (todos, si no empezó).
	Unread int
	// New es cuántos de los Unread se publicaron después de su última lectura (0 si no empezó).
	New int
}

// Entry es una historia de la biblioteca con su progreso.
type Entry struct {
	Story stories.Story
	Progress
}

// NextURL es el enlace para seguir leyendo: el siguiente capítulo o, si está al día, el
// último leído. "" si no hay ninguno (una historia sin capítulos publicados).
func (e Entry) NextURL() string {
	switch {
	case e.Next != nil:
		return chapterURL(e.Story, e.Next.ID)
	case e.LastRead != nil:
		return chapterURL(e.Story, e.LastRead.ID)
	}
	return ""
}

// UpToDate dice si el lector ya leyó todos los capítulos publicados.
func (e Entry) UpToDate() bool { return e.Started && e.Unread == 0 }

func chapterURL(s stories.Story, chapterID int64) string {
	return stories.Chapter{ID: chapterID}.URL(s)
}

// UnreadLabel es «1 capítulo sin leer» o «N capítulos sin leer».
func (e Entry) UnreadLabel() string {
	if e.Unread == 1 {
		return "1 capítulo sin leer"
	}
	return strconv.Itoa(e.Unread) + " capítulos sin leer"
}

// NewLabel es «1 nuevo» o «N nuevos»: los publicados desde su última lectura.
func (e Entry) NewLabel() string {
	if e.New == 1 {
		return "1 nuevo"
	}
	return strconv.Itoa(e.New) + " nuevos"
}

// View es una página de la biblioteca («Siguiendo») o de las leídas recientemente.
type View struct {
	Entries []Entry
	Page    int
	HasNext bool
	Base    string // la URL de la página sin ?page
}

// PageURL es el enlace a otra página del mismo listado.
func (v View) PageURL(page int) string { return pageURL(v.Base, page) }

func pageURL(base string, page int) string {
	if page > 1 {
		return fmt.Sprintf("%s?page=%d", base, page)
	}
	return base
}

// Membership dice en qué listas del lector está una historia.
type Membership struct {
	InLibrary bool
	Favorite  bool
}

// FavoritesView es la pestaña «Favoritas» de la biblioteca.
type FavoritesView struct {
	Stories []stories.Story
	Public  bool // si salen en el perfil del lector
	Saved   bool // se acaba de cambiar la visibilidad
	Page    int
	HasNext bool
	Base    string
}

func (v FavoritesView) PageURL(page int) string { return pageURL(v.Base, page) }

// ProfileFavoritesView son las favoritas de un usuario en su perfil público o en su página.
type ProfileFavoritesView struct {
	Owner   auth.User
	IsOwner bool // quien mira es su dueño
	Private bool // las ocultó del perfil: solo las ve su dueño
	Stories []stories.Story
	Page    int
	HasNext bool
}

// URL es la página con todas las favoritas del usuario.
func (v ProfileFavoritesView) URL() string { return FavoritesURL(v.Owner.Username) }

func (v ProfileFavoritesView) PageURL(page int) string { return pageURL(v.URL(), page) }

// FavoritesURL es la página pública de las favoritas de username.
func FavoritesURL(username string) string {
	return auth.ProfileURL(username) + "/favorites"
}

// FavoriteState es el botón para marcar o desmarcar una historia como favorita.
type FavoriteState struct {
	StoryID  int64
	Favorite bool
	Count    int64 // cuántos lectores la tienen en sus favoritas
	// Next es la página a la que se vuelve sin JS.
	Next  string
	Error string
}

func (f FavoriteState) AddURL() string { return fmt.Sprintf("/stories/%d/favorite", f.StoryID) }
func (f FavoriteState) RemoveURL() string {
	return fmt.Sprintf("/stories/%d/favorite/remove", f.StoryID)
}

// favoriteLabel y favoriteTitle son el texto del botón de favorita y su descripción. Deben
// coincidir con label y title de favorite-button.js, que los cambia al pulsar.
func favoriteLabel(on bool) string {
	if on {
		return "Favorita"
	}
	return "Marcar como favorita"
}

func favoriteTitle(on bool) string {
	if on {
		return "Quitar de mis favoritas"
	}
	return "Marcar como favorita"
}

// Action es la URL del formulario: quitarla de favoritas si ya lo es, marcarla si no.
func (f FavoriteState) Action() string {
	if f.Favorite {
		return f.RemoveURL()
	}
	return f.AddURL()
}

// ButtonState es el botón para guardar o quitar una historia de la biblioteca.
type ButtonState struct {
	StoryID   int64
	InLibrary bool
	// Next es la página a la que se vuelve sin JS (la de la historia o el capítulo).
	Next  string
	Error string
}

func (b ButtonState) AddURL() string    { return fmt.Sprintf("/stories/%d/library", b.StoryID) }
func (b ButtonState) RemoveURL() string { return fmt.Sprintf("/stories/%d/library/remove", b.StoryID) }

// Action es la URL del formulario: quitar si ya está en la biblioteca, añadir si no.
func (b ButtonState) Action() string {
	if b.InLibrary {
		return b.RemoveURL()
	}
	return b.AddURL()
}

func queryEscape(s string) string { return url.QueryEscape(s) }

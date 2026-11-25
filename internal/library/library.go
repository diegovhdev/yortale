// Package library es la biblioteca del lector: las historias que sigue, por dónde va en cada
// una y cuántos capítulos nuevos tienen desde el último que leyó.
//
// La biblioteca es la lista reading_lists de tipo 'library' de cada usuario (como mucho una,
// por el índice reading_lists_one_system_list). Se crea la primera vez que el lector guarda
// una historia. Es privada: solo la ve su dueño.
package library

import (
	"fmt"
	"net/url"
	"strconv"
	"time"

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

// View es la página de la biblioteca.
type View struct {
	Entries []Entry
	Page    int
	HasNext bool
}

// PageURL es el enlace a otra página de la biblioteca.
func (v View) PageURL(page int) string {
	if page > 1 {
		return fmt.Sprintf("/library?page=%d", page)
	}
	return "/library"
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

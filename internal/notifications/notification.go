// Package notifications avisa a cada usuario de lo que pasa alrededor de lo suyo: respuestas a
// sus comentarios, comentarios en sus capítulos, seguidores nuevos e historias nuevas de los
// autores que sigue. Son las filas de la tabla notifications.
//
// Las crean otras features a través de interfaces pequeñas que cumple *Service
// (comments.Notifier, follows.Notifier, stories.Notifier), conectadas en main.go; si crear una
// falla, se registra en el log y la acción que la provocó sigue adelante. Se leen en
// /notifications, que las marca como leídas, y su número sin leer sale en la cabecera.
//
// Los capítulos nuevos de las historias de la biblioteca no se notifican (new_chapter no se usa):
// la biblioteca ya los cuenta al leer, sin una fila por lector y capítulo.
package notifications

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/diegovhdev/yortale/internal/auth"
	"github.com/diegovhdev/yortale/web/components"
)

// Tipos de notificación que se crean y se muestran. Son valores del CHECK de notifications.type.
const (
	TypeCommentReply = "comment_reply" // alguien respondió a un comentario tuyo
	TypeNewComment   = "new_comment"   // alguien comentó en un capítulo tuyo
	TypeNewFollower  = "new_follower"  // alguien empezó a seguirte
	TypeNewStory     = "new_story"     // un autor que sigues publicó una historia nueva
)

// excerptRunes es cuánto texto de un comentario se muestra en la notificación.
const excerptRunes = 140

// Notification es una notificación con lo necesario para dibujarla. Los datos de la historia,
// el capítulo y el comentario solo están en los tipos que los tienen.
type Notification struct {
	ID        int64
	Type      string
	CreatedAt time.Time
	Unread    bool // no estaba leída al cargar la página

	// Quién la provocó; ActorID es 0 si la cuenta ya no existe.
	ActorID          int64
	ActorUsername    string
	ActorDisplayName string
	ActorAvatarURL   string

	StoryID      int64
	StoryTitle   string
	StorySlug    string
	ChapterID    int64
	ChapterTitle string
	CommentID    int64
	CommentBody  string
}

// ActorName es el nombre para mostrar de quien la provocó, o su username si no tiene uno.
func (n Notification) ActorName() string {
	switch {
	case n.ActorID == 0:
		return "Una cuenta borrada"
	case n.ActorDisplayName != "":
		return n.ActorDisplayName
	}
	return n.ActorUsername
}

// ActorURL es el perfil de quien la provocó; "" si la cuenta ya no existe.
func (n Notification) ActorURL() string {
	if n.ActorID == 0 {
		return ""
	}
	return auth.ProfileURL(n.ActorUsername)
}

// Avatar es la foto de quien la provocó, para components.Avatar.
func (n Notification) Avatar() components.AvatarProps {
	return components.AvatarProps{URL: n.ActorAvatarURL, Name: n.ActorName(), Seed: n.ActorID}
}

// StoryURL es la página de la historia.
func (n Notification) StoryURL() string {
	return fmt.Sprintf("/stories/%d/%s", n.StoryID, url.PathEscape(n.StorySlug))
}

// CommentURL lleva al comentario dentro de su capítulo (comments redirige a la página correcta).
func (n Notification) CommentURL() string {
	return "/comments/" + strconv.FormatInt(n.CommentID, 10)
}

// Excerpt es el principio del comentario, en una línea.
func (n Notification) Excerpt() string {
	s := []rune(strings.Join(strings.Fields(n.CommentBody), " "))
	if len(s) <= excerptRunes {
		return string(s)
	}
	return string(s[:excerptRunes]) + "…"
}

// View es una página de /notifications.
type View struct {
	Notifications []Notification
	Page          int
	HasNext       bool
}

// PageURL es el enlace a otra página de las notificaciones.
func (v View) PageURL(page int) string {
	if page > 1 {
		return fmt.Sprintf("/notifications?page=%d", page)
	}
	return "/notifications"
}

// formatDateTime es la fecha que se ve sin JS (relative-time.js la cambia por «hace 5 minutos»).
func formatDateTime(t time.Time) string {
	return t.Local().Format("02/01/2006 15:04")
}

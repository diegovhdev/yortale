// Package follows permite seguir a otros usuarios (autores) y cuenta sus seguidores. Es la tabla
// follows: una fila por cada par seguidor → seguido, nunca uno mismo (CHECK de la tabla).
//
// Por ahora se sigue y se deja de seguir desde el perfil público (/users/{username}), que dibuja
// stories con lo que le da este paquete (ver stories.FollowHooks). Seguir a alguien es la base de
// las notificaciones de historias nuevas, que aún no existen.
package follows

import (
	"net/url"
	"strconv"

	"github.com/diegovhdev/yortale/internal/auth"
)

// Box es el bloque de seguidores del perfil de un usuario: cuántos tiene y, según quién mira, el
// botón para seguirle o dejar de seguirle.
type Box struct {
	Username  string // el usuario del perfil, tal como está guardado
	Followers int64  // cuántos le siguen; negativo si no se sabe (no se muestra)
	Following bool   // quien mira ya le sigue
	Visitor   bool   // quien mira no ha iniciado sesión: se le ofrece entrar para seguir
	IsOwner   bool   // quien mira es el propio usuario: solo ve el número
	Error     string
}

func (b Box) FollowURL() string   { return auth.ProfileURL(b.Username) + "/follow" }
func (b Box) UnfollowURL() string { return auth.ProfileURL(b.Username) + "/follow/remove" }

// Action es la URL del formulario: dejar de seguir si ya le sigue, seguir si no.
func (b Box) Action() string {
	if b.Following {
		return b.UnfollowURL()
	}
	return b.FollowURL()
}

// LoginURL lleva a iniciar sesión y vuelve al perfil.
func (b Box) LoginURL() string {
	return "/login?next=" + url.QueryEscape(auth.ProfileURL(b.Username))
}

// FollowersLabel es «1 seguidor» o «N seguidores». Debe coincidir con countLabel de
// web/static/js/follow-button.js.
func (b Box) FollowersLabel() string {
	if b.Followers == 1 {
		return "1 seguidor"
	}
	return strconv.FormatInt(b.Followers, 10) + " seguidores"
}

// buttonLabel y buttonTitle son el texto del botón y su descripción. Deben coincidir con label y
// title de web/static/js/follow-button.js, que los cambia al pulsar.
func (b Box) buttonLabel() string {
	if b.Following {
		return "Siguiendo"
	}
	return "Seguir"
}

func (b Box) buttonTitle() string {
	if b.Following {
		return "Dejar de seguir a @" + b.Username
	}
	return "Seguir a @" + b.Username
}

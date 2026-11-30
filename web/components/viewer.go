package components

import (
	"context"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/diegovhdev/yortale/internal/platform/cloudinary"
)

// Viewer es quien tiene la sesión iniciada, tal como lo necesita la cabecera del Layout.
// web/components no puede importar auth (auth importa components), así que auth.LoadUser
// guarda en el contexto este resumen del usuario además del *auth.User.
type Viewer struct {
	ID         int64
	Username   string
	Name       string // nombre para mostrar, o el username si no tiene
	ProfileURL string
	AvatarURL  string // "" si no tiene foto de perfil
	IsStaff    bool   // moderador o administrador: el menú enlaza al panel de moderación
}

type viewerKey struct{}

// WithViewer guarda en el contexto a quien está viendo la página.
func WithViewer(ctx context.Context, v *Viewer) context.Context {
	return context.WithValue(ctx, viewerKey{}, v)
}

// CurrentViewer devuelve a quien está viendo la página, o nil si es un visitante.
func CurrentViewer(ctx context.Context) *Viewer {
	v, _ := ctx.Value(viewerKey{}).(*Viewer)
	return v
}

// avatarTones es cuántos degradados tienen los avatares generados. Usan las mismas clases que
// las portadas generadas (cover-tone-N en app.css), así que debe coincidir con coverTones.
const avatarTones = 6

// AvatarProps describe la foto de perfil de un usuario.
type AvatarProps struct {
	URL  string // URL original en Cloudinary; "" si no tiene foto
	Name string // para la inicial del avatar generado
	Seed int64  // el id del usuario: elige el color del avatar generado
	// Large usa avatar_lg (256 px, mostrado a 8rem) y Medium, avatar_md (96 px, mostrado a
	// 2.5rem en la cabecera), en lugar de avatar_sm (64 px, mostrado a 2rem): todos bastan para
	// pantallas de doble densidad. Las transformaciones con nombre están en Cloudinary.
	Large  bool
	Medium bool
	Alt    string // "" si es decorativo (el nombre ya está al lado)
}

func (p AvatarProps) src() string {
	switch {
	case p.Large:
		return cloudinary.Variant(p.URL, "avatar_lg")
	case p.Medium:
		return cloudinary.Variant(p.URL, "avatar_md")
	}
	return cloudinary.Variant(p.URL, "avatar_sm")
}

// pixels es el lado de la imagen que entrega Cloudinary, para width y height.
func (p AvatarProps) pixels() string {
	switch {
	case p.Large:
		return "256"
	case p.Medium:
		return "96"
	}
	return "64"
}

func (p AvatarProps) class() string {
	switch {
	case p.Large:
		return "avatar avatar-lg"
	case p.Medium:
		return "avatar avatar-md"
	}
	return "avatar"
}

func (p AvatarProps) tone() string {
	seed := p.Seed % avatarTones
	if seed < 0 {
		seed = -seed
	}
	return "cover-tone-" + strconv.FormatInt(seed, 10)
}

// initial es la primera letra del nombre, en mayúscula; "?" si no hay nombre.
func (p AvatarProps) initial() string {
	r, _ := utf8.DecodeRuneInString(strings.TrimSpace(p.Name))
	if r == utf8.RuneError {
		return "?"
	}
	return string(unicode.ToUpper(r))
}

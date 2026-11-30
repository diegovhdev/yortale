package auth

import (
	"context"
	"io"

	"github.com/diegovhdev/yortale/internal/platform/images"
)

// AvatarStore guarda las fotos de perfil fuera de la base de datos. Lo cumple
// *cloudinary.Client; es nil si no está configurado, y entonces no se pueden subir fotos.
// Está exportada para que main.go pueda dejar la variable en nil sin el problema de una
// interfaz que guarda un puntero nil.
type AvatarStore interface {
	Upload(ctx context.Context, dir string, data []byte, maxWidth, maxHeight int) (string, error)
	Delete(ctx context.Context, url string) error
}

const (
	// avatarField es el name del campo de archivo y la clave de su error.
	avatarField = "avatar"
	// avatarDir es la carpeta de las fotos de perfil dentro de la cuenta de imágenes.
	avatarDir = "avatars"
	// maxAvatarBytes es lo que puede pesar la foto. El cuerpo del formulario admite algo más
	// (maxAvatarFormBytes) para que una foto demasiado grande se rechace con un mensaje en su
	// campo y no con un error de la petición.
	maxAvatarBytes     = 5 << 20
	maxAvatarFormBytes = 6 << 20
	// La foto se muestra cuadrada y como mucho a 256 px (avatar_lg); por debajo de
	// minAvatarSize se vería borrosa. maxAvatarPixels es el límite de Cloudinary.
	minAvatarSize   = 128
	maxAvatarPixels = 25_000_000
	// El original se guarda reducido a storedAvatarSize como mucho por lado, sin recortarlo:
	// avatar_sm, avatar_md y avatar_lg recortan el cuadrado centrado en la cara (g_face).
	storedAvatarSize = 800
)

// avatarAccept es el atributo accept del campo de archivo.
const avatarAccept = images.Accept

var avatarLimits = images.Limits{
	MaxBytes: maxAvatarBytes, MinWidth: minAvatarSize, MinHeight: minAvatarSize, MaxPixels: maxAvatarPixels,
}

// AvatarUpload es la imagen que el usuario eligió en el formulario, tal como llega.
type AvatarUpload struct {
	File io.Reader
	Size int64
}

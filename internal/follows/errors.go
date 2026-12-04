package follows

import "errors"

var (
	// ErrNotFound: no existe ningún usuario con ese username.
	ErrNotFound = errors.New("usuario no encontrado")
	// ErrSelfFollow: nadie puede seguirse a sí mismo (lo prohíbe también el CHECK de follows).
	ErrSelfFollow = errors.New("no puedes seguirte a ti mismo")
)

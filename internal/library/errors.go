package library

import "errors"

// ErrCannotAdd: la historia se puede ver, pero no guardar (es del propio lector, es un
// borrador o está oculta por moderación).
var ErrCannotAdd = errors.New("esta historia no se puede añadir a la biblioteca")

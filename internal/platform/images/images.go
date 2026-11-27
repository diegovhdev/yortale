// Package images comprueba las imágenes que suben los usuarios (portadas, fotos de perfil)
// antes de mandarlas al servicio de imágenes. Solo lee la cabecera de cada imagen para saber
// sus dimensiones: nunca la decodifica entera.
package images

import (
	"bytes"
	"fmt"
	"image"
	_ "image/jpeg" // registran los formatos que acepta image.DecodeConfig
	_ "image/png"
	"io"
	"net/http"

	_ "golang.org/x/image/webp"
)

// Accept es el atributo accept de los campos de archivo: los formatos que se aceptan.
const Accept = "image/jpeg,image/png,image/webp"

// types son los formatos aceptados, por su tipo detectado (no por la extensión).
var types = map[string]bool{"image/jpeg": true, "image/png": true, "image/webp": true}

// Limits son las condiciones que debe cumplir una imagen.
type Limits struct {
	MaxBytes            int64 // lo que puede pesar
	MinWidth, MinHeight int   // por debajo se vería borrosa
	MaxPixels           int   // ancho × alto; el de Cloudinary es 25 megapíxeles
}

// Read lee la imagen y comprueba que cumple l. Devuelve sus bytes, o un mensaje para el
// usuario si no sirve. size es el tamaño que declara el formulario, que puede mentir: también
// se cuenta lo que de verdad llega. Se lee entera en memoria porque como mucho pesa l.MaxBytes.
func Read(r io.Reader, size int64, l Limits) ([]byte, string) {
	tooBig := fmt.Sprintf("La imagen pesa más de %d MB. Elige una más ligera.", l.MaxBytes>>20)
	if size > l.MaxBytes {
		return nil, tooBig
	}
	data, err := io.ReadAll(io.LimitReader(r, l.MaxBytes+1))
	switch {
	case err != nil:
		return nil, "No pudimos leer la imagen. Vuelve a elegirla."
	case int64(len(data)) > l.MaxBytes:
		return nil, tooBig
	case len(data) == 0:
		return nil, "La imagen está vacía. Elige otra."
	}
	if !types[http.DetectContentType(data)] {
		return nil, "Elige una imagen JPG, PNG o WebP."
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	switch {
	case err != nil:
		return nil, "La imagen parece dañada. Prueba a guardarla de nuevo o elige otra."
	case cfg.Width < l.MinWidth || cfg.Height < l.MinHeight:
		return nil, fmt.Sprintf("La imagen mide %d × %d píxeles; necesita al menos %d × %d para no verse borrosa.",
			cfg.Width, cfg.Height, l.MinWidth, l.MinHeight)
	case cfg.Width*cfg.Height > l.MaxPixels:
		return nil, fmt.Sprintf("La imagen mide %d × %d píxeles, demasiado. Redúcela a menos de %d megapíxeles.",
			cfg.Width, cfg.Height, l.MaxPixels/1_000_000)
	}
	return data, ""
}

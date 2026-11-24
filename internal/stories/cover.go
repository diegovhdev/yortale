package stories

import (
	"bytes"
	"context"
	"fmt"
	"image"
	_ "image/jpeg" // registran los formatos que acepta image.DecodeConfig
	_ "image/png"
	"io"
	"net/http"
	"strconv"

	"github.com/diegovhdev/yortale/internal/platform/cloudinary"
	_ "golang.org/x/image/webp"
)

// CoverStore guarda las imágenes de portada fuera de la base de datos. Lo cumple
// *cloudinary.Client; es nil si no está configurado, y entonces no se pueden subir portadas.
// Está exportada para que main.go pueda dejar la variable en nil sin el problema de una
// interfaz que guarda un puntero nil.
type CoverStore interface {
	Upload(ctx context.Context, dir string, data []byte, maxWidth, maxHeight int) (string, error)
	Delete(ctx context.Context, url string) error
}

const (
	// coverField es el name del campo de archivo y la clave de sus errores.
	coverField = "cover"
	// removeCoverField es la casilla para quitar la portada al editar.
	removeCoverField = "remove_cover"
	// coverDir es la carpeta de las portadas dentro de la cuenta de imágenes.
	coverDir = "covers"
	// maxCoverBytes es lo que puede pesar la imagen subida. El cuerpo del formulario admite
	// algo más (maxStoryFormBytes) para que una imagen demasiado grande se rechace con un error
	// en su campo, conservando lo demás que escribió el autor.
	maxCoverBytes     = 5 << 20
	maxStoryFormBytes = 12 << 20
	// Una portada se muestra en proporción 2:3; más pequeña que minCoverWidth×minCoverHeight
	// se vería borrosa incluso en las tarjetas. maxCoverPixels es el límite de Cloudinary.
	minCoverWidth  = 200
	minCoverHeight = 300
	maxCoverPixels = 25_000_000
	// El original se guarda reducido a storedCoverWidth×storedCoverHeight como mucho: es el
	// doble de lo que se muestra en la página de la historia, y así no se gasta espacio.
	storedCoverWidth  = 1200
	storedCoverHeight = 1800
	// coverTones es cuántas combinaciones de color tienen las portadas generadas (cover-tone-N
	// en app.css).
	coverTones = 6
)

// coverTypes son los formatos que se aceptan, por su tipo detectado (no por la extensión).
var coverTypes = map[string]string{"image/jpeg": "JPG", "image/png": "PNG", "image/webp": "WebP"}

// coverAccept es el atributo accept del campo de archivo.
const coverAccept = "image/jpeg,image/png,image/webp"

// CoverUpload es la imagen que el autor eligió en el formulario, tal como llega.
type CoverUpload struct {
	File io.Reader
	Size int64
}

// readCover lee y comprueba la imagen. Devuelve sus bytes, o un mensaje para el autor si no
// sirve. Se lee entera en memoria porque como mucho pesa maxCoverBytes.
func readCover(c *CoverUpload) ([]byte, string) {
	tooBig := fmt.Sprintf("La imagen pesa más de %d MB. Elige una más ligera.", maxCoverBytes>>20)
	if c.Size > maxCoverBytes {
		return nil, tooBig
	}
	data, err := io.ReadAll(io.LimitReader(c.File, maxCoverBytes+1))
	switch {
	case err != nil:
		return nil, "No pudimos leer la imagen. Vuelve a elegirla."
	case len(data) > maxCoverBytes:
		return nil, tooBig
	case len(data) == 0:
		return nil, "La imagen está vacía. Elige otra."
	}
	if _, ok := coverTypes[http.DetectContentType(data)]; !ok {
		return nil, "La portada debe ser una imagen JPG, PNG o WebP."
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	switch {
	case err != nil:
		return nil, "La imagen parece dañada. Prueba a guardarla de nuevo o elige otra."
	case cfg.Width < minCoverWidth || cfg.Height < minCoverHeight:
		return nil, fmt.Sprintf("La imagen mide %d × %d píxeles; necesita al menos %d × %d para no verse borrosa.",
			cfg.Width, cfg.Height, minCoverWidth, minCoverHeight)
	case cfg.Width*cfg.Height > maxCoverPixels:
		return nil, fmt.Sprintf("La imagen mide %d × %d píxeles, demasiado. Redúcela a menos de 25 megapíxeles.",
			cfg.Width, cfg.Height)
	}
	return data, ""
}

// HasCover dice si la historia tiene una portada subida.
func (s Story) HasCover() bool { return s.CoverURL != "" }

// CoverSrc es la portada pequeña (cover_sm, 200×300) y CoverSrcset, los dos tamaños para que el
// navegador elija según el ancho en pantalla y la densidad de píxeles.
func (s Story) CoverSrc() string { return cloudinary.Variant(s.CoverURL, "cover_sm") }

func (s Story) CoverSrcset() string {
	return cloudinary.Variant(s.CoverURL, "cover_sm") + " 200w, " +
		cloudinary.Variant(s.CoverURL, "cover_lg") + " 600w"
}

// CoverAlt es el texto alternativo de la portada donde no está el título al lado.
func (s Story) CoverAlt() string { return "Portada de «" + s.Title + "»" }

// CoverTone elige el color de la portada generada a partir del id, para que cada historia sin
// portada tenga siempre la misma y dos seguidas en un listado no suelan coincidir.
func (s Story) CoverTone() string { return coverToneClass(s.ID) }

func coverToneClass(id int64) string {
	return "cover-tone-" + strconv.FormatInt(id%coverTones, 10)
}

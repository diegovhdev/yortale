package web

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
	"mime"
	"net/http"
	"path"
	"strings"
	"sync"
	"time"

	"github.com/diegovhdev/yortale/internal/platform/httpx"
)

// asset representa un recurso estático cargado y listo para servir. Conserva
// el contenido original, su hash para versionar la URL, el tipo MIME y una
// copia gzip solo cuando la compresión reduce el tamaño.
type asset struct {
	data        []byte
	gz          []byte
	hash        string
	contentType string
}

// assets carga y prepara los recursos incluidos en StaticFS una sola vez.
// Como están incrustados en el ejecutable, su contenido no cambia mientras
// el servidor está en ejecución.
var assets = sync.OnceValue(func() map[string]*asset {
	m := map[string]*asset{}
	err := fs.WalkDir(StaticFS, "static", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := StaticFS.ReadFile(p)
		if err != nil {
			return err
		}
		sum := sha256.Sum256(data)
		a := &asset{
			data:        data,
			hash:        hex.EncodeToString(sum[:6]),
			contentType: mime.TypeByExtension(path.Ext(p)),
		}
		if a.contentType == "" {
			// Si Go no reconoce la extensión, se intenta identificar el tipo MIME
			// a partir del contenido del archivo.
			a.contentType = http.DetectContentType(data)
		}
		if strings.HasPrefix(a.contentType, "text/") || strings.Contains(a.contentType, "javascript") {
			// Se comprimen los recursos de texto y se guarda la copia gzip solo
			// si ocupa menos que el archivo original.
			var buf bytes.Buffer
			zw, _ := gzip.NewWriterLevel(&buf, gzip.BestCompression)
			_, _ = zw.Write(data)
			_ = zw.Close()
			if buf.Len() < len(data) {
				a.gz = buf.Bytes()
			}
		}
		m[strings.TrimPrefix(p, "static/")] = a
		return nil
	})
	if err != nil {
		// No poder leer los recursos incrustados indica un error en su empaquetado.
		panic("leer archivos estáticos: " + err.Error())
	}
	return m
})

// Asset devuelve la URL pública de un recurso relativo a web/static e incluye
// el hash de su contenido en ?v=. Si cambia el archivo, cambia la URL y el
// navegador no reutiliza en su lugar una versión anterior guardada en caché.
func Asset(name string) string {
	if a, ok := assets()[name]; ok {
		return "/static/" + name + "?v=" + a.hash
	}
	return "/static/" + name
}

// StaticHandler sirve los recursos de web/static. Al registrarlo en el router,
// se debe quitar el prefijo /static/ con http.StripPrefix.
// Una URL con el hash ?v= correcto se puede guardar en caché durante un año;
// sin ese hash, el navegador debe revalidarla usando el ETag.
func StaticHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		a, ok := assets()[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		h := w.Header()
		h.Set("Content-Type", a.contentType)
		h.Set("X-Content-Type-Options", "nosniff")
		// Indica a las cachés que la respuesta puede variar según la compresión aceptada.
		h.Add("Vary", "Accept-Encoding")
		if r.URL.Query().Get("v") == a.hash {
			h.Set("Cache-Control", "public, max-age=31536000, immutable")
		} else {
			h.Set("Cache-Control", "no-cache")
		}

		data, etag := a.data, `"`+a.hash+`"`
		if a.gz != nil && httpx.AcceptsGzip(r) {
			data, etag = a.gz, `"`+a.hash+`-gz"`
			h.Set("Content-Encoding", "gzip")
		}
		h.Set("ETag", etag)
		// ServeContent responde 304 cuando If-None-Match coincide con el ETag
		// de la representación solicitada (original o comprimida).
		http.ServeContent(w, r, r.URL.Path, time.Time{}, bytes.NewReader(data))
	})
}

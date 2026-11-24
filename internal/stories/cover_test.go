package stories

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/color"
	"image/gif"
	"image/png"
	"strings"
	"sync"
	"testing"
)

func pngBytes(t *testing.T, w, h int) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, w, h))); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func upload(data []byte) *CoverUpload {
	return &CoverUpload{File: bytes.NewReader(data), Size: int64(len(data))}
}

func TestReadCover(t *testing.T) {
	var gifBuf bytes.Buffer
	if err := gif.Encode(&gifBuf, image.NewPaletted(image.Rect(0, 0, 400, 600), color.Palette{color.Black, color.White}), nil); err != nil {
		t.Fatal(err)
	}
	valid := pngBytes(t, 200, 300)

	tests := []struct {
		name    string
		in      *CoverUpload
		wantErr string // parte del mensaje; "" si debe aceptarse
	}{
		{"válida", upload(valid), ""},
		{"pequeña", upload(pngBytes(t, 199, 300)), "al menos 200 × 300"},
		{"gif", upload(gifBuf.Bytes()), "JPG, PNG o WebP"},
		{"texto", upload([]byte("<html>no soy una imagen</html>")), "JPG, PNG o WebP"},
		{"vacía", upload(nil), "vacía"},
		// DecodeConfig solo lee la cabecera: un archivo cortado después pasa y lo rechaza Cloudinary.
		{"cabecera dañada", upload(valid[:20]), "dañada"},
		{"declara demasiado", &CoverUpload{File: bytes.NewReader(valid), Size: maxCoverBytes + 1}, "más de 5 MB"},
		// El tamaño declarado puede mentir: se cuenta lo que de verdad llega.
		{"lee demasiado", &CoverUpload{File: bytes.NewReader(make([]byte, maxCoverBytes+1)), Size: 10}, "más de 5 MB"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			data, msg := readCover(tt.in)
			switch {
			case tt.wantErr == "" && msg != "":
				t.Fatalf("rechazada: %s", msg)
			case tt.wantErr == "" && len(data) == 0:
				t.Fatal("aceptada pero sin datos")
			case tt.wantErr != "" && !strings.Contains(msg, tt.wantErr):
				t.Fatalf("mensaje %q, quiero que contenga %q", msg, tt.wantErr)
			}
		})
	}
}

// fakeCovers es un CoverStore en memoria para los tests.
type fakeCovers struct {
	mu       sync.Mutex
	n        int
	stored   map[string]bool
	deleted  []string
	failNext bool // la próxima subida falla, como si Cloudinary no respondiera
}

func newFakeCovers() *fakeCovers { return &fakeCovers{stored: map[string]bool{}} }

func (f *fakeCovers) Upload(_ context.Context, dir string, data []byte, _, _ int) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.failNext {
		f.failNext = false
		return "", fmt.Errorf("Cloudinary no responde")
	}
	f.n++
	url := fmt.Sprintf("https://res.cloudinary.com/test/image/upload/%s/%d", dir, f.n)
	f.stored[url] = true
	return url, nil
}

func (f *fakeCovers) Delete(_ context.Context, url string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.stored, url)
	f.deleted = append(f.deleted, url)
	return nil
}

// live son las imágenes subidas que no se han borrado.
func (f *fakeCovers) live() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	var urls []string
	for u := range f.stored {
		urls = append(urls, u)
	}
	return urls
}

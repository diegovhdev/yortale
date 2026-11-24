package cloudinary

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/color"
	"image/jpeg"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"
)

// TestIntegrationUploadDelete sube una imagen de verdad a la carpeta "test" y la borra. Solo
// corre con CLOUDINARY_TEST_URL (puede ser la misma cuenta que CLOUDINARY_URL).
func TestIntegrationUploadDelete(t *testing.T) {
	rawURL := os.Getenv("CLOUDINARY_TEST_URL")
	if rawURL == "" {
		t.Skip("sin CLOUDINARY_TEST_URL")
	}
	c, err := New(rawURL, "test")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()

	data := jpegWithExif(t, 1600, 2400, "UBICACION-SECRETA")
	imageURL, err := c.Upload(ctx, "covers", data, 1200, 1800)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("subida: %s", imageURL)
	defer func() {
		if err := c.Delete(ctx, imageURL); err != nil {
			t.Errorf("Delete: %v", err)
		}
		// Borrar dos veces no es un error.
		if err := c.Delete(ctx, imageURL); err != nil {
			t.Errorf("segundo Delete: %v", err)
		}
	}()

	// El original guardado ya viene reducido y sin metadatos. Con Strict transformations no se
	// puede descargar sin transformar, así que se consulta con la Admin API.
	info := resource(t, c, imageURL)
	if info.Width != 1200 || info.Height != 1800 {
		t.Errorf("original guardado de %d×%d, quiero 1200×1800", info.Width, info.Height)
	}
	if bytes.Contains(info.Metadata, []byte("UBICACION-SECRETA")) {
		t.Errorf("el original guardado conserva los metadatos EXIF: %s", info.Metadata)
	}

	// Las variantes con nombre responden (con Strict transformations deben estar permitidas).
	for _, named := range []string{"cover_sm", "cover_lg"} {
		fetch(t, Variant(imageURL, named))
	}
}

type resourceInfo struct {
	Width    int             `json:"width"`
	Height   int             `json:"height"`
	Metadata json.RawMessage `json:"image_metadata"`
}

func resource(t *testing.T, c *Client, imageURL string) resourceInfo {
	t.Helper()
	publicID := strings.TrimPrefix(imageURL, c.deliveryURL(""))
	req, _ := http.NewRequest(http.MethodGet, apiBase+c.cloud+"/resources/image/upload/"+publicID+"?image_metadata=true", nil)
	req.SetBasicAuth(c.key, c.secret)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var info resourceInfo
	if err := json.NewDecoder(resp.Body).Decode(&info); err != nil {
		t.Fatal(err)
	}
	return info
}

func fetch(t *testing.T, u string) []byte {
	t.Helper()
	req, _ := http.NewRequest(http.MethodGet, u, nil)
	req.Header.Set("Accept", "image/avif,image/webp,*/*")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET %s: %d %s", u, resp.StatusCode, resp.Header.Get("X-Cld-Error"))
	}
	return body
}

// jpegWithExif es un JPEG con un segmento APP1 Exif que contiene marker, como el que deja una
// cámara con la ubicación.
func jpegWithExif(t *testing.T, w, h int, marker string) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, color.RGBA{uint8(x), uint8(y), 128, 255})
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, nil); err != nil {
		t.Fatal(err)
	}
	payload := append([]byte("Exif\x00\x00II*\x00\x08\x00\x00\x00"), marker...)
	n := len(payload) + 2
	app1 := append([]byte{0xFF, 0xE1, byte(n >> 8), byte(n)}, payload...)
	raw := buf.Bytes()
	return append(append(append([]byte{}, raw[:2]...), app1...), raw[2:]...)
}

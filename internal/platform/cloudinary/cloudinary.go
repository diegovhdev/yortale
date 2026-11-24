// Package cloudinary sube y borra imágenes en Cloudinary y construye las URLs de sus tamaños.
//
// Usa la API REST directamente (subida firmada y destroy) en lugar del SDK oficial, porque solo
// hacen falta esas dos llamadas. Las imágenes se guardan con una URL sin versión ni extensión
// (https://res.cloudinary.com/<cloud>/image/upload/<public_id>), y Variant inserta delante del
// public_id la transformación con nombre que se quiere servir.
package cloudinary

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	apiBase      = "https://api.cloudinary.com/v1_1/"
	deliveryBase = "https://res.cloudinary.com/"
	uploadPath   = "/image/upload/"
)

// Client sube y borra imágenes de una cuenta. Es seguro usarlo desde varias goroutines.
type Client struct {
	cloud  string
	key    string
	secret string
	folder string // prefijo de todos los public_id, para separar desarrollo y producción
	http   *http.Client
	now    func() time.Time
}

// New lee las credenciales de CLOUDINARY_URL (cloudinary://<api_key>:<api_secret>@<cloud_name>).
// folder, si no está vacío, se antepone a cada public_id (por ejemplo "dev" o "prod").
func New(rawURL, folder string) (*Client, error) {
	u, err := url.Parse(rawURL)
	if err != nil || u.Scheme != "cloudinary" || u.Host == "" || u.User == nil {
		return nil, errors.New("CLOUDINARY_URL no tiene el formato cloudinary://<api_key>:<api_secret>@<cloud_name>")
	}
	secret, _ := u.User.Password()
	if u.User.Username() == "" || secret == "" {
		return nil, errors.New("a CLOUDINARY_URL le falta el api_key o el api_secret")
	}
	return &Client{
		cloud:  u.Host,
		key:    u.User.Username(),
		secret: secret,
		folder: strings.Trim(folder, "/"),
		http:   &http.Client{Timeout: 60 * time.Second},
		now:    time.Now,
	}, nil
}

// Upload sube una imagen a dir (por ejemplo "covers") con un nombre aleatorio y devuelve su URL.
// Si la imagen pasa de maxWidth×maxHeight, Cloudinary la reduce antes de guardarla (sin
// recortarla); al volver a codificarla se pierden también los metadatos, como la ubicación GPS.
func (c *Client) Upload(ctx context.Context, dir string, data []byte, maxWidth, maxHeight int) (string, error) {
	name, err := randomName()
	if err != nil {
		return "", err
	}
	publicID := path.Join(c.folder, dir, name)
	params := map[string]string{
		"public_id":      publicID,
		"transformation": fmt.Sprintf("c_limit,w_%d,h_%d", maxWidth, maxHeight),
	}
	var res struct {
		PublicID string `json:"public_id"`
	}
	if err := c.call(ctx, "upload", params, data, &res); err != nil {
		return "", fmt.Errorf("subir imagen: %w", err)
	}
	return c.deliveryURL(res.PublicID), nil
}

// Delete borra la imagen de esa URL y la quita de la caché de la CDN. Borrar una que ya no
// existe no es un error.
func (c *Client) Delete(ctx context.Context, imageURL string) error {
	publicID, ok := strings.CutPrefix(imageURL, c.deliveryURL(""))
	if !ok || publicID == "" {
		return fmt.Errorf("borrar imagen: %q no es una imagen de esta cuenta", imageURL)
	}
	params := map[string]string{"public_id": publicID, "invalidate": "true"}
	var res struct {
		Result string `json:"result"`
	}
	if err := c.call(ctx, "destroy", params, nil, &res); err != nil {
		return fmt.Errorf("borrar imagen: %w", err)
	}
	if res.Result != "ok" && res.Result != "not found" {
		return fmt.Errorf("borrar imagen: Cloudinary respondió %q", res.Result)
	}
	return nil
}

// Variant es la URL de la imagen con la transformación con nombre t_<named> y el formato que
// mejor acepte cada navegador (f_auto). Con Strict transformations activado, la combinación
// f_auto/t_<named> debe estar marcada como permitida en la cuenta. Una URL que no es de
// Cloudinary se devuelve tal cual.
func Variant(imageURL, named string) string {
	before, after, ok := strings.Cut(imageURL, uploadPath)
	if !ok || !strings.HasPrefix(imageURL, deliveryBase) {
		return imageURL
	}
	return before + uploadPath + "f_auto/t_" + named + "/" + after
}

func (c *Client) deliveryURL(publicID string) string {
	return deliveryBase + c.cloud + uploadPath + publicID
}

// call hace una petición firmada a la API de imágenes (upload o destroy) y decodifica la
// respuesta en out. file, si no es nil, se envía como el campo "file".
func (c *Client) call(ctx context.Context, action string, params map[string]string, file []byte, out any) error {
	params["timestamp"] = strconv.FormatInt(c.now().Unix(), 10)
	params["signature"] = sign(params, c.secret)
	params["api_key"] = c.key

	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	for k, v := range params {
		if err := mw.WriteField(k, v); err != nil {
			return err
		}
	}
	if file != nil {
		fw, err := mw.CreateFormFile("file", "image")
		if err != nil {
			return err
		}
		if _, err := fw.Write(file); err != nil {
			return err
		}
	}
	if err := mw.Close(); err != nil {
		return err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, apiBase+c.cloud+"/image/"+action, &body)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", mw.FormDataContentType())
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode != http.StatusOK {
		var apiErr struct {
			Error struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		if json.Unmarshal(raw, &apiErr) == nil && apiErr.Error.Message != "" {
			return fmt.Errorf("Cloudinary respondió %d: %s", resp.StatusCode, apiErr.Error.Message)
		}
		return fmt.Errorf("Cloudinary respondió %d", resp.StatusCode)
	}
	return json.Unmarshal(raw, out)
}

// sign calcula la firma de Cloudinary: los parámetros ordenados por nombre como k=v unidos con
// &, seguidos del api_secret, en SHA-1. api_key, file, cloud_name y resource_type no se firman.
func sign(params map[string]string, secret string) string {
	keys := make([]string, 0, len(params))
	for k := range params {
		switch k {
		case "api_key", "file", "cloud_name", "resource_type", "signature":
			continue
		}
		keys = append(keys, k)
	}
	slices.Sort(keys)
	parts := make([]string, len(keys))
	for i, k := range keys {
		parts[i] = k + "=" + params[k]
	}
	sum := sha1.Sum([]byte(strings.Join(parts, "&") + secret))
	return hex.EncodeToString(sum[:])
}

// randomName son 12 bytes aleatorios en hexadecimal: nombres imposibles de adivinar, y uno
// nuevo en cada subida, así que la CDN nunca sirve una portada vieja con la URL de una nueva.
func randomName() (string, error) {
	b := make([]byte, 12)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

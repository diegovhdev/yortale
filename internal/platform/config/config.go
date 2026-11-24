// Package config lee la configuración de la aplicación desde variables de entorno.
package config

import (
	"errors"
	"os"
)

type Config struct {
	Port        string // puerto HTTP, por ejemplo "8080"
	DatabaseURL string // cadena de conexión de Neon/PostgreSQL
	Env         string // "development" o "production"
	// CloudinaryURL son las credenciales de Cloudinary para las portadas
	// (cloudinary://<api_key>:<api_secret>@<cloud_name>). Sin ella no se pueden subir imágenes.
	CloudinaryURL string
	// CloudinaryFolder se antepone a las imágenes subidas, para separar desarrollo y producción
	// en la misma cuenta. Opcional.
	CloudinaryFolder string
}

// SecureCookies indica si las cookies deben marcarse como Secure (solo HTTPS).
// En producción siempre debe ser true.
func (c Config) SecureCookies() bool {
	return c.Env == "production"
}

func Load() (Config, error) {
	cfg := Config{
		Port:        getEnv("PORT", "8080"),
		DatabaseURL: os.Getenv("DATABASE_URL"),
		Env:         getEnv("APP_ENV", "development"),

		CloudinaryURL:    os.Getenv("CLOUDINARY_URL"),
		CloudinaryFolder: os.Getenv("CLOUDINARY_FOLDER"),
	}
	if cfg.DatabaseURL == "" {
		return cfg, errors.New("falta la variable de entorno DATABASE_URL")
	}
	return cfg, nil
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

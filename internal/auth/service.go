// Package auth contiene todo lo relacionado con cuentas y sesiones: registro, inicio de sesión,
// cookies, y las consultas SQL de las tablas users y sessions.
package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"net/mail"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/diegovhdev/yortale/internal/platform/images"
)

// CurrentTermsVersion es la versión vigente de los términos de uso.
// Cuando cambies los términos, sube este valor (v2, v3...).
const CurrentTermsVersion = "v1"

const SessionTTL = 30 * 24 * time.Hour

var (
	ErrInvalidCredentials = errors.New("credenciales inválidas")
	ErrNoSession          = errors.New("sesión inválida o expirada")

	// ErrSuspended lo devuelve Authenticate si la contraseña es correcta pero la cuenta está
	// suspendida. Viene envuelto en SuspendedError, que dice hasta cuándo y por qué.
	ErrSuspended = errors.New("cuenta suspendida")

	// Debe coincidir con el CHECK de la columna users.username.
	usernamePattern = regexp.MustCompile(`^[A-Za-z0-9_]{3,30}$`)
)

const (
	// maxBioRunes debe coincidir con el CHECK (char_length(bio) <= 1000) de users.bio.
	maxBioRunes = 1000
	// display_name no tiene CHECK en la base de datos; este límite es la única validación.
	maxDisplayNameRunes = 50
)

// SuspendedError es el error de iniciar sesión con una cuenta suspendida.
// errors.Is(err, ErrSuspended) lo reconoce.
type SuspendedError struct{ User User }

func (e SuspendedError) Error() string { return ErrSuspended.Error() }
func (e SuspendedError) Unwrap() error { return ErrSuspended }

// ValidationErrors asocia el nombre de cada campo del formulario con su mensaje de error.
type ValidationErrors map[string]string

func (v ValidationErrors) Error() string { return "datos de formulario inválidos" }

type userStore interface {
	Create(ctx context.Context, p CreateUserParams) (User, error)
	GetWithPasswordByLogin(ctx context.Context, login string) (User, string, error)
	GetByUsername(ctx context.Context, username string) (User, error)
	UpdateProfile(ctx context.Context, id int64, p ProfileParams) (User, error)
	UpdateUsername(ctx context.Context, id int64, username string) (User, error)
	PasswordHash(ctx context.Context, id int64) (string, error)
	UpdatePassword(ctx context.Context, id int64, hash string) error
	SetAvatar(ctx context.Context, id int64, avatarURL string) (old string, err error)
}

type sessionStore interface {
	Create(ctx context.Context, tokenHash string, userID int64, expiresAt time.Time) error
	GetUser(ctx context.Context, tokenHash string) (User, error)
	Delete(ctx context.Context, tokenHash string) error
	DeleteOthers(ctx context.Context, userID int64, keepHash string) error
	DeleteExpired(ctx context.Context) (int64, error)
}

type Service struct {
	users    userStore
	sessions sessionStore
	avatars  AvatarStore // nil si no hay servicio de imágenes configurado
	// Hash de una contraseña falsa. Se usa cuando el usuario no existe para que
	// el login tarde lo mismo y no revele qué correos están registrados.
	dummyHash string
}

// NewService crea el servicio. avatars puede ser nil: entonces no se pueden subir fotos de
// perfil y todos los usuarios tienen el avatar generado.
func NewService(users userStore, sessions sessionStore, avatars AvatarStore) *Service {
	return &Service{users: users, sessions: sessions, avatars: avatars,
		dummyHash: HashPassword("contraseña-que-nadie-usa")}
}

// AvatarsEnabled dice si se pueden subir fotos de perfil.
func (s *Service) AvatarsEnabled() bool { return s.avatars != nil }

type RegisterInput struct {
	Username        string
	Email           string
	Password        string
	PasswordConfirm string
	AcceptTerms     bool
}

// Register valida los datos, crea el usuario y lo devuelve.
// Si hay problemas con los datos devuelve ValidationErrors.
func (s *Service) Register(ctx context.Context, in RegisterInput) (User, error) {
	in.Username = strings.TrimSpace(in.Username)
	in.Email = strings.ToLower(strings.TrimSpace(in.Email))

	errs := ValidationErrors{}
	if !usernamePattern.MatchString(in.Username) {
		errs["username"] = usernameRules
	}
	if addr, err := mail.ParseAddress(in.Email); err != nil || addr.Address != in.Email {
		errs["email"] = "Escribe un correo válido."
	}
	if msg := checkPassword(in.Password); msg != "" {
		errs["password"] = msg
	}
	if in.Password != in.PasswordConfirm {
		errs["password_confirm"] = "Las contraseñas no coinciden."
	}
	if !in.AcceptTerms {
		errs["accept_terms"] = "Debes aceptar los términos de uso y la política de privacidad."
	}
	if len(errs) > 0 {
		return User{}, errs
	}

	user, err := s.users.Create(ctx, CreateUserParams{
		Username:     in.Username,
		Email:        in.Email,
		PasswordHash: HashPassword(in.Password),
		TermsVersion: CurrentTermsVersion,
	})
	switch {
	case errors.Is(err, ErrUsernameTaken):
		return User{}, ValidationErrors{"username": "Ese nombre de usuario ya está en uso."}
	case errors.Is(err, ErrEmailTaken):
		return User{}, ValidationErrors{"email": "Ya existe una cuenta con ese correo."}
	case err != nil:
		return User{}, err
	}
	return user, nil
}

const usernameRules = "Usa entre 3 y 30 caracteres: letras, números o guion bajo."

// checkPassword devuelve el problema de una contraseña nueva, o "" si sirve.
func checkPassword(p string) string {
	switch n := utf8.RuneCountInString(p); {
	case n < 8:
		return "La contraseña debe tener al menos 8 caracteres."
	case n > 128:
		return "La contraseña no puede tener más de 128 caracteres."
	}
	return ""
}

// Authenticate comprueba usuario/correo y contraseña.
// Siempre devuelve el mismo error para no revelar si la cuenta existe.
func (s *Service) Authenticate(ctx context.Context, login, password string) (User, error) {
	login = strings.TrimSpace(login)
	if login == "" || password == "" {
		return User{}, ErrInvalidCredentials
	}

	user, hash, err := s.users.GetWithPasswordByLogin(ctx, login)
	if errors.Is(err, ErrNotFound) {
		_, _ = VerifyPassword(password, s.dummyHash) // igualar el tiempo de respuesta
		return User{}, ErrInvalidCredentials
	}
	if err != nil {
		return User{}, err
	}

	ok, err := VerifyPassword(password, hash)
	if err != nil {
		return User{}, fmt.Errorf("verificar contraseña: %w", err)
	}
	if !ok {
		return User{}, ErrInvalidCredentials
	}
	// Se comprueba después de la contraseña: si no, se revelaría qué cuentas están suspendidas.
	if user.Suspended {
		return User{}, SuspendedError{User: user}
	}
	return user, nil
}

// ---------- Perfil ----------

// UserByUsername devuelve el usuario con ese username (sin distinguir mayúsculas), o ErrNotFound.
func (s *Service) UserByUsername(ctx context.Context, username string) (User, error) {
	return s.users.GetByUsername(ctx, username)
}

// ProfileInput son los valores del formulario de perfil, tal como llegan.
type ProfileInput struct {
	DisplayName string
	Bio         string
}

// UpdateProfile valida y guarda el nombre para mostrar y la descripción del usuario.
// Devuelve ValidationErrors si hay errores.
func (s *Service) UpdateProfile(ctx context.Context, userID int64, in ProfileInput) (User, error) {
	p := ProfileParams{
		DisplayName: strings.Join(strings.Fields(in.DisplayName), " "), // sin saltos ni espacios repetidos
		Bio:         strings.TrimSpace(strings.ReplaceAll(in.Bio, "\r\n", "\n")),
	}
	errs := ValidationErrors{}
	if utf8.RuneCountInString(p.DisplayName) > maxDisplayNameRunes {
		errs["display_name"] = fmt.Sprintf("El nombre no puede tener más de %d caracteres.", maxDisplayNameRunes)
	}
	if utf8.RuneCountInString(p.Bio) > maxBioRunes {
		errs["bio"] = fmt.Sprintf("La descripción no puede tener más de %d caracteres.", maxBioRunes)
	}
	if len(errs) > 0 {
		return User{}, errs
	}
	return s.users.UpdateProfile(ctx, userID, p)
}

// ---------- Foto de perfil ----------

// UpdateAvatar comprueba la foto elegida, la sube y la guarda como foto de perfil del usuario,
// y borra la que tenía. Devuelve ValidationErrors si la imagen no sirve o no se pudo subir.
func (s *Service) UpdateAvatar(ctx context.Context, userID int64, up *AvatarUpload) error {
	if s.avatars == nil {
		return ValidationErrors{avatarField: "Ahora mismo no se pueden subir fotos de perfil."}
	}
	if up == nil {
		return ValidationErrors{avatarField: "Elige una imagen."}
	}
	data, msg := images.Read(up.File, up.Size, avatarLimits)
	if msg != "" {
		return ValidationErrors{avatarField: msg}
	}
	url, err := s.avatars.Upload(ctx, avatarDir, data, storedAvatarSize, storedAvatarSize)
	if err != nil {
		slog.Error("subir foto de perfil", "err", err, "user_id", userID)
		return ValidationErrors{avatarField: "No pudimos subir la foto. Inténtalo de nuevo en un momento."}
	}
	old, err := s.users.SetAvatar(ctx, userID, url)
	if err != nil {
		s.deleteAvatar(ctx, url) // no se guardó: que no quede huérfana
		return err
	}
	s.deleteAvatar(ctx, old)
	return nil
}

// RemoveAvatar quita la foto de perfil del usuario (vuelve al avatar generado) y la borra.
func (s *Service) RemoveAvatar(ctx context.Context, userID int64) error {
	old, err := s.users.SetAvatar(ctx, userID, "")
	if err != nil {
		return err
	}
	s.deleteAvatar(ctx, old)
	return nil
}

// deleteAvatar borra una foto que ya no se usa. Si falla solo se registra: el perfil ya está
// guardado, y una imagen de más en el servicio no estropea nada.
func (s *Service) deleteAvatar(ctx context.Context, url string) {
	if url == "" || s.avatars == nil {
		return
	}
	if err := s.avatars.Delete(ctx, url); err != nil {
		slog.Error("borrar foto de perfil", "err", err, "url", url)
	}
}

// ---------- Cuenta ----------

// ChangeUsername cambia el nombre de usuario. Devuelve ValidationErrors si no es válido o ya
// lo usa otra cuenta. Escribir el mismo no cambia nada.
func (s *Service) ChangeUsername(ctx context.Context, user User, username string) (User, error) {
	username = strings.TrimSpace(username)
	if !usernamePattern.MatchString(username) {
		return User{}, ValidationErrors{"username": usernameRules}
	}
	if username == user.Username {
		return user, nil
	}
	updated, err := s.users.UpdateUsername(ctx, user.ID, username)
	if errors.Is(err, ErrUsernameTaken) {
		return User{}, ValidationErrors{"username": "Ese nombre de usuario ya está en uso."}
	}
	return updated, err
}

// PasswordInput son los campos del formulario para cambiar la contraseña.
type PasswordInput struct {
	Current string
	New     string
	Confirm string
}

// ChangePassword cambia la contraseña si la actual es correcta, y cierra las demás sesiones del
// usuario (todas menos la del token de quien la cambia). Devuelve ValidationErrors si hay errores.
func (s *Service) ChangePassword(ctx context.Context, userID int64, sessionToken string, in PasswordInput) error {
	errs := ValidationErrors{}
	if in.Current == "" {
		errs["current_password"] = "Escribe tu contraseña actual."
	}
	if msg := checkPassword(in.New); msg != "" {
		errs["new_password"] = msg
	} else if in.New == in.Current {
		errs["new_password"] = "La contraseña nueva debe ser distinta de la actual."
	}
	if in.New != in.Confirm {
		errs["new_password_confirm"] = "Las contraseñas no coinciden."
	}
	if len(errs) > 0 {
		return errs
	}

	hash, err := s.users.PasswordHash(ctx, userID)
	if err != nil {
		return err
	}
	ok, err := VerifyPassword(in.Current, hash)
	if err != nil {
		return fmt.Errorf("verificar contraseña: %w", err)
	}
	if !ok {
		return ValidationErrors{"current_password": "La contraseña actual no es correcta."}
	}
	if err := s.users.UpdatePassword(ctx, userID, HashPassword(in.New)); err != nil {
		return err
	}
	// La contraseña ya cambió: si esto falla, las otras sesiones caducarán solas.
	if err := s.sessions.DeleteOthers(ctx, userID, hashToken(sessionToken)); err != nil {
		slog.Error("cerrar las otras sesiones", "err", err, "user_id", userID)
	}
	return nil
}

// ---------- Sesiones ----------

// StartSession crea una sesión y devuelve el token que irá en la cookie.
func (s *Service) StartSession(ctx context.Context, userID int64) (string, time.Time, error) {
	token := rand.Text() // al menos 128 bits aleatorios, en base32
	expires := time.Now().Add(SessionTTL)

	if err := s.sessions.Create(ctx, hashToken(token), userID, expires); err != nil {
		return "", time.Time{}, err
	}
	return token, expires, nil
}

// UserFromSession devuelve el usuario dueño del token, o ErrNoSession.
func (s *Service) UserFromSession(ctx context.Context, token string) (User, error) {
	user, err := s.sessions.GetUser(ctx, hashToken(token))
	if errors.Is(err, ErrNotFound) {
		return User{}, ErrNoSession
	}
	return user, err
}

func (s *Service) EndSession(ctx context.Context, token string) error {
	return s.sessions.Delete(ctx, hashToken(token))
}

func (s *Service) CleanupExpiredSessions(ctx context.Context) (int64, error) {
	return s.sessions.DeleteExpired(ctx)
}

func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

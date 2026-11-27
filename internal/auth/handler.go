package auth

import (
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/diegovhdev/yortale/internal/platform/httpx"
)

type Handler struct {
	auth          *Service
	secureCookies bool
}

func NewHandler(auth *Service, secureCookies bool) *Handler {
	return &Handler{auth: auth, secureCookies: secureCookies}
}

const genericError = "Algo salió mal. Inténtalo de nuevo en un momento."

// ---------- Registro ----------

// GET /register
func (h *Handler) ShowRegister(w http.ResponseWriter, r *http.Request) {
	if CurrentUser(r.Context()) != nil {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	httpx.Render(w, r, http.StatusOK, RegisterPage(RegisterForm{}))
}

// POST /register
func (h *Handler) Register(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Formulario inválido", http.StatusBadRequest)
		return
	}
	// Los valores escritos se devuelven al formulario si hay errores (excepto contraseñas).
	form := RegisterForm{
		Username:    r.PostFormValue("username"),
		Email:       r.PostFormValue("email"),
		AcceptTerms: r.PostFormValue("accept_terms") == "on",
	}

	user, err := h.auth.Register(r.Context(), RegisterInput{
		Username:        form.Username,
		Email:           form.Email,
		Password:        r.PostFormValue("password"),
		PasswordConfirm: r.PostFormValue("password_confirm"),
		AcceptTerms:     form.AcceptTerms,
	})

	var verrs ValidationErrors
	switch {
	case errors.As(err, &verrs):
		form.Errors = verrs
		h.renderRegister(w, r, http.StatusUnprocessableEntity, form)
		return
	case err != nil:
		slog.Error("registrar usuario", "err", err)
		form.General = genericError
		h.renderRegister(w, r, http.StatusInternalServerError, form)
		return
	}

	// Cuenta creada: se inicia sesión de inmediato.
	if err := h.startSession(w, r, user.ID); err != nil {
		slog.Error("iniciar sesión tras registro", "err", err)
		httpx.Redirect(w, r, "/login")
		return
	}
	httpx.Redirect(w, r, "/")
}

// Con htmx se devuelve solo el formulario; sin JavaScript, la página completa.
func (h *Handler) renderRegister(w http.ResponseWriter, r *http.Request, status int, form RegisterForm) {
	if httpx.IsHTMX(r) {
		httpx.Render(w, r, status, RegisterFormFragment(form))
		return
	}
	httpx.Render(w, r, status, RegisterPage(form))
}

// ---------- Inicio de sesión ----------

// GET /login
func (h *Handler) ShowLogin(w http.ResponseWriter, r *http.Request) {
	next := SafeNext(r.URL.Query().Get("next"))
	if CurrentUser(r.Context()) != nil {
		http.Redirect(w, r, next, http.StatusSeeOther)
		return
	}
	httpx.Render(w, r, http.StatusOK, LoginPage(LoginForm{Next: next}))
}

// POST /login
func (h *Handler) Login(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Formulario inválido", http.StatusBadRequest)
		return
	}
	form := LoginForm{Login: r.PostFormValue("login"), Next: SafeNext(r.PostFormValue("next"))}

	user, err := h.auth.Authenticate(r.Context(), form.Login, r.PostFormValue("password"))
	var suspended SuspendedError
	switch {
	case errors.Is(err, ErrInvalidCredentials):
		form.General = "Usuario, correo o contraseña incorrectos."
		h.renderLogin(w, r, http.StatusUnprocessableEntity, form)
		return
	case errors.As(err, &suspended):
		form.General = "Tu cuenta está suspendida " + suspended.User.SuspensionText() + "."
		if suspended.User.SuspensionReason != "" {
			form.General += " Motivo: " + suspended.User.SuspensionReason
		}
		h.renderLogin(w, r, http.StatusForbidden, form)
		return
	case err != nil:
		slog.Error("autenticar", "err", err)
		form.General = genericError
		h.renderLogin(w, r, http.StatusInternalServerError, form)
		return
	}

	if err := h.startSession(w, r, user.ID); err != nil {
		slog.Error("crear sesión", "err", err)
		form.General = genericError
		h.renderLogin(w, r, http.StatusInternalServerError, form)
		return
	}
	httpx.Redirect(w, r, form.Next)
}

func (h *Handler) renderLogin(w http.ResponseWriter, r *http.Request, status int, form LoginForm) {
	if httpx.IsHTMX(r) {
		httpx.Render(w, r, status, LoginFormFragment(form))
		return
	}
	httpx.Render(w, r, status, LoginPage(form))
}

// ---------- Cerrar sesión ----------

// POST /logout
func (h *Handler) Logout(w http.ResponseWriter, r *http.Request) {
	if cookie, err := r.Cookie(SessionCookieName); err == nil && cookie.Value != "" {
		if err := h.auth.EndSession(r.Context(), cookie.Value); err != nil {
			slog.Error("cerrar sesión", "err", err)
		}
	}
	ClearSessionCookie(w, h.secureCookies)
	httpx.Redirect(w, r, "/login")
}

func (h *Handler) startSession(w http.ResponseWriter, r *http.Request, userID int64) error {
	token, expires, err := h.auth.StartSession(r.Context(), userID)
	if err != nil {
		return err
	}
	SetSessionCookie(w, token, expires, h.secureCookies)
	return nil
}

// ---------- Configuración ----------

// GET /settings — la configuración empieza por el perfil.
func (h *Handler) ShowSettings(w http.ResponseWriter, r *http.Request) {
	http.Redirect(w, r, "/settings/profile", http.StatusSeeOther)
}

func (h *Handler) avatarForm(u User) AvatarForm {
	return AvatarForm{User: u, Enabled: h.auth.AvatarsEnabled()}
}

// ---------- Perfil ----------

// GET /settings/profile
func (h *Handler) ShowProfileSettings(w http.ResponseWriter, r *http.Request) {
	user := CurrentUser(r.Context())
	avatar := h.avatarForm(*user)
	switch r.URL.Query().Get("saved") { // el aviso tras guardar, que llega en la redirección
	case "avatar":
		avatar.Notice = "Foto de perfil actualizada."
	case "avatar_removed":
		avatar.Notice = "Has quitado tu foto de perfil."
	}
	httpx.Render(w, r, http.StatusOK, ProfileSettingsPage(avatar, newProfileForm(*user)))
}

// POST /settings/profile
func (h *Handler) UpdateProfile(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Formulario inválido", http.StatusBadRequest)
		return
	}
	user := CurrentUser(r.Context())
	form := newProfileForm(*user)
	form.DisplayName = r.PostFormValue("display_name")
	form.Bio = r.PostFormValue("bio")

	updated, err := h.auth.UpdateProfile(r.Context(), user.ID, ProfileInput{DisplayName: form.DisplayName, Bio: form.Bio})
	var verrs ValidationErrors
	switch {
	case errors.As(err, &verrs):
		form.Errors = verrs
		h.renderProfile(w, r, http.StatusUnprocessableEntity, form)
		return
	case err != nil:
		slog.Error("actualizar perfil", "err", err, "user_id", user.ID)
		form.General = genericError
		h.renderProfile(w, r, http.StatusInternalServerError, form)
		return
	}
	httpx.Redirect(w, r, updated.ProfileURL())
}

func (h *Handler) renderProfile(w http.ResponseWriter, r *http.Request, status int, form ProfileForm) {
	if httpx.IsHTMX(r) {
		httpx.Render(w, r, status, ProfileFormFragment(form))
		return
	}
	httpx.Render(w, r, status, ProfileSettingsPage(h.avatarForm(*CurrentUser(r.Context())), form))
}

// avatarUploadTimeout es lo que puede tardar en llegar y responderse la foto de perfil: el
// ReadTimeout del servidor (15 s) cortaría una foto de unos MB subida con mala conexión.
const avatarUploadTimeout = 2 * time.Minute

// POST /settings/avatar
func (h *Handler) UpdateAvatar(w http.ResponseWriter, r *http.Request) {
	rc := http.NewResponseController(w)
	deadline := time.Now().Add(avatarUploadTimeout)
	_ = rc.SetReadDeadline(deadline) // si el servidor no lo permite, quedan los plazos generales
	_ = rc.SetWriteDeadline(deadline)

	r.Body = http.MaxBytesReader(w, r.Body, maxAvatarFormBytes)
	err := r.ParseMultipartForm(maxAvatarFormBytes)
	if r.MultipartForm != nil {
		defer func() { _ = r.MultipartForm.RemoveAll() }()
	}
	var tooBig *http.MaxBytesError
	switch {
	case errors.As(err, &tooBig):
		http.Error(w, "La foto de perfil puede pesar como mucho 5 MB.", http.StatusRequestEntityTooLarge)
		return
	case err != nil && !errors.Is(err, http.ErrNotMultipart):
		http.Error(w, "Formulario inválido", http.StatusBadRequest)
		return
	}

	var upload *AvatarUpload
	if file, header, err := r.FormFile(avatarField); err == nil {
		defer file.Close()
		upload = &AvatarUpload{File: file, Size: header.Size}
	}

	user := CurrentUser(r.Context())
	form := h.avatarForm(*user)
	err = h.auth.UpdateAvatar(r.Context(), user.ID, upload)
	var verrs ValidationErrors
	switch {
	case errors.As(err, &verrs):
		form.Error = verrs[avatarField]
		h.renderAvatar(w, r, http.StatusUnprocessableEntity, form)
		return
	case err != nil:
		slog.Error("actualizar foto de perfil", "err", err, "user_id", user.ID)
		form.General = genericError
		h.renderAvatar(w, r, http.StatusInternalServerError, form)
		return
	}
	httpx.Redirect(w, r, "/settings/profile?saved=avatar")
}

// POST /settings/avatar/delete
func (h *Handler) RemoveAvatar(w http.ResponseWriter, r *http.Request) {
	user := CurrentUser(r.Context())
	if err := h.auth.RemoveAvatar(r.Context(), user.ID); err != nil {
		slog.Error("quitar foto de perfil", "err", err, "user_id", user.ID)
		form := h.avatarForm(*user)
		form.General = genericError
		h.renderAvatar(w, r, http.StatusInternalServerError, form)
		return
	}
	httpx.Redirect(w, r, "/settings/profile?saved=avatar_removed")
}

func (h *Handler) renderAvatar(w http.ResponseWriter, r *http.Request, status int, form AvatarForm) {
	if httpx.IsHTMX(r) {
		httpx.Render(w, r, status, AvatarFormFragment(form))
		return
	}
	httpx.Render(w, r, status, ProfileSettingsPage(form, newProfileForm(form.User)))
}

// ---------- Cuenta ----------

// GET /settings/account
func (h *Handler) ShowAccountSettings(w http.ResponseWriter, r *http.Request) {
	user := CurrentUser(r.Context())
	username, password := newUsernameForm(*user), PasswordForm{}
	switch r.URL.Query().Get("saved") { // el aviso tras guardar, que llega en la redirección
	case "username":
		username.Notice = "Nombre de usuario cambiado. Tu perfil público está ahora en " + user.ProfileURL() + "."
	case "password":
		password.Notice = "Contraseña cambiada. Cerramos la sesión en tus otros dispositivos."
	}
	httpx.Render(w, r, http.StatusOK, AccountSettingsPage(username, password))
}

// POST /settings/username
func (h *Handler) ChangeUsername(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Formulario inválido", http.StatusBadRequest)
		return
	}
	user := CurrentUser(r.Context())
	form := newUsernameForm(*user)
	form.Username = r.PostFormValue("username")

	updated, err := h.auth.ChangeUsername(r.Context(), *user, form.Username)
	var verrs ValidationErrors
	switch {
	case errors.As(err, &verrs):
		form.Errors = verrs
		h.renderUsername(w, r, http.StatusUnprocessableEntity, form)
		return
	case err != nil:
		slog.Error("cambiar username", "err", err, "user_id", user.ID)
		form.General = genericError
		h.renderUsername(w, r, http.StatusInternalServerError, form)
		return
	}
	if updated.Username == user.Username { // escribió el mismo: no hay nada que avisar
		httpx.Redirect(w, r, "/settings/account")
		return
	}
	httpx.Redirect(w, r, "/settings/account?saved=username")
}

func (h *Handler) renderUsername(w http.ResponseWriter, r *http.Request, status int, form UsernameForm) {
	if httpx.IsHTMX(r) {
		httpx.Render(w, r, status, UsernameFormFragment(form))
		return
	}
	httpx.Render(w, r, status, AccountSettingsPage(form, PasswordForm{}))
}

// POST /settings/password
func (h *Handler) ChangePassword(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Formulario inválido", http.StatusBadRequest)
		return
	}
	user := CurrentUser(r.Context())
	var token string // RequireUser garantiza la cookie: el usuario vino de ella
	if cookie, err := r.Cookie(SessionCookieName); err == nil {
		token = cookie.Value
	}

	var form PasswordForm
	err := h.auth.ChangePassword(r.Context(), user.ID, token, PasswordInput{
		Current: r.PostFormValue("current_password"),
		New:     r.PostFormValue("new_password"),
		Confirm: r.PostFormValue("new_password_confirm"),
	})
	var verrs ValidationErrors
	switch {
	case errors.As(err, &verrs):
		form.Errors = verrs
		h.renderPassword(w, r, http.StatusUnprocessableEntity, form)
		return
	case err != nil:
		slog.Error("cambiar contraseña", "err", err, "user_id", user.ID)
		form.General = genericError
		h.renderPassword(w, r, http.StatusInternalServerError, form)
		return
	}
	httpx.Redirect(w, r, "/settings/account?saved=password")
}

func (h *Handler) renderPassword(w http.ResponseWriter, r *http.Request, status int, form PasswordForm) {
	if httpx.IsHTMX(r) {
		httpx.Render(w, r, status, PasswordFormFragment(form))
		return
	}
	httpx.Render(w, r, status, AccountSettingsPage(newUsernameForm(*CurrentUser(r.Context())), form))
}

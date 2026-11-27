package auth

// RegisterForm guarda lo que el usuario escribió y los errores, para volver a mostrar el formulario.
// Las contraseñas nunca se devuelven al navegador.
type RegisterForm struct {
	Username    string
	Email       string
	AcceptTerms bool
	Errors      map[string]string // error por campo, por ejemplo Errors["email"]
	General     string            // error que no pertenece a un campo concreto
}

// ProfileForm es el formulario para editar el perfil propio.
type ProfileForm struct {
	ProfileURL  string // perfil público, para enlazarlo desde la página
	DisplayName string
	Bio         string
	Errors      map[string]string
	General     string
}

func newProfileForm(u User) ProfileForm {
	f := ProfileForm{ProfileURL: u.ProfileURL(), Bio: u.Bio}
	if u.DisplayName != nil {
		f.DisplayName = *u.DisplayName
	}
	return f
}

type LoginForm struct {
	Login   string
	Next    string // ruta a la que volver tras iniciar sesión; siempre pasa por SafeNext
	General string
}

// AvatarForm es el formulario de la foto de perfil, en la página de configuración del perfil.
type AvatarForm struct {
	User    User   // para mostrar la foto actual
	Enabled bool   // hay servicio de imágenes: se pueden subir fotos
	Error   string // error del campo de archivo
	General string
	Notice  string // confirmación tras guardar
}

// HasAvatar dice si el usuario tiene una foto subida (y por tanto se puede quitar).
func (f AvatarForm) HasAvatar() bool { return f.User.AvatarURL != "" }

// UsernameForm es el formulario para cambiar el nombre de usuario.
type UsernameForm struct {
	Current  string // el username que tiene ahora
	Username string // lo que escribió
	Errors   map[string]string
	General  string
	Notice   string
}

func newUsernameForm(u User) UsernameForm {
	return UsernameForm{Current: u.Username, Username: u.Username}
}

// PasswordForm es el formulario para cambiar la contraseña. Las contraseñas nunca se devuelven.
type PasswordForm struct {
	Errors  map[string]string
	General string
	Notice  string
}

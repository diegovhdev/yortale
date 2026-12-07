// Package server conecta las rutas con sus handlers y aplica los middleware.
package server

import (
	"net/http"

	"github.com/diegovhdev/yortale/internal/auth"
	"github.com/diegovhdev/yortale/internal/comments"
	"github.com/diegovhdev/yortale/internal/follows"
	"github.com/diegovhdev/yortale/internal/home"
	"github.com/diegovhdev/yortale/internal/legal"
	"github.com/diegovhdev/yortale/internal/library"
	"github.com/diegovhdev/yortale/internal/moderation"
	"github.com/diegovhdev/yortale/internal/notifications"
	"github.com/diegovhdev/yortale/internal/platform/middleware"
	"github.com/diegovhdev/yortale/internal/stories"
	"github.com/diegovhdev/yortale/web"
)

type Deps struct {
	Auth          *auth.Service
	Stories       *stories.Service
	Comments      *comments.Service
	Library       *library.Service
	Follows       *follows.Service
	Notifications *notifications.Service
	Moderation    *moderation.Service
	SecureCookies bool
}

func NewRouter(d Deps) http.Handler {
	mux := http.NewServeMux()
	authHandler := auth.NewHandler(d.Auth, d.SecureCookies)
	commentHandler := comments.NewHandler(d.Comments)
	libraryHandler := library.NewHandler(d.Library)
	followHandler := follows.NewHandler(d.Follows)
	storyHandler := stories.NewHandler(d.Stories, commentHandler, libraryHandler, followHandler)
	homeHandler := home.NewHandler(d.Stories, d.Library)
	modHandler := moderation.NewHandler(d.Moderation)
	notifHandler := notifications.NewHandler(d.Notifications)

	// member envuelve las rutas que exigen sesión iniciada; staff, las del equipo de moderación,
	// y admin, las que solo pueden usar los administradores. El servicio de moderación vuelve
	// a comprobar los permisos sobre cada cuenta (un moderador no puede suspender a otro).
	member := func(h http.HandlerFunc) http.Handler { return auth.RequireUser(h) }
	staff := func(h http.HandlerFunc) http.Handler {
		return auth.RequireRole(auth.RoleModerator, auth.RoleAdmin)(h)
	}
	admin := func(h http.HandlerFunc) http.Handler { return auth.RequireRole(auth.RoleAdmin)(h) }

	mux.HandleFunc("GET /{$}", homeHandler.Home)

	mux.HandleFunc("GET /register", authHandler.ShowRegister)
	mux.HandleFunc("POST /register", authHandler.Register)
	mux.HandleFunc("GET /login", authHandler.ShowLogin)
	mux.HandleFunc("POST /login", authHandler.Login)
	mux.HandleFunc("POST /logout", authHandler.Logout)
	// Configuración de la cuenta: /settings lleva al perfil; la cuenta (username y contraseña)
	// va en su propia página.
	mux.Handle("GET /settings", member(authHandler.ShowSettings))
	mux.Handle("GET /settings/profile", member(authHandler.ShowProfileSettings))
	mux.Handle("POST /settings/profile", member(authHandler.UpdateProfile))
	mux.Handle("POST /settings/avatar", member(authHandler.UpdateAvatar))
	mux.Handle("POST /settings/avatar/delete", member(authHandler.RemoveAvatar))
	mux.Handle("GET /settings/account", member(authHandler.ShowAccountSettings))
	mux.Handle("POST /settings/username", member(authHandler.ChangeUsername))
	mux.Handle("POST /settings/password", member(authHandler.ChangePassword))
	mux.HandleFunc("GET /users/{username}", storyHandler.AuthorProfile)
	mux.HandleFunc("GET /users/{username}/favorites", libraryHandler.PublicFavorites)
	// Seguir a un usuario desde su perfil. «remove» y no «delete», como en la biblioteca.
	mux.Handle("POST /users/{username}/follow", member(followHandler.Follow))
	mux.Handle("POST /users/{username}/follow/remove", member(followHandler.Unfollow))

	// Historias. La URL canónica es /stories/{id}/{slug}; las rutas fijas como
	// /stories/{id}/edit tienen prioridad sobre {slug} porque son más específicas
	// (por eso Slugify nunca devuelve "edit" ni "delete").
	mux.HandleFunc("GET /stories", storyHandler.Explore)
	mux.Handle("GET /stories/new", member(storyHandler.New))
	mux.Handle("POST /stories", member(storyHandler.Create))
	mux.HandleFunc("GET /stories/{id}", storyHandler.RedirectToStory)
	mux.HandleFunc("GET /stories/{id}/{slug}", storyHandler.Show)
	mux.Handle("GET /stories/{id}/edit", member(storyHandler.Edit))
	mux.Handle("POST /stories/{id}/edit", member(storyHandler.Update))
	mux.Handle("GET /stories/{id}/delete", member(storyHandler.ConfirmDelete))
	mux.Handle("POST /stories/{id}/delete", member(storyHandler.Delete))
	mux.Handle("GET /my/stories", member(storyHandler.MyStories))

	// Biblioteca del lector: lo que sigue, sus favoritas y lo que leyó sin seguirlo. Añadir y
	// quitar van bajo la historia; no hay GET en esas rutas, así que no compiten con
	// /stories/{id}/{slug}. «remove» y no «delete», porque los formularios que acaban en
	// /delete se pintan como acción destructiva.
	// Notificaciones: abrir la página las marca como leídas. Las crean otras features (ver
	// notifications.Service); el número sin leer de la cabecera lo prepara notifHandler.Unread.
	mux.Handle("GET /notifications", member(notifHandler.Show))

	mux.Handle("GET /library", member(libraryHandler.Show))
	mux.Handle("GET /library/favorites", member(libraryHandler.ShowFavorites))
	mux.Handle("POST /library/favorites/visibility", member(libraryHandler.SetFavoritesVisibility))
	mux.Handle("GET /library/history", member(libraryHandler.ShowHistory))
	mux.Handle("POST /stories/{id}/library", member(libraryHandler.Add))
	mux.Handle("POST /stories/{id}/library/remove", member(libraryHandler.Remove))
	mux.Handle("POST /stories/{id}/favorite", member(libraryHandler.AddFavorite))
	mux.Handle("POST /stories/{id}/favorite/remove", member(libraryHandler.RemoveFavorite))

	// Tags. /tags/{slug} acepta cualquier forma del nombre y redirige a su slug.
	mux.HandleFunc("GET /tags/{slug}", storyHandler.ShowTag)
	mux.Handle("GET /api/tags", member(storyHandler.SuggestTags))

	// Capítulos. Se leen dentro de la URL de su historia; las acciones del autor
	// van bajo /chapters/{id} para no chocar con el patrón /stories/{id}/{slug}/...
	mux.HandleFunc("GET /stories/{id}/{slug}/chapters/{chapterID}", storyHandler.ReadChapter)
	mux.Handle("GET /stories/{id}/chapters/new", member(storyHandler.NewChapter))
	mux.Handle("POST /stories/{id}/chapters", member(storyHandler.CreateChapter))
	mux.Handle("GET /chapters/{id}/edit", member(storyHandler.EditChapter))
	mux.Handle("POST /chapters/{id}/edit", member(storyHandler.UpdateChapter))
	mux.Handle("GET /chapters/{id}/delete", member(storyHandler.ConfirmDeleteChapter))
	mux.Handle("POST /chapters/{id}/delete", member(storyHandler.DeleteChapter))
	mux.Handle("POST /chapters/{id}/move", member(storyHandler.MoveChapter))
	mux.Handle("POST /chapters/{id}/publish", member(storyHandler.PublishChapter))

	// Comentarios de los capítulos. Se muestran en la página de lectura (stories llama a
	// commentHandler.ChapterSection); estas rutas son para escribirlos, editarlos y borrarlos.
	mux.HandleFunc("GET /chapters/{id}/comments", commentHandler.Page)
	mux.HandleFunc("GET /chapters/{id}/comments/new", commentHandler.New)
	mux.Handle("POST /chapters/{id}/comments", member(commentHandler.Create))
	mux.HandleFunc("GET /comments/{id}", commentHandler.Show)
	mux.Handle("GET /comments/{id}/edit", member(commentHandler.Edit))
	mux.Handle("POST /comments/{id}/edit", member(commentHandler.Update))
	mux.Handle("GET /comments/{id}/delete", member(commentHandler.ConfirmDelete))
	mux.Handle("POST /comments/{id}/delete", member(commentHandler.Delete))

	// Reportes de los lectores. La historia y el capítulo van en la query (o en el formulario)
	// y no en la ruta, para no competir con /stories/{id}/{slug}.
	mux.Handle("GET /reports/new", member(modHandler.ShowReport))
	mux.Handle("POST /reports", member(modHandler.CreateReport))
	mux.Handle("GET /reports/sent", member(modHandler.ReportSent))

	// Panel de moderación.
	mux.Handle("GET /moderation", staff(modHandler.Queue))
	mux.Handle("POST /moderation/comments/{id}/delete", staff(modHandler.DeleteComment))
	mux.Handle("POST /moderation/comment-reports/{id}/dismiss", staff(modHandler.DismissCommentReport))
	mux.Handle("GET /moderation/log", staff(modHandler.Log))
	mux.Handle("GET /moderation/stories/{id}", staff(modHandler.ShowStory))
	mux.Handle("POST /moderation/stories/{id}/hide", staff(modHandler.HideStory))
	mux.Handle("POST /moderation/stories/{id}/cover/remove", staff(modHandler.RemoveCover))
	mux.Handle("POST /moderation/stories/{id}/unhide", staff(modHandler.UnhideStory))
	mux.Handle("POST /moderation/stories/{id}/dismiss", staff(modHandler.DismissReports))
	mux.Handle("GET /moderation/users/{username}", staff(modHandler.ShowUser))
	mux.Handle("POST /moderation/users/{username}/suspend", staff(modHandler.Suspend))
	mux.Handle("POST /moderation/users/{username}/unsuspend", staff(modHandler.Unsuspend))
	mux.Handle("POST /moderation/users/{username}/role", admin(modHandler.SetRole))

	// Administración. Los géneros y los idiomas son de stories: al cambiarlos, su caché se
	// vacía al momento.
	mux.Handle("GET /admin/genres", admin(storyHandler.AdminGenres))
	mux.Handle("POST /admin/genres", admin(storyHandler.CreateGenre))
	mux.Handle("GET /admin/genres/{id}/edit", admin(storyHandler.EditGenre))
	mux.Handle("POST /admin/genres/{id}/edit", admin(storyHandler.UpdateGenre))
	mux.Handle("GET /admin/languages", admin(storyHandler.Languages))
	mux.Handle("POST /admin/languages", admin(storyHandler.CreateLanguage))
	mux.Handle("GET /admin/languages/{code}/edit", admin(storyHandler.EditLanguage))
	mux.Handle("POST /admin/languages/{code}/edit", admin(storyHandler.UpdateLanguage))

	mux.HandleFunc("GET /terms", legal.Terms)
	mux.HandleFunc("GET /privacy", legal.Privacy)

	// Protección CSRF de la librería estándar: rechaza POST/PUT/PATCH/DELETE de otros sitios
	// según Sec-Fetch-Site u Origin. Junto con SameSite=Lax en la cookie, evita usar tokens.
	csrf := http.NewCrossOriginProtection()
	csrf.SetDenyHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "Petición de origen cruzado rechazada", http.StatusForbidden)
	}))

	// El orden importa: Logger envuelve todo, luego la protección CSRF, luego la sesión y luego
	// la columna lateral y el número de notificaciones, que necesitan saber quién es el usuario.
	var app http.Handler = mux
	app = notifHandler.Unread(app)
	app = homeHandler.Sidebar(app)
	app = auth.LoadUser(d.Auth, d.SecureCookies)(app)
	app = csrf.Handler(app)

	// Los archivos estáticos (css, js, incluidos en el binario con go:embed) van aparte para no
	// pasar por LoadUser: si no, cada archivo costaría una consulta de sesión a la base de datos.
	root := http.NewServeMux()
	root.Handle("GET /static/", http.StripPrefix("/static/", web.StaticHandler()))
	// Algunos clientes (navegadores antiguos, lectores RSS, iOS) piden los iconos en la raíz
	// sin mirar el <head>. Son los mismos archivos de web/static.
	root.Handle("GET /favicon.ico", http.StripPrefix("/", web.StaticHandler()))
	root.Handle("GET /apple-touch-icon.png", http.StripPrefix("/", web.StaticHandler()))
	root.Handle("/", app)
	return middleware.Logger(root)
}

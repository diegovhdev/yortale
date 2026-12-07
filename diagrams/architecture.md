# Diagrama de arquitectura

Este diagrama se basa en [`cmd/server/main.go`](../cmd/server/main.go), [`internal/server/routes.go`](../internal/server/routes.go)
y en los imports de cada paquete (`go list -f '{{.ImportPath}}: {{.Imports}}' ./internal/...`). Al añadir
una funcionalidad, un servicio externo o una dependencia entre funcionalidades, actualiza este archivo.

YorTale es un **monolito** en Go que renderiza HTML en el servidor (templ) y lo mejora en el navegador con
htmx y Alpine.js. No hay API JSON ni aplicación de página única: cada página funciona sin JavaScript.

## Vista general: componentes y servicios externos

```mermaid
flowchart LR
    subgraph frontend["Frontend"]
        subgraph cliente["Navegador"]
            html["HTML renderizado en el servidor"]
            htmx["htmx 4<br/>formularios y fragmentos"]
            alpine["Alpine.js 3<br/>componentes pequeños"]
        end

        subgraph vista["Servidor Go: presentación"]
            templ["Plantillas templ"]
            static["/static/<br/>css y js con go:embed"]
        end
    end

    subgraph backend["Backend"]
        subgraph logica["Servidor Go: lógica"]
            mux["net/http ServeMux<br/>+ middleware"]
            features["Features<br/>handler → service → repository"]
        end

        subgraph externos["Servicios externos"]
            neon[("PostgreSQL en Neon<br/>pgx/v5")]
            cdnApi["Cloudinary<br/>Upload API (REST)"]
            cdn["Cloudinary CDN<br/>cover_sm / cover_lg,<br/>avatar_sm / avatar_md / avatar_lg, f_auto"]
        end
    end

    %% Los dos enlaces invisibles van primero a propósito: fijan el orden de las columnas
    %% (navegador → presentación → lógica → servicios), porque features → templ → html
    %% apunta hacia la izquierda y, sin ellos, el frontend acaba debajo del backend.
    html ~~~ templ
    templ ~~~ mux
    html -- "GET / POST" --> mux
    htmx -- "hx-post / hx-get<br/>(HX-Request: true)" --> mux
    html -- "css, js" --> static
    mux --> features
    features --> templ
    templ -- "página completa o fragmento" --> html
    features -- "SQL" --> neon
    features -- "subir y borrar portadas<br/>y fotos de perfil" --> cdnApi
    html -- "portadas y fotos de perfil" --> cdn
    cdnApi -.-|"originales"| cdn

    style frontend fill:#8b5cf61a,stroke:#8b5cf6,stroke-width:2px,stroke-dasharray:6 4
    style backend fill:#f973161a,stroke:#f97316,stroke-width:2px,stroke-dasharray:6 4
```

Los dos fondos separan lo que acaba en el navegador (**frontend**) de la lógica y los datos (**backend**),
venga de donde venga. Los dos recuadros «Servidor Go» son **el mismo binario**: aparece partido porque
las plantillas y los estáticos solo producen lo que el navegador recibe, mientras que el router, los
handlers, los servicios y los repositorios deciden qué hacer y con qué datos.

Mermaid no deja que un recuadro cruce el borde de otro, así que la misma vista está también dibujada a
mano en [`architecture-overview.svg`](architecture-overview.svg), con el servidor Go como un solo
rectángulo atravesado por la línea entre frontend y backend. Ese SVG no se genera: si cambia este
diagrama, hay que editar sus coordenadas a mano.

![Arquitectura de YorTale: frontend y backend](architecture-overview.svg)

- **Navegador.** Recibe HTML ya renderizado. htmx envía los formularios y sustituye solo el fragmento que
  cambia; Alpine.js da interactividad local (selector de géneros y tags, vista previa de portada y de
  foto de perfil, reordenar capítulos, cerrar el menú de la cuenta). Sin JavaScript, los mismos formularios hacen un POST normal y una redirección 303.
- **Servidor Go.** Un único proceso con la librería estándar (`net/http`, sin framework). Los archivos
  estáticos van dentro del binario (`go:embed`) y se sirven fuera de la cadena de sesión.
- **PostgreSQL (Neon).** Única fuente de datos. La búsqueda usa `tsvector` y `pg_trgm` de PostgreSQL, sin
  motor de búsqueda aparte. El esquema está en [`db/schema.sql`](../db/schema.sql) y el modelo relacional en
  [`relational.md`](relational.md).
- **Cloudinary.** El servidor sube y borra las portadas y las fotos de perfil con su API REST. Las páginas
  enlazan directamente a la CDN de Cloudinary, que entrega cada tamaño en el formato que acepte el navegador;
  las imágenes no pasan por el servidor. Sin `CLOUDINARY_URL`, la aplicación funciona con portadas y avatares
  generados.

## Recorrido de una petición

```mermaid
flowchart TB
    req(["Petición HTTP"])
    logger["middleware.Logger<br/>registra método, ruta, estado y duración"]
    staticCheck{"¿/static/?"}
    staticH["web.StaticHandler<br/>archivos embebidos"]
    csrf["http.CrossOriginProtection<br/>rechaza POST de otros sitios"]
    load["auth.LoadUser<br/>cookie yortale_session → *auth.User en el contexto"]
    side["home.Sidebar y notifications.Unread<br/>guardan en el contexto cómo cargar la columna lateral<br/>y contar las notificaciones sin leer"]
    mux["ServeMux<br/>rutas de routes.go"]
    guard["auth.RequireUser / RequireRole<br/>(solo en rutas protegidas)"]
    handler["Handler de la feature<br/>lee el formulario, elige página o fragmento"]
    service["Service<br/>reglas de negocio, validación, permisos"]
    repo["Repository<br/>SQL con pgx"]
    db[("PostgreSQL")]
    render["httpx.Render<br/>templ → buffer → gzip"]
    redirect["httpx.Redirect<br/>303, o HX-Redirect con htmx"]
    resp(["Respuesta"])

    req --> logger --> staticCheck
    staticCheck -- "sí" --> staticH --> resp
    staticCheck -- "no" --> csrf --> load --> side --> mux --> guard --> handler
    handler --> service --> repo --> db
    handler -- "GET, o error de validación (422)" --> render --> resp
    handler -- "POST correcto" --> redirect --> resp
```

## Paquetes y dependencias

Organizado por **features**: cada paquete de `internal/` reúne el handler, el servicio, el repositorio y
las plantillas de una funcionalidad. `cmd/server/main.go` crea los repositorios, los servicios y el router
a mano (sin contenedor de dependencias), y `internal/server/routes.go` es el único sitio que conoce todas
las features.

```mermaid
flowchart TB
    main["cmd/server<br/>main.go: conecta todo"]
    server["internal/server<br/>routes.go"]

    subgraph feat["Features (internal/)"]
        home["home<br/>inicio y columna lateral"]
        legal["legal<br/>términos y privacidad"]
        library["library<br/>biblioteca del lector"]
        follows["follows<br/>seguir a autores"]
        notifications["notifications<br/>notificaciones"]
        comments["comments<br/>comentarios"]
        moderation["moderation<br/>reportes y moderación"]
        stories["stories<br/>historias, capítulos, tags,<br/>géneros, idiomas, perfiles"]
        auth["auth<br/>cuentas y sesiones"]
    end

    subgraph plat["Compartido sin lógica de negocio"]
        platform["internal/platform<br/>config, database, httpx,<br/>middleware, cloudinary, images"]
        web["web<br/>components (Layout, Sidebar, Field, Avatar, Pagination)<br/>y static"]
    end

    main --> server
    server --> home & legal & library & follows & notifications & comments & moderation & stories & auth

    home --> library & stories & auth
    library --> stories & auth
    comments --> stories & auth
    moderation --> comments & stories & auth
    legal --> auth
    follows --> auth
    notifications --> auth
    stories --> auth

    comments -. "implementa stories.CommentSection" .-> stories
    library -. "implementa stories.LibraryHooks" .-> stories
    follows -. "implementa stories.FollowHooks" .-> stories
    notifications -. "implementa los Notifier de<br/>stories, comments y follows" .-> stories & comments & follows
    auth -. "*auth.Service implementa<br/>el authorStore de stories" .-> stories

    feat --> platform & web
    web --> platform
```

- Las flechas continuas son imports. Van siempre hacia abajo: `auth` no importa ninguna feature, y
  `platform` no importa ninguna.
- Las flechas punteadas son **inversiones de dependencia**. `stories` necesita dibujar los comentarios y
  el botón de biblioteca bajo cada capítulo, pero no puede importar `comments` ni `library` (que ya lo
  importan a él): declara una interfaz pequeña y `main.go`/`routes.go` le pasan la implementación. Lo
  mismo con `follows`: no importa `stories`, pero el perfil público lo sirve `stories`, así que este
  pide el bloque de seguidores a través de `stories.FollowHooks` en lugar de importar `follows`.
- `notifications` no importa a quienes crean las notificaciones, ni ellos a él: `stories`, `comments` y
  `follows` declaran cada uno una interfaz `Notifier` con lo que avisan (publicar una historia, comentar,
  seguir) y `main.go` les pasa `*notifications.Service`. Las consultas de `notifications` leen las tablas
  de historias, capítulos, comentarios y usuarios para dibujar cada aviso. El número sin leer de la
  cabecera llega al `Layout` como la columna lateral: el middleware `notifications.Handler.Unread` guarda
  en el contexto una función que lo cuenta, y el `Layout` la llama a la vez que carga la columna. Del mismo
  modo, `stories` busca autores a través de una interfaz que cumple `*auth.Service`.
- `web/components` no puede importar `auth` (es `auth` quien lo importa), así que el `Layout` no conoce
  `auth.User`: `auth.LoadUser` guarda además en el contexto un `components.Viewer` (nombre, foto, si es del
  equipo de moderación) y el `Layout` lo lee para dibujar la pestaña de la cuenta.
- Por lo mismo, la columna lateral (la historia en curso de la biblioteca y las novedades) la prepara
  `home`, que importa `library` y `stories`: su middleware `home.Sidebar` guarda en el contexto una función
  que devuelve un `components.Sidebar` con datos ya listos para dibujar, y el `Layout` la llama solo si la
  página muestra la columna (no en fragmentos htmx, redirecciones ni páginas con `FocusLayout`).
- `moderation` escribe directamente las columnas de moderación de otras tablas (`stories.hidden_*`,
  `users.suspended_*`, `users.role`) para que el cambio y su registro en `moderation_actions` vayan en
  la misma transacción.
- Cuando el equipo borra un comentario ajeno en una historia que no es suya, se usa
  `comments.Repository.DeleteByModerator`, tanto desde el capítulo como desde la cola de moderación. En una transacción marca el comentario
  como borrado, resuelve sus reportes y guarda una copia del texto en `moderation_actions`.
- `moderation.Service` recibe el mismo cliente de Cloudinary que usa `stories` para retirar
  portadas. Bloquea la historia, verifica que la portada siga siendo la revisada, prepara el
  cambio y el historial y elimina la imagen antes de confirmar la transacción. La visibilidad
  y los reportes de la historia no cambian. La migración `002_cover_moderation.sql` habilita la acción.

## Capas dentro de una feature

```mermaid
flowchart LR
    handler["handler.go<br/>HTTP: formularios, estado,<br/>página o fragmento"]
    templ["*.templ + forms.go<br/>páginas y estado de formularios"]
    service["service.go<br/>reglas de negocio"]
    iface["interfaces pequeñas<br/>(store, storyFinder…)"]
    repo["*_repository.go<br/>único sitio con SQL"]
    errs["errors.go<br/>errores centinela"]

    handler --> service
    handler --> templ
    service --> iface
    repo -. "cumple" .-> iface
    repo --> errs
    service --> errs
```

El servicio depende de interfaces, no de los repositorios concretos, así que se puede probar con
implementaciones en memoria. Las pruebas de integración usan PostgreSQL real con un esquema temporal
(`internal/platform/dbtest`).

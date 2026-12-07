# Mapa del sitio

Este mapa se elaboró a partir de las rutas de [`internal/server/routes.go`](../internal/server/routes.go)
y de los enlaces de las plantillas `.templ`. Al añadir una página, actualiza este archivo.

Solo aparecen las páginas (rutas `GET`). Las acciones que cambian datos (`POST`: guardar, borrar,
ocultar, suspender…) se envían desde formularios de estas páginas y vuelven a alguna de ellas.

Leyenda de colores (quién puede entrar):

- **Público**: cualquiera, con o sin cuenta.
- **Con sesión**: hace falta iniciar sesión; si no, se redirige a `/login?next=…`.
- **Autor**: solo el autor de la historia (con sesión).
- **Moderación**: moderadores y administradores.
- **Administración**: solo administradores.

## Estructura

```mermaid
flowchart TD
    home["Inicio<br/>/"]

    subgraph cuenta["Cuenta"]
        register["Crear cuenta<br/>/register"]
        login["Iniciar sesión<br/>/login"]
        settings["Configuración: perfil y foto<br/>/settings/profile"]
        settingsAccount["Configuración: cuenta<br/>(usuario y contraseña)<br/>/settings/account"]
        notifications["Notificaciones<br/>/notifications"]
    end

    subgraph lectura["Lectura"]
        explore["Explorar historias<br/>/stories?q=…&genre=…&tags=…"]
        story["Historia<br/>/stories/{id}/{slug}"]
        chapter["Capítulo y comentarios<br/>/stories/{id}/{slug}/chapters/{id}"]
        tag["Tag<br/>/tags/{slug}"]
        author["Perfil del autor<br/>/users/{username}"]
        library["Mi biblioteca: siguiendo<br/>/library"]
        favorites["Mi biblioteca: favoritas<br/>/library/favorites"]
        history["Mi biblioteca: leídas recientemente<br/>/library/history"]
        publicFavorites["Favoritas de un usuario<br/>/users/{username}/favorites"]
    end

    subgraph comentarios["Comentarios (sin JS)"]
        commentEdit["Editar comentario<br/>/comments/{id}/edit"]
        commentDelete["Borrar comentario<br/>/comments/{id}/delete"]
    end

    subgraph escritura["Escritura"]
        myStories["Mis historias<br/>/my/stories"]
        newStory["Nueva historia<br/>/stories/new"]
        editStory["Editar historia<br/>/stories/{id}/edit"]
        deleteStory["Borrar historia<br/>/stories/{id}/delete"]
        newChapter["Nuevo capítulo<br/>/stories/{id}/chapters/new"]
        editChapter["Editar capítulo<br/>/chapters/{id}/edit"]
        deleteChapter["Borrar capítulo<br/>/chapters/{id}/delete"]
    end

    subgraph reportes["Reportes"]
        report["Reportar historia, capítulo o comentario<br/>/reports/new?story=…&chapter=…&comment=…"]
        reportSent["Reporte enviado<br/>/reports/sent"]
    end

    subgraph moderacion["Moderación"]
        queue["Cola de reportes<br/>/moderation"]
        modLog["Registro de moderación<br/>/moderation/log"]
        modStory["Moderar historia: ocultar o quitar portada<br/>/moderation/stories/{id}"]
        modUser["Moderar cuenta<br/>/moderation/users/{username}"]
    end

    subgraph administracion["Administración"]
        genres["Géneros<br/>/admin/genres"]
        editGenre["Editar género<br/>/admin/genres/{id}/edit"]
        languages["Idiomas<br/>/admin/languages"]
        editLanguage["Editar idioma<br/>/admin/languages/{code}/edit"]
    end

    subgraph legal["Legal"]
        terms["Términos de uso<br/>/terms"]
        privacy["Privacidad<br/>/privacy"]
    end

    home --> explore
    home --> library
    home -->|"actualizadas"| story
    home --> myStories
    home --> login
    home --> register
    home --> settings
    home --> queue
    settings <--> settingsAccount
    home -->|"menú de la cuenta"| notifications
    notifications -->|"comentario"| chapter
    notifications -->|"historia nueva"| story
    notifications -->|"quien la provocó"| author
    settings --> author
    author --> settings
    home -. pie de página .-> terms
    home -. pie de página .-> privacy

    explore --> story
    story --> chapter
    story --> tag
    story --> author
    chapter --> commentEdit
    story --> library
    chapter --> library
    library --> story
    library --> chapter
    library <--> favorites
    library <--> history
    favorites <--> history
    favorites --> story
    history --> chapter
    author --> publicFavorites
    publicFavorites --> story
    publicFavorites --> author
    chapter --> commentDelete

    myStories --> newStory
    myStories --> editStory
    myStories --> newChapter
    story --> editStory
    story --> deleteStory
    story --> newChapter
    story --> editChapter
    story --> deleteChapter
    chapter --> editChapter

    story --> report
    chapter --> report
    report --> reportSent

    queue --> modStory
    queue --> modLog
    modStory --> modUser
    author --> modUser
    story --> modStory
    chapter --> modStory
    queue --> genres
    queue --> languages
    modLog --> genres
    modLog --> languages
    genres --> editGenre
    genres <--> languages
    genres --> explore
    languages --> editLanguage

    classDef publico fill:#d9f2e3,stroke:#3c8c5a,color:#1b3d27
    classDef sesion fill:#dbe8fb,stroke:#3d6fb6,color:#1a2f52
    classDef autor fill:#fbe3d6,stroke:#c8643b,color:#4d2412
    classDef moderacion fill:#f3dcef,stroke:#9b4f8f,color:#3f1d3a
    classDef admin fill:#ece4f7,stroke:#6c4fa3,color:#2a1d45

    class home,register,login,explore,story,chapter,tag,author,terms,privacy,publicFavorites publico
    class settings,settingsAccount,notifications,library,favorites,history,myStories,newStory,report,reportSent,commentEdit,commentDelete sesion
    class editStory,deleteStory,newChapter,editChapter,deleteChapter autor
    class queue,modLog,modStory,modUser moderacion
    class genres,editGenre,languages,editLanguage admin
```

Notas:

- La cabecera de todas las páginas enlaza a Inicio (el logo) y Escribir (`/stories/new`), y el pie a
  Términos y Privacidad. A la derecha de la cabecera, los visitantes ven Iniciar sesión y Crear cuenta;
  con sesión, la pestaña de la cuenta abre un menú con su perfil público, Notificaciones, Mi biblioteca,
  Mis historias, Configuración, el panel de moderación (solo moderación) y Cerrar sesión. Si hay
  notificaciones sin leer, su número sale sobre la foto de la pestaña y, con el menú abierto, junto a
  Notificaciones. No se dibujan esas flechas desde cada página
  para que el diagrama se lea.
- La columna lateral (plegable bajo la cabecera en pantallas estrechas) tiene dos ventanas, y cada una
  entera lleva a su página: **Biblioteca** (`/library`), con la historia de la biblioteca abierta más
  recientemente, que lleva al capítulo por el que va el lector (a los visitantes les ofrece Iniciar
  sesión y Crear cuenta), y **Explorar** (`/stories`), con las últimas historias publicadas, que llevan a
  su página. Sale en todas las páginas salvo la lectura de capítulos, Crear cuenta, Iniciar sesión,
  los formularios de historias, capítulos y comentarios, las confirmaciones de borrado, los reportes,
  la moderación y la administración. En `/library` no sale la ventana Biblioteca.
- El buscador de la cabecera, en todas las páginas, lleva a Explorar (`/stories?q=…`); su botón «Filtros»
  lleva a la misma página con el desplegable de filtros abierto (`&filters=1`). En pantallas estrechas
  desaparece «Filtros» (está en Explorar).
- El perfil de un usuario (`/users/{username}`) tiene dos pestañas, Historias y Favoritas, que vienen en la
  misma página (`?tab=favorites` abre la segunda). Si sus favoritas son privadas, los demás solo ven sus
  historias, sin pestañas. Bajo sus datos muestra su número de seguidores y el botón «Seguir» (un `POST`
  que vuelve al mismo perfil); a los visitantes ese botón los lleva a Iniciar sesión.
- `/settings` no es una página: redirige a `/settings/profile`. Las dos páginas de configuración se enlazan
  entre sí con pestañas.
- Editar y borrar un comentario tienen página propia solo para quien navega sin JavaScript; con htmx se
  hacen dentro del capítulo. Borrar un comentario lo puede hacer quien lo escribió, el autor de la historia
  o la moderación.
- `/stories/{id}` (sin slug) y `/comments/{id}` no son páginas: redirigen a la historia y al comentario
  dentro de su capítulo.
- `/chapters/{id}/comments?comments=N` tampoco es una página: con htmx devuelve una página de comentarios para
  cambiarla bajo el capítulo sin recargarlo; sin JS redirige al capítulo con `?comments=N`.
- `/chapters/{id}/comments/new?after=ID` tampoco: la primera página de comentarios la consulta cada 5 segundos
  mientras está a la vista y, si hay comentarios nuevos de otros lectores, muestra el aviso «Hay N comentarios
  nuevos · Mostrar», que trae la página al día sin recargar el capítulo. Sin JS redirige a los comentarios.
- Con htmx, Explorar (buscar, filtrar y paginar), la paginación de un tag, las pestañas de la biblioteca y su
  paginación, la de las notificaciones y la de los comentarios cambian solo su bloque y ponen la URL en el historial: son las mismas
  páginas, a las que sin JS se llega navegando.
- Añadir una historia a la biblioteca o quitarla (`POST /stories/{id}/library` y `…/library/remove`) se
  hace desde la historia, desde el final de cada capítulo y, para quitarla, desde la propia biblioteca.
  A los visitantes se les ofrece iniciar sesión en su lugar.
- Crear cuenta e Iniciar sesión enlazan entre sí, y Crear cuenta enlaza a Términos y Privacidad.
- Los enlaces a Géneros e Idiomas están en la barra de todas las páginas de moderación, pero solo los ven los
  administradores.

## Enlaces entre contenidos

El brief pide una organización hipertextual: estos son los enlaces que conectan unos contenidos con otros
mientras se lee, sin pasar por el menú.

```mermaid
flowchart LR
    explore["Explorar<br/>búsqueda y filtros"]
    story["Historia"]
    chapter["Capítulo"]
    comment["Comentario"]
    author["Perfil del autor"]
    tag["Tag"]
    library["Biblioteca"]

    explore -->|"tarjeta de historia"| story
    explore -->|"autor"| author
    story -->|"índice de capítulos"| chapter
    chapter -->|"anterior / siguiente"| chapter
    chapter -->|"volver al índice"| story
    story -->|"autor"| author
    chapter -->|"autor"| author
    author -->|"sus historias"| story
    story -->|"tags"| tag
    tag -->|"historias con el tag"| story
    tag -->|"combinar con otros filtros"| explore
    story -->|"género o tipo"| explore
    chapter -->|"comentarios"| comment
    comment -->|"quien comenta"| author
    story -->|"añadir a la biblioteca"| library
    library -->|"seguir leyendo"| chapter
    story -->|"marcar como favorita"| library
    author -->|"sus favoritas"| story
```

La columna lateral (ver las notas de arriba) añade, desde casi todas las páginas, un enlace al capítulo
por el que va el lector en su última historia y a las últimas historias publicadas.

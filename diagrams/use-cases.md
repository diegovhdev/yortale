# Diagrama de casos de uso

Sale de las rutas de [`internal/server/routes.go`](../internal/server/routes.go) y de las reglas de permisos
de cada servicio. Si se añade o se quita una funcionalidad, o cambia quién puede usarla, hay que actualizar
este archivo (y, si es una página nueva, también [`sitemap.md`](sitemap.md)).

Mermaid no tiene diagramas de casos de uso UML, así que se dibujan como diagrama de flujo: los actores son
rectángulos, los casos de uso son óvalos dentro del sistema, una línea une al actor con lo que puede hacer y
las flechas punteadas son relaciones `«include»` (siempre ocurre) y `«extend»` (ocurre a veces).

## Actores

Cada actor puede hacer todo lo del anterior, más lo suyo (generalización).

```mermaid
flowchart LR
    visitante["«actor»<br/>Visitante<br/>(sin cuenta)"]
    lector["«actor»<br/>Lector<br/>(usuario registrado)"]
    autor["«actor»<br/>Autor<br/>(usuario que escribe)"]
    moderador["«actor»<br/>Moderador"]
    admin["«actor»<br/>Administrador"]

    lector -->|"hereda de"| visitante
    autor -->|"hereda de"| lector
    moderador -->|"hereda de"| autor
    admin -->|"hereda de"| moderador
```

- **Visitante:** cualquiera, sin iniciar sesión. Lee todo lo publicado. «Crear una cuenta» e «Iniciar
  sesión» son solo suyos: la herencia no los pasa al lector, porque con la sesión iniciada `/register` y
  `/login` redirigen a otra página.
- **Lector:** tiene cuenta. No es un rol aparte: es cualquier usuario con sesión.
- **Autor:** el mismo usuario cuando escribe. Tampoco es un rol: cualquier cuenta puede escribir, incluidas
  las de moderación. Solo es autor *de sus propias* historias: sobre las ajenas es un lector más.
- **Moderador y administrador:** roles de `users.role`. Además de leer y escribir como cualquier cuenta,
  el moderador modera, y el administrador puede todo lo del moderador.

## Lectura y cuenta

```mermaid
flowchart LR
    visitante["«actor»<br/>Visitante"]
    lector["«actor»<br/>Lector"]

    subgraph sistema["YorTale: lectura y cuenta"]
        explorar(["Explorar historias"])
        buscarTexto(["Buscar por texto<br/>(título, sinopsis y tags)"])
        filtrarGeneros(["Filtrar por géneros"])
        filtrarTipo(["Filtrar por tipo"])
        filtrarTags(["Incluir o excluir tags"])
        excluirAdvertencias(["Ocultar advertencias<br/>de contenido"])
        filtrarFechas(["Filtrar por fecha de<br/>publicación o actualización"])
        ordenar(["Ordenar los resultados"])
        novedades(["Ver las novedades<br/>(columna lateral)"])
        verHistoria(["Ver una historia"])
        leer(["Leer un capítulo"])
        verTag(["Ver historias de un tag"])
        verPerfil(["Ver perfil de un autor<br/>(con sus seguidores)"])
        verFavoritasAjenas(["Ver las favoritas públicas<br/>de un usuario"])
        verComentarios(["Ver comentarios"])
        legal(["Consultar términos y privacidad"])
        registrarse(["Crear una cuenta"])
        login(["Iniciar sesión"])

        logout(["Cerrar sesión"])
        editarPerfil(["Editar su perfil<br/>(nombre y descripción)"])
        foto(["Subir, cambiar o quitar<br/>su foto de perfil"])
        cambiarUsername(["Cambiar su nombre<br/>de usuario"])
        cambiarPassword(["Cambiar su contraseña"])
        verificarPassword(["Confirmar la contraseña actual"])
        cerrarOtras(["Cerrar las sesiones<br/>de otros dispositivos"])
        registrarProgreso(["Registrar el progreso<br/>de lectura"])
        calcularProgreso(["Calcular capítulos<br/>sin leer y nuevos"])
        comentar(["Comentar un capítulo"])
        responder(["Responder a un comentario"])
        editarComentario(["Editar o borrar<br/>su comentario"])
        guardar(["Añadir o quitar una historia<br/>de su biblioteca"])
        biblioteca(["Ver su biblioteca<br/>(sin leer y nuevos)"])
        favorita(["Marcar o desmarcar<br/>una historia como favorita"])
        verFavoritas(["Ver sus favoritas y elegir<br/>si salen en su perfil"])
        historial(["Ver las leídas recientemente<br/>que no sigue"])
        seguir(["Seguir leyendo<br/>desde la columna lateral"])
        seguirAutor(["Seguir o dejar de seguir<br/>a un autor"])
        notificaciones(["Ver sus notificaciones"])
        marcarLeidas(["Marcar las notificaciones<br/>como leídas"])
        reportar(["Reportar una historia,<br/>un capítulo o un comentario"])
    end

    visitante --- explorar & novedades & verHistoria & leer & verTag & verPerfil & legal & registrarse & login
    lector --- logout & editarPerfil & foto & cambiarUsername & cambiarPassword
    lector --- comentar & editarComentario & guardar & biblioteca & seguir & reportar
    lector --- favorita & verFavoritas & historial & seguirAutor & notificaciones

    buscarTexto -.->|"«extend»"| explorar
    filtrarGeneros -.->|"«extend»"| explorar
    filtrarTipo -.->|"«extend»"| explorar
    filtrarTags -.->|"«extend»"| explorar
    excluirAdvertencias -.->|"«extend»"| explorar
    filtrarFechas -.->|"«extend»"| explorar
    ordenar -.->|"«extend»"| explorar
    verFavoritasAjenas -.->|"«extend»"| verPerfil
    leer -.->|"«include»"| verComentarios
    registrarProgreso -.->|"«extend»<br/>con sesión, si no es el autor"| leer
    responder -.->|"«extend»"| comentar
    biblioteca -.->|"«include»"| calcularProgreso
    seguir -.->|"«include»"| calcularProgreso
    historial -.->|"«include»"| calcularProgreso
    notificaciones -.->|"«include»"| marcarLeidas
    cambiarPassword -.->|"«include»"| verificarPassword
    cambiarPassword -.->|"«include»"| cerrarOtras
```

## Escritura

```mermaid
flowchart LR
    autor["«actor»<br/>Autor"]

    subgraph sistema["YorTale: escritura"]
        misHistorias(["Ver sus historias<br/>(también borradores)"])
        crear(["Crear una historia"])
        editar(["Editar una historia"])
        borrar(["Borrar una historia"])
        portada(["Subir o quitar la portada"])
        clasificar(["Elegir géneros, tags,<br/>idioma y advertencias"])
        nuevoCap(["Escribir un capítulo"])
        editarCap(["Editar un capítulo"])
        publicar(["Publicar un capítulo"])
        despublicar(["Devolver el último capítulo<br/>a borrador"])
        ordenar(["Reordenar capítulos"])
        borrarCap(["Borrar un capítulo"])
        moderarComentarios(["Borrar comentarios<br/>en sus historias"])
    end

    autor --- misHistorias & crear & editar & borrar & nuevoCap & editarCap & publicar & ordenar & borrarCap & moderarComentarios

    crear -.->|"«include»"| clasificar
    editar -.->|"«include»"| clasificar
    portada -.->|"«extend»"| crear
    portada -.->|"«extend»"| editar
    publicar -.->|"«extend»"| nuevoCap
    publicar -.->|"«extend»"| editarCap
    despublicar -.->|"«extend»"| editarCap
```

- Un capítulo se publica al escribirlo o al editarlo (casilla «Publicar») o con el botón de publicar de
  la lista de capítulos (`POST /chapters/{id}/publish`); por eso «Publicar un capítulo» es a la vez
  extensión de esos dos casos y un caso propio del autor.
- Una historia nueva empieza como borrador y se publica al publicar su primer capítulo.
- Para publicar, el capítulo necesita al menos 100 palabras y la historia una sinopsis de al menos 20.
- Los capítulos publicados van siempre antes que los borradores: publicar coloca el capítulo detrás del
  último publicado, y solo el último publicado puede volver a borrador.

## Moderación y administración

```mermaid
flowchart LR
    lector["«actor»<br/>Lector"]
    moderador["«actor»<br/>Moderador"]
    admin["«actor»<br/>Administrador"]

    subgraph sistema["YorTale: moderación y administración"]
        reportar(["Reportar una historia,<br/>un capítulo o un comentario"])
        cola(["Revisar la cola de reportes"])
        revisarHistoria(["Revisar una historia reportada"])
        verOcultas(["Ver y leer historias ocultas"])
        ocultar(["Ocultar o volver a mostrar<br/>una historia"])
        descartar(["Descartar reportes"])
        revisarCuenta(["Revisar una cuenta"])
        suspender(["Suspender o reactivar<br/>una cuenta"])
        registro(["Consultar el registro<br/>de moderación"])
        borrarComentario(["Borrar cualquier comentario"])
        quitarPortada(["Quitar portada<br/>indicando el motivo"])
        registrarAccion(["Registrar la acción<br/>en moderation_actions"])

        roles(["Cambiar el rol de una cuenta"])
        generos(["Gestionar géneros"])
        idiomas(["Gestionar idiomas"])
    end

    lector --- reportar
    moderador --- cola & revisarHistoria & verOcultas & ocultar & descartar & revisarCuenta & suspender & registro & borrarComentario
    moderador --- quitarPortada
    admin --- roles & generos & idiomas

    revisarHistoria -.->|"«extend»"| cola
    ocultar -.->|"«include»"| registrarAccion
    descartar -.->|"«include»"| registrarAccion
    suspender -.->|"«include»"| registrarAccion
    roles -.->|"«include»"| registrarAccion
    borrarComentario -.->|"«include»"| registrarAccion
    quitarPortada -.->|"«include»"| registrarAccion
```

- Los reportes que envía un lector son los que el equipo revisa en la cola. Son casos de actores
  distintos, así que el diagrama no los une con una flecha.
- El equipo de moderación ve y lee las historias ocultas por las mismas rutas que el resto; para los demás,
  salvo su autor, no existen. Sus lecturas de una historia oculta no cuentan ni registran progreso.
- Un moderador solo suspende a usuarios normales, y como mucho 30 días. Un administrador suspende también a
  moderadores, de forma indefinida si hace falta. Nadie actúa sobre sí mismo ni suspende a un administrador.
- Un administrador cambia los roles de las demás cuentas, nunca el suyo, para que siempre quede uno.
- Los géneros y los idiomas no se borran: se desactivan, y las historias que ya los tienen los conservan.
- Cuando el equipo borra un comentario ajeno (en una historia que no es suya), queda en `moderation_actions`, con
  una copia del texto y los identificadores del comentario, capítulo e historia. Sus respuestas
  se conservan. Descartar un reporte no borra el comentario ni cierra otros reportes sobre él.

## Resumen

| Caso de uso | Actor | Ruta |
|---|---|---|
| Explorar historias | Visitante | `GET /stories` |
| Buscar por texto (también desde el buscador de la cabecera) | Visitante | `GET /stories?q=…`, `&filters=1` abre los filtros |
| Filtrar por géneros, tipo, tags, advertencias o fechas | Visitante | `?genre=…`, `?kind=…`, `?tags=…&exclude_tags=…`, `?exclude=…`, `?published=…&updated=…` |
| Ordenar los resultados | Visitante | `?sort=…` |
| Ver las novedades (ventana Explorar de la columna lateral) | Visitante | casi todas las páginas |
| Ver una historia | Visitante | `GET /stories/{id}/{slug}` |
| Leer un capítulo (y ver sus comentarios) | Visitante | `GET /stories/{id}/{slug}/chapters/{id}` |
| Ver historias de un tag | Visitante | `GET /tags/{slug}` |
| Ver perfil de un autor (con su número de seguidores) | Visitante | `GET /users/{username}` |
| Consultar términos y privacidad | Visitante | `GET /terms`, `GET /privacy` |
| Crear una cuenta | Visitante | `/register` |
| Iniciar y cerrar sesión | Visitante / Lector | `/login`, `POST /logout` |
| Editar su perfil (nombre y descripción) | Lector | `/settings/profile` |
| Subir, cambiar o quitar su foto de perfil | Lector | `POST /settings/avatar`, `POST /settings/avatar/delete` |
| Cambiar su nombre de usuario | Lector | `/settings/account`, `POST /settings/username` |
| Cambiar su contraseña (pide la actual) | Lector | `/settings/account`, `POST /settings/password` |
| Comentar o responder | Lector | `POST /chapters/{id}/comments` |
| Editar o borrar su comentario | Lector | `/comments/{id}/edit`, `/comments/{id}/delete` |
| Añadir o quitar de su biblioteca | Lector | `POST /stories/{id}/library`, `…/library/remove` |
| Ver su biblioteca | Lector | `GET /library` |
| Marcar o desmarcar como favorita | Lector | `POST /stories/{id}/favorite`, `…/favorite/remove` |
| Ver sus favoritas y elegir si son públicas | Lector | `GET /library/favorites`, `POST /library/favorites/visibility` |
| Ver las leídas recientemente que no sigue | Lector | `GET /library/history` |
| Ver las favoritas públicas de alguien | Visitante | `GET /users/{username}/favorites` (y su perfil) |
| Seguir leyendo (ventana Biblioteca de la columna lateral) | Lector | casi todas las páginas, salvo `/library` |
| Seguir o dejar de seguir a un autor (no a sí mismo) | Lector | `POST /users/{username}/follow`, `…/follow/remove` |
| Ver sus notificaciones (respuestas, comentarios en sus capítulos, seguidores, historias nuevas de quien sigue) | Lector | `GET /notifications` (y el número sin leer en la cabecera) |
| Reportar una historia, un capítulo o un comentario | Lector | `/reports/new` |
| Ver sus historias | Autor | `GET /my/stories` |
| Crear, editar o borrar una historia (con portada) | Autor | `/stories/new`, `/stories/{id}/edit`, `/stories/{id}/delete` |
| Escribir, editar o borrar un capítulo | Autor | `/stories/{id}/chapters/new`, `/chapters/{id}/edit`, `/chapters/{id}/delete` |
| Publicar o reordenar capítulos | Autor | `POST /chapters/{id}/publish`, `POST /chapters/{id}/move` |
| Revisar la cola y el registro | Moderador | `GET /moderation`, `GET /moderation/log` |
| Borrar un comentario reportado | Moderador | `POST /moderation/comments/{id}/delete` |
| Descartar un reporte de comentario | Moderador | `POST /moderation/comment-reports/{id}/dismiss` |
| Ver y leer historias ocultas | Moderador | las mismas rutas de historias y capítulos |
| Ocultar una historia o descartar reportes | Moderador | `/moderation/stories/{id}/…` |
| Quitar la portada con motivo e historial | Moderador | `POST /moderation/stories/{id}/cover/remove` |
| Suspender o reactivar una cuenta | Moderador | `/moderation/users/{username}/…` |
| Cambiar el rol de una cuenta | Administrador | `POST /moderation/users/{username}/role` |
| Gestionar géneros e idiomas | Administrador | `/admin/genres`, `/admin/languages` |

**Planificados, sin construir:** comentar en la historia (no en un capítulo), ver la lista de
seguidores y de seguidos, y reportar comentarios. Los capítulos nuevos de las
historias seguidas no se notifican: los muestra la biblioteca. El esquema ya tiene sus tablas
(ver [`relational.md`](relational.md)).

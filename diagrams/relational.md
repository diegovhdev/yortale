# Modelo relacional

Sale de [`db/schema.sql`](../db/schema.sql); si cambia el esquema, hay que actualizar este archivo y el
diagrama entidad-relación conceptual, [`entity-relationship.md`](entity-relationship.md).
Primero va una vista general con las tablas y sus claves foráneas, y después el detalle de cada área con
sus columnas.

Cómo leerlo:

- Cada caja es una tabla, con sus columnas y su tipo en PostgreSQL. `PK` es la clave primaria, `FK` una
  clave foránea y `UK` una restricción `UNIQUE`. Las relaciones N:M ya están resueltas en tablas
  intermedias (`story_genres`, `story_tags`, `reading_list_items`…), cuya clave primaria es compuesta.
- Cada línea es una clave foránea, y su etiqueta es la columna que la contiene, en la tabla del lado
  «muchos». Por ejemplo, `users ||--o{ stories : "author_id"` es `stories.author_id → users.id`.
- Los extremos usan la notación pata de gallo: `||` exactamente uno, `|o` cero o uno, `o{` cero o
  muchos. Un extremo `|o` significa que la clave foránea admite `NULL`.
- Los diagramas usan `erDiagram` porque es la sintaxis de Mermaid para dibujar tablas con columnas y
  claves; el contenido es el modelo lógico, no un diagrama conceptual.

## Estado de cada tabla

| Área | Tabla | Estado |
|---|---|---|
| Usuarios | `users`, `sessions` | En uso |
| Usuarios | `follows` | En uso (seguir a autores desde su perfil; el número de seguidores se cuenta al leer) |
| Clasificación | `genres`, `tags`, `story_genres`, `story_tags`, `languages` | En uso |
| Historias | `stories`, `chapters` | En uso |
| Interacción | `comments` | En uso (solo comentarios en capítulos) |
| Interacción | `story_ratings` | Planificada |
| Biblioteca | `reading_progress` | En uso (registra las lecturas; da el progreso de la biblioteca) |
| Biblioteca | `reading_lists`, `reading_list_items` | En uso (listas `library` y `favorites`; `custom`, planificadas) |
| Notificaciones | `notifications` | En uso (tipos `comment_reply`, `new_comment`, `new_follower` y `new_story`; `new_chapter` y `new_rating` no se usan) |
| Moderación | `reports`, `moderation_actions` | En uso |

## Vista general

```mermaid
erDiagram
    users ||--o{ sessions : "user_id"
    users ||--o{ follows : "follower_id"
    users ||--o{ follows : "followed_id"
    users ||--o{ stories : "author_id"
    languages ||--o{ stories : "language"

    stories ||--o{ chapters : "story_id"
    stories ||--o{ story_genres : "story_id"
    genres ||--o{ story_genres : "genre_id"
    stories ||--o{ story_tags : "story_id"
    tags ||--o{ story_tags : "tag_id"

    users |o--o{ comments : "user_id"
    stories ||--o{ comments : "story_id"
    chapters |o--o{ comments : "chapter_id"
    comments |o--o{ comments : "parent_id"
    users ||--o{ story_ratings : "user_id"
    stories ||--o{ story_ratings : "story_id"

    users ||--o{ reading_lists : "user_id"
    reading_lists ||--o{ reading_list_items : "list_id"
    stories ||--o{ reading_list_items : "story_id"
    users ||--o{ reading_progress : "user_id"
    stories ||--o{ reading_progress : "story_id"
    chapters |o--o{ reading_progress : "chapter_id"

    users ||--o{ notifications : "user_id"
    users |o--o{ notifications : "actor_id"
    stories |o--o{ notifications : "story_id"
    chapters |o--o{ notifications : "chapter_id"
    comments |o--o{ notifications : "comment_id"

    users |o--o{ reports : "reporter_id"
    users |o--o{ reports : "reviewed_by"
    stories |o--o{ reports : "story_id"
    chapters |o--o{ reports : "chapter_id"
    comments |o--o{ reports : "comment_id"
    users |o--o{ moderation_actions : "moderator_id"
    users |o--o{ moderation_actions : "target_user_id"
    stories |o--o{ moderation_actions : "story_id"
```

## Usuarios y sesiones

`username` y `email` son `citext` (sin distinguir mayúsculas). La suspensión está vigente si
`suspended_at` tiene valor y `suspended_until` es `NULL` (indefinida) o una fecha futura.

```mermaid
erDiagram
    users ||--o{ sessions : "user_id"
    users ||--o{ follows : "follower_id"
    users ||--o{ follows : "followed_id"

    users {
        bigint id PK
        citext username UK "3 a 30: letras, números, _"
        citext email UK
        text password_hash "Argon2id"
        text display_name "nullable"
        text bio "máx. 1000"
        text avatar_url "nullable"
        text role "user | moderator | admin"
        text terms_version
        timestamptz terms_accepted_at
        timestamptz suspended_at "nullable"
        timestamptz suspended_until "NULL = indefinida"
        text suspension_reason
        timestamptz created_at
        timestamptz updated_at
    }
    sessions {
        text token_hash PK "SHA-256 del token"
        bigint user_id FK
        timestamptz expires_at "30 días"
        timestamptz created_at
    }
    follows {
        bigint follower_id PK, FK
        bigint followed_id PK, FK "distinto de follower_id"
        timestamptz created_at
    }
```

## Historias, capítulos y clasificación

Una historia tiene hasta 3 géneros y hasta 20 tags; `position` es el orden que eligió el autor.
`search` es un `tsvector` generado (título con más peso que la sinopsis). Los géneros y los idiomas los
gestiona un administrador: no se borran, y uno inactivo no se ofrece para elegirlo, pero las historias que
ya lo tienen lo conservan.

```mermaid
erDiagram
    users ||--o{ stories : "author_id"
    languages ||--o{ stories : "language"
    stories ||--o{ chapters : "story_id"
    stories ||--o{ story_genres : "story_id"
    genres ||--o{ story_genres : "genre_id"
    stories ||--o{ story_tags : "story_id"
    tags ||--o{ story_tags : "tag_id"

    stories {
        bigint id PK
        bigint author_id FK "UK con slug"
        text title "1 a 200"
        text slug "UK con author_id"
        text synopsis "máx. 4000"
        text cover_url "nullable"
        text kind "original | fanfic"
        text language FK "languages.code"
        text content_rating "general | teen | mature"
        text_array warnings "text[]: none, declined, graphic_violence…"
        text status "draft | ongoing | completed | hiatus"
        timestamptz published_at
        timestamptz last_chapter_at
        bigint reads_count "desnormalizado"
        bigint library_count "desnormalizado: en cuántas bibliotecas"
        bigint favorites_count "desnormalizado: cuántas favoritas"
        timestamptz hidden_at "oculta por moderación"
        text hidden_reason
        text tag_names "desnormalizado, para la búsqueda"
        tsvector search "generado: título, sinopsis y tags"
        timestamptz created_at
        timestamptz updated_at
    }
    chapters {
        bigint id PK
        bigint story_id FK "UK con position"
        integer position "UK diferible"
        text title "1 a 200"
        text content
        integer word_count
        boolean is_published
        timestamptz published_at
        timestamptz created_at
        timestamptz updated_at
    }
    languages {
        text code PK "es, ast, pt-BR"
        text name UK "endónimo, 1 a 50"
        boolean active
    }
    genres {
        smallint id PK
        text name UK "1 a 50"
        text slug UK "TagSlug(name)"
        boolean active
    }
    story_genres {
        bigint story_id PK, FK
        smallint genre_id PK, FK
        smallint position "1 a 3"
    }
    tags {
        bigint id PK
        text name "1 a 50"
        text slug UK "identidad del tag"
    }
    story_tags {
        bigint story_id PK, FK
        bigint tag_id PK, FK
        smallint position "1 a 20"
    }
```

## Interacción: comentarios y valoraciones

Un comentario con `chapter_id` `NULL` es un comentario a la historia (todavía no se usa). El
borrado es suave (`deleted_at`), y si se borra la cuenta, el comentario se queda sin autor.

```mermaid
erDiagram
    users |o--o{ comments : "user_id"
    stories ||--o{ comments : "story_id"
    chapters |o--o{ comments : "chapter_id"
    comments |o--o{ comments : "parent_id"
    users ||--o{ story_ratings : "user_id"
    stories ||--o{ story_ratings : "story_id"

    comments {
        bigint id PK
        bigint user_id FK "NULL si se borró la cuenta"
        bigint story_id FK
        bigint chapter_id FK "NULL = a la historia"
        bigint parent_id FK "NULL = comentario principal"
        text body "1 a 5000"
        timestamptz created_at
        timestamptz updated_at
        timestamptz deleted_at "borrado suave"
    }
    story_ratings {
        bigint user_id PK, FK
        bigint story_id PK, FK
        smallint score "1 a 5"
        timestamptz created_at
    }
```

## Biblioteca y progreso de lectura

Cada usuario tiene como máximo una lista `favorites` y una `library`; las `custom` no tienen límite.
La de favoritos se crea pública (`is_public`, sale en el perfil) y la biblioteca, privada. Al añadir o
quitar una historia de una de las dos, la misma sentencia actualiza `stories.library_count` o
`stories.favorites_count`.

```mermaid
erDiagram
    users ||--o{ reading_lists : "user_id"
    reading_lists ||--o{ reading_list_items : "list_id"
    stories ||--o{ reading_list_items : "story_id"
    users ||--o{ reading_progress : "user_id"
    stories ||--o{ reading_progress : "story_id"
    chapters |o--o{ reading_progress : "chapter_id"

    reading_lists {
        bigint id PK
        bigint user_id FK "UK con name"
        text name "1 a 100"
        text kind "favorites | library | custom"
        boolean is_public
        timestamptz created_at
    }
    reading_list_items {
        bigint list_id PK, FK
        bigint story_id PK, FK
        timestamptz added_at
    }
    reading_progress {
        bigint user_id PK, FK
        bigint story_id PK, FK
        bigint chapter_id FK "nullable: último capítulo abierto"
        timestamptz updated_at
    }
```

## Notificaciones

```mermaid
erDiagram
    users ||--o{ notifications : "user_id"
    users |o--o{ notifications : "actor_id"
    stories |o--o{ notifications : "story_id"
    chapters |o--o{ notifications : "chapter_id"
    comments |o--o{ notifications : "comment_id"

    notifications {
        bigint id PK
        bigint user_id FK "destinatario"
        text type "new_chapter, new_comment, comment_reply…"
        bigint actor_id FK "nullable"
        bigint story_id FK "nullable"
        bigint chapter_id FK "nullable"
        bigint comment_id FK "nullable"
        timestamptz read_at "NULL = sin leer"
        timestamptz created_at
    }
```

## Moderación

Un reporte apunta al menos a una historia, un capítulo o un comentario. El registro de acciones usa
`ON DELETE SET NULL` para sobrevivir aunque se borre la historia o la cuenta.

```mermaid
erDiagram
    users |o--o{ reports : "reporter_id"
    users |o--o{ reports : "reviewed_by"
    stories |o--o{ reports : "story_id"
    chapters |o--o{ reports : "chapter_id"
    comments |o--o{ reports : "comment_id"
    users |o--o{ moderation_actions : "moderator_id"
    users |o--o{ moderation_actions : "target_user_id"
    stories |o--o{ moderation_actions : "story_id"

    reports {
        bigint id PK
        bigint reporter_id FK
        bigint story_id FK
        bigint chapter_id FK
        bigint comment_id FK
        text reason "spam | plagiarism | harassment | inappropriate | other"
        text details "máx. 1000"
        text status "open | reviewing | resolved | dismissed"
        bigint reviewed_by FK
        timestamptz reviewed_at
        timestamptz created_at
    }
    moderation_actions {
        bigint id PK
        bigint moderator_id FK
        text action "hide_story, suspend_user, change_role…"
        bigint target_user_id FK
        bigint story_id FK
        text reason
        text details
        timestamptz created_at
    }
```

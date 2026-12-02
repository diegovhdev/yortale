# Diagrama entidad-relación (notación Chen)

Es el modelo **conceptual** de YorTale: qué cosas existen y cómo se relacionan, sin pensar todavía en
tablas. El modelo **lógico** que sale de él, con tablas, claves foráneas y tablas intermedias, está en
[`relational.md`](relational.md), y el esquema real en [`db/schema.sql`](../db/schema.sql). Si cambia el
esquema, hay que actualizar los dos diagramas.

Primero va una vista general solo con las entidades y sus relaciones, y después el detalle de cada área
con sus atributos.

## Notación

Mermaid no tiene notación Chen, así que se dibuja con un diagrama de flujo que la imita:

| Símbolo | Significado |
|---|---|
| Rectángulo | Entidad |
| Rectángulo con bordes dobles a los lados | Entidad débil (solo existe dentro de otra: Capítulo dentro de Historia) |
| Rombo | Relación |
| Rombo de borde grueso | Relación identificadora de una entidad débil |
| Óvalo | Atributo |
| Óvalo con el nombre <u>subrayado</u> | Atributo clave (en una entidad débil, clave parcial) |
| Óvalo con otros óvalos colgando | Atributo compuesto |
| Doble círculo | Atributo multivaluado |
| Óvalo con borde punteado | Atributo derivado (se calcula a partir de otros datos) |
| Línea simple | Participación parcial: la entidad puede no estar en la relación |
| Línea doble (gruesa) | Participación total: toda instancia de la entidad está en la relación |
| `1`, `N`, `M` en la línea | Cardinalidad de la relación |

```mermaid
flowchart LR
    ent["Entidad"]
    deb[["Entidad débil"]]
    rel{"Relación"}
    ide{"Relación<br/>identificadora"}:::identificadora
    clave(["<u>clave</u>"])
    atr(["atributo"])
    comp(["compuesto"])
    parte(["parte"])
    multi((("multivaluado")))
    der(["derivado"]):::derivado

    ent ---|"1"| rel
    rel ---|"N"| ent2["Otra entidad"]
    ent --- clave
    ent --- atr
    ent --- comp
    comp --- parte
    ent --- multi
    ent --- der
    ent ---|"1"| ide
    ide ===|"N"| deb

    classDef derivado stroke-dasharray: 4 4
    classDef identificadora stroke-width:4px
```

Diferencias con el modelo relacional, a propósito:

- No hay tablas intermedias: una relación N:M (Historia–Género) es un rombo, y sus datos propios (la
  posición del género) son atributos del rombo.
- No hay claves foráneas: la relación ya dice qué entidades se unen.
- Se omiten los detalles técnicos que no son del dominio: las sesiones de inicio de sesión, `created_at`
  y `updated_at`, y las columnas que solo sirven para la búsqueda (`search`, `tag_names`).

## Estado de cada parte

| Parte | Estado |
|---|---|
| Usuario, Historia, Capítulo, Género, Etiqueta, Idioma | En uso |
| Comentario | En uso (solo comentarios en capítulos; a la historia, planificado) |
| Lista de lectura, «incluye», «lee» | En uso (listas biblioteca y favoritas; personalizadas, planificadas) |
| Reporte, Acción de moderación | En uso |
| «sigue», «valora», Notificación | Planificadas |

## Vista general

```mermaid
flowchart TB
    U["Usuario"]
    H["Historia"]
    C[["Capítulo"]]
    G["Género"]
    E["Etiqueta"]
    I["Idioma"]
    CO["Comentario"]
    L["Lista de lectura"]
    N["Notificación"]
    R["Reporte"]
    A["Acción de<br/>moderación"]

    r_sigue{"sigue"}
    U ---|"N (seguidor)"| r_sigue
    U ---|"M (seguido)"| r_sigue

    r_escribe{"escribe"}
    U ---|"1"| r_escribe
    r_escribe ===|"N"| H

    r_idioma{"está en"}
    H ===|"N"| r_idioma
    r_idioma ---|"1"| I

    r_contiene{"contiene"}:::identificadora
    H ---|"1"| r_contiene
    r_contiene ===|"N"| C

    r_genero{"pertenece a"}
    H ---|"N"| r_genero
    r_genero ---|"M"| G

    r_etiqueta{"etiquetada con"}
    H ---|"N"| r_etiqueta
    r_etiqueta ---|"M"| E

    r_comenta{"comenta"}
    U ---|"1"| r_comenta
    r_comenta ---|"N"| CO

    r_sobre{"sobre"}
    CO ===|"N"| r_sobre
    r_sobre ---|"1"| H

    r_en{"en"}
    CO ---|"N"| r_en
    r_en ---|"1"| C

    r_responde{"responde a"}
    CO ---|"N (respuesta)"| r_responde
    CO ---|"1 (principal)"| r_responde

    r_valora{"valora"}
    U ---|"N"| r_valora
    r_valora ---|"M"| H

    r_tiene{"tiene"}
    U ---|"1"| r_tiene
    r_tiene ===|"N"| L

    r_incluye{"incluye"}
    L ---|"N"| r_incluye
    r_incluye ---|"M"| H

    r_lee{"lee"}
    U ---|"N"| r_lee
    r_lee ---|"M"| H
    r_lee ---|"1"| C

    r_recibe{"recibe"}
    U ---|"1"| r_recibe
    r_recibe ===|"N"| N

    r_reporta{"reporta"}
    U ---|"1"| r_reporta
    r_reporta ---|"N"| R

    r_senala{"señala"}
    R ---|"N"| r_senala
    r_senala ---|"1"| H

    r_realiza{"realiza"}
    U ---|"1 (moderador)"| r_realiza
    r_realiza ---|"N"| A

    classDef identificadora stroke-width:4px
```

La vista general no repite todas las relaciones de Notificación, Reporte y Acción de moderación con
Capítulo, Comentario y Usuario; están en sus secciones.

## Usuarios

Un usuario lo identifica su `id`; el nombre de usuario y el correo también son únicos. La suspensión y
la aceptación de los términos son atributos compuestos. «sigue» es una relación recursiva: un usuario
sigue a otros (seguidor) y otros lo siguen a él (seguido), nunca a sí mismo.

```mermaid
flowchart TB
    U["Usuario"]
    u_id(["<u>id</u>"])
    u_username(["nombre de usuario"])
    u_email(["correo"])
    u_pass(["contraseña"])
    u_name(["nombre visible"])
    u_bio(["biografía"])
    u_avatar(["foto de perfil"])
    u_role(["rol<br/>(usuario, moderador,<br/>administrador)"])
    u_terms(["términos aceptados"])
    u_terms_v(["versión"])
    u_terms_f(["fecha"])
    u_susp(["suspensión"])
    u_susp_d(["desde"])
    u_susp_h(["hasta"])
    u_susp_m(["motivo"])
    u_reg(["fecha de registro"])

    U --- u_id
    U --- u_username
    U --- u_email
    U --- u_pass
    U --- u_name
    U --- u_bio
    U --- u_avatar
    U --- u_role
    U --- u_terms
    u_terms --- u_terms_v
    u_terms --- u_terms_f
    U --- u_susp
    u_susp --- u_susp_d
    u_susp --- u_susp_h
    u_susp --- u_susp_m
    U --- u_reg

    r_sigue{"sigue"}
    U ---|"N (seguidor)"| r_sigue
    U ---|"M (seguido)"| r_sigue
    r_sigue --- s_fecha(["fecha"])
```

## Historias, capítulos y clasificación

Capítulo es una entidad débil: no existe sin su historia, y dentro de ella lo identifica su posición
(clave parcial). Una historia tiene hasta 3 géneros y hasta 20 etiquetas; la posición en la relación es
el orden que eligió el autor. Las advertencias son multivaluadas (al menos una). Los contadores son
derivados: se podrían calcular a partir de las lecturas y las listas, pero se guardan para no
recalcularlos en cada página.

```mermaid
flowchart TB
    H["Historia"]
    h_id(["<u>id</u>"])
    h_title(["título"])
    h_slug(["slug"]):::derivado
    h_syn(["sinopsis"])
    h_cover(["portada"])
    h_kind(["tipo<br/>(original, fanfic)"])
    h_rating(["clasificación<br/>(general, teen, mature)"])
    h_warn((("advertencias")))
    h_status(["estado<br/>(borrador, en curso,<br/>completa, en pausa)"])
    h_pub(["fecha de publicación"])
    h_last(["fecha del último capítulo"]):::derivado
    h_reads(["lecturas"]):::derivado
    h_lib(["siguiendo"]):::derivado
    h_fav(["favoritos"]):::derivado
    h_hidden(["ocultación"])
    h_hidden_f(["fecha"])
    h_hidden_m(["motivo"])

    H --- h_id
    H --- h_title
    H --- h_slug
    H --- h_syn
    H --- h_cover
    H --- h_kind
    H --- h_rating
    H --- h_warn
    H --- h_status
    H --- h_pub
    H --- h_last
    H --- h_reads
    H --- h_lib
    H --- h_fav
    H --- h_hidden
    h_hidden --- h_hidden_f
    h_hidden --- h_hidden_m

    U["Usuario"]
    r_escribe{"escribe"}
    U ---|"1"| r_escribe
    r_escribe ===|"N"| H

    I["Idioma"]
    i_code(["<u>código</u>"])
    i_name(["nombre"])
    i_active(["activo"])
    I --- i_code
    I --- i_name
    I --- i_active
    r_idioma{"está en"}
    H ===|"N"| r_idioma
    r_idioma ---|"1"| I

    C[["Capítulo"]]
    c_pos(["<u>posición</u>"])
    c_title(["título"])
    c_content(["contenido"])
    c_published(["publicado"])
    c_pub(["fecha de publicación"])
    c_words(["número de palabras"]):::derivado
    C --- c_pos
    C --- c_title
    C --- c_content
    C --- c_published
    C --- c_pub
    C --- c_words
    r_contiene{"contiene"}:::identificadora
    H ---|"1"| r_contiene
    r_contiene ===|"N"| C

    G["Género"]
    g_id(["<u>id</u>"])
    g_name(["nombre"])
    g_slug(["slug"]):::derivado
    g_active(["activo"])
    G --- g_id
    G --- g_name
    G --- g_slug
    G --- g_active
    r_genero{"pertenece a"}
    H ---|"N"| r_genero
    r_genero ---|"M"| G
    r_genero --- rg_pos(["posición (1 a 3)"])

    E["Etiqueta"]
    e_id(["<u>id</u>"])
    e_name(["nombre"])
    e_slug(["slug"]):::derivado
    E --- e_id
    E --- e_name
    E --- e_slug
    r_etiqueta{"etiquetada con"}
    H ---|"N"| r_etiqueta
    r_etiqueta ---|"M"| E
    r_etiqueta --- re_pos(["posición (1 a 20)"])

    classDef derivado stroke-dasharray: 4 4
    classDef identificadora stroke-width:4px
```

## Comentarios y valoraciones

Todo comentario es sobre una historia (participación total) y puede estar además en uno de sus
capítulos; sin capítulo, es un comentario a la historia. «responde a» es recursiva y de un solo nivel:
una respuesta cuelga de un comentario principal. Si se borra la cuenta, el comentario se queda sin autor
(participación parcial en «comenta»). El borrado es suave: se guarda la fecha de borrado.

```mermaid
flowchart TB
    CO["Comentario"]
    co_id(["<u>id</u>"])
    co_body(["texto"])
    co_date(["fecha"])
    co_del(["fecha de borrado"])
    CO --- co_id
    CO --- co_body
    CO --- co_date
    CO --- co_del

    U["Usuario"]
    H["Historia"]
    C[["Capítulo"]]

    r_comenta{"comenta"}
    U ---|"1"| r_comenta
    r_comenta ---|"N"| CO

    r_sobre{"sobre"}
    CO ===|"N"| r_sobre
    r_sobre ---|"1"| H

    r_en{"en"}
    CO ---|"N"| r_en
    r_en ---|"1"| C

    r_responde{"responde a"}
    CO ---|"N (respuesta)"| r_responde
    CO ---|"1 (principal)"| r_responde

    r_valora{"valora"}
    U ---|"N"| r_valora
    r_valora ---|"M"| H
    r_valora --- v_score(["puntuación (1 a 5)"])
    r_valora --- v_date(["fecha"])
```

## Biblioteca y progreso de lectura

Cada usuario tiene como máximo una lista de tipo biblioteca y una de favoritas; las personalizadas no
tienen límite. «lee» es una relación ternaria: para cada par usuario-historia guarda como mucho un
capítulo, el último que abrió (o ninguno, si se borró), y la fecha de esa lectura.

```mermaid
flowchart TB
    U["Usuario"]
    H["Historia"]
    C[["Capítulo"]]

    L["Lista de lectura"]
    l_id(["<u>id</u>"])
    l_name(["nombre"])
    l_kind(["tipo<br/>(biblioteca, favoritas,<br/>personalizada)"])
    l_public(["pública"])
    L --- l_id
    L --- l_name
    L --- l_kind
    L --- l_public

    r_tiene{"tiene"}
    U ---|"1"| r_tiene
    r_tiene ===|"N"| L

    r_incluye{"incluye"}
    L ---|"N"| r_incluye
    r_incluye ---|"M"| H
    r_incluye --- i_date(["fecha en que se añadió"])

    r_lee{"lee"}
    U ---|"N"| r_lee
    r_lee ---|"M"| H
    r_lee ---|"1 (último abierto)"| C
    r_lee --- lee_date(["fecha de la última lectura"])
```

## Notificaciones

Toda notificación tiene un destinatario. El usuario que la provoca y lo que la origina (historia,
capítulo o comentario) son opcionales según el tipo.

```mermaid
flowchart TB
    N["Notificación"]
    n_id(["<u>id</u>"])
    n_type(["tipo<br/>(capítulo nuevo, historia nueva,<br/>comentario, respuesta,<br/>seguidor nuevo, valoración)"])
    n_date(["fecha"])
    n_read(["fecha de lectura"])
    N --- n_id
    N --- n_type
    N --- n_date
    N --- n_read

    U["Usuario"]
    H["Historia"]
    C[["Capítulo"]]
    CO["Comentario"]

    r_recibe{"recibe"}
    U ---|"1"| r_recibe
    r_recibe ===|"N"| N

    r_provoca{"provoca"}
    U ---|"1"| r_provoca
    r_provoca ---|"N"| N

    r_nh{"trata de"}
    N ---|"N"| r_nh
    r_nh ---|"1"| H

    r_nc{"trata de"}
    N ---|"N"| r_nc
    r_nc ---|"1"| C

    r_nco{"trata de"}
    N ---|"N"| r_nco
    r_nco ---|"1"| CO
```

## Moderación

Un reporte señala al menos una historia, un capítulo o un comentario. Las acciones de moderación quedan
registradas aunque se borre la cuenta o la historia afectada, por eso todas sus participaciones son
parciales.

```mermaid
flowchart TB
    U["Usuario"]
    H["Historia"]
    C[["Capítulo"]]
    CO["Comentario"]

    R["Reporte"]
    rp_id(["<u>id</u>"])
    rp_reason(["motivo<br/>(spam, plagio, acoso,<br/>inapropiado, otro)"])
    rp_details(["detalles"])
    rp_status(["estado<br/>(abierto, en revisión,<br/>resuelto, descartado)"])
    rp_date(["fecha"])
    rp_rev(["fecha de revisión"])
    R --- rp_id
    R --- rp_reason
    R --- rp_details
    R --- rp_status
    R --- rp_date
    R --- rp_rev

    r_reporta{"reporta"}
    U ---|"1"| r_reporta
    r_reporta ---|"N"| R

    r_revisa{"revisa"}
    U ---|"1 (moderador)"| r_revisa
    r_revisa ---|"N"| R

    r_sh{"señala"}
    R ---|"N"| r_sh
    r_sh ---|"1"| H

    r_sc{"señala"}
    R ---|"N"| r_sc
    r_sc ---|"1"| C

    r_sco{"señala"}
    R ---|"N"| r_sco
    r_sco ---|"1"| CO

    A["Acción de moderación"]
    a_id(["<u>id</u>"])
    a_action(["acción<br/>(ocultar historia, suspender,<br/>cambiar rol…)"])
    a_reason(["motivo"])
    a_details(["detalles"])
    a_date(["fecha"])
    A --- a_id
    A --- a_action
    A --- a_reason
    A --- a_details
    A --- a_date

    r_realiza{"realiza"}
    U ---|"1 (moderador)"| r_realiza
    r_realiza ---|"N"| A

    r_afecta{"afecta a"}
    U ---|"1"| r_afecta
    r_afecta ---|"N"| A

    r_ah{"sobre"}
    H ---|"1"| r_ah
    r_ah ---|"N"| A
```

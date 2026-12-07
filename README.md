# yortale
Una plataforma digital de lectura y publicación de historias que permite a los usuarios navegar, leer y compartir contenido escrito de diferentes géneros. La plataforma también busca brindar un espacio para que los usuarios puedan crear y publicar sus propias historias, fomentando la participación y la interacción entre lectores y escritores.

## Desarrollo

Requiere Go y las variables de entorno de la base de datos configuradas. Para levantar el servidor con recarga automática:

```bash
./dev.sh
```

La aplicación queda disponible en http://localhost:7331.

## Actualizar la moderación de comentarios (HU27)

Antes de desplegar esta versión sobre una base existente, ejecutar
[`db/migrations/001_comment_moderation.sql`](db/migrations/001_comment_moderation.sql)
en esa base (en Neon, desde el editor SQL). Permite registrar `delete_comment` en el historial;
no elimina datos. Las instalaciones nuevas ya incluyen el cambio en `db/schema.sql`.

Las pruebas de integración usan `TEST_DATABASE_URL`, una conexión directa a PostgreSQL
(en Neon, sin `-pooler`), y crean y eliminan esquemas temporales. `go test` no carga `.env`
automáticamente. Con esa variable configurada, ejecutar:

```bash
go test ./internal/comments ./internal/moderation ./internal/server
```

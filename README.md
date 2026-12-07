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

## Quitar portadas por moderación (HU28)

Antes de desplegar, aplicar las migraciones en orden: primero `001_comment_moderation.sql`
(si no se aplicó todavía) y después
[`002_cover_moderation.sql`](db/migrations/002_cover_moderation.sql). La segunda habilita
la acción `remove_cover` en el historial. No se aplican automáticamente al iniciar el servidor.
Una base nueva creada con `db/schema.sql` ya contiene ambas acciones.

Un moderador o administrador puede abrir `/moderation/stories/{id}`, revisar la portada actual
y pulsar **Quitar portada** indicando el motivo (hasta 500 caracteres). Se elimina la imagen
con el cliente de Cloudinary configurado y se muestra la portada generada. No se modifica la
visibilidad de la historia ni se cierran sus reportes; el autor puede subir otra portada.

Si el autor cambió la imagen desde que se abrió la página, se muestra la nueva portada y se
pide revisarla antes de volver a enviar. Un error de Cloudinary revierte el cambio en PostgreSQL.
Si Cloudinary alcanzó a borrar la imagen pero la conexión falló al confirmar la transacción,
se puede reintentar: borrar una imagen que ya no existe es una operación válida.

Pruebas de la funcionalidad (requieren `TEST_DATABASE_URL`):

```bash
go test ./internal/moderation -run TestRemoveCoverIntegration -v
go test ./internal/server -run TestCoverModerationHTTPIntegration -v
```

Estas pruebas simulan el servicio de imágenes. Para comprobar además la cuenta real de
Cloudinary, configurar `CLOUDINARY_TEST_URL` y ejecutar la prueba existente, que sube una
imagen temporal a `test/covers` y la elimina al terminar:

```bash
go test ./internal/platform/cloudinary -run TestIntegrationUploadDelete -v
```

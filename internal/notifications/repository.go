package notifications

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Repository struct {
	db *pgxpool.Pool
}

func NewRepository(db *pgxpool.Pool) *Repository {
	return &Repository{db: db}
}

// ---------- Crear ----------

// CommentPosted notifica un comentario recién creado: a quien escribió el comentario al que
// responde (comment_reply) y al autor de la historia (new_comment). Si el autor es también
// quien escribió el comentario respondido, solo recibe la respuesta; nadie recibe avisos de
// lo que escribe él mismo.
func (r *Repository) CommentPosted(ctx context.Context, commentID int64) error {
	const q = `
		WITH c AS (
			SELECT c.id, c.story_id, c.chapter_id, c.user_id, p.user_id AS parent_user, s.author_id
			FROM comments c
				JOIN stories s ON s.id = c.story_id
				LEFT JOIN comments p ON p.id = c.parent_id
			WHERE c.id = $1 AND c.user_id IS NOT NULL
		)
		INSERT INTO notifications (user_id, type, actor_id, story_id, chapter_id, comment_id)
		SELECT parent_user, 'comment_reply', user_id, story_id, chapter_id, id
		FROM c WHERE parent_user IS NOT NULL AND parent_user <> user_id
		UNION ALL
		SELECT author_id, 'new_comment', user_id, story_id, chapter_id, id
		FROM c WHERE author_id <> user_id AND author_id IS DISTINCT FROM parent_user`
	if _, err := r.db.Exec(ctx, q, commentID); err != nil {
		return fmt.Errorf("notificar comentario: %w", err)
	}
	return nil
}

// Followed avisa a followedID de que followerID empezó a seguirle, salvo que ya tenga ese aviso
// sin leer (si alguien deja de seguir y vuelve a seguir, no se acumulan).
func (r *Repository) Followed(ctx context.Context, followerID, followedID int64) error {
	const q = `
		INSERT INTO notifications (user_id, type, actor_id)
		SELECT $2, 'new_follower', $1
		WHERE NOT EXISTS (
			SELECT 1 FROM notifications
			WHERE user_id = $2 AND type = 'new_follower' AND actor_id = $1 AND read_at IS NULL)`
	if _, err := r.db.Exec(ctx, q, followerID, followedID); err != nil {
		return fmt.Errorf("notificar seguidor: %w", err)
	}
	return nil
}

// Unfollowed retira el aviso de seguidor nuevo si followedID aún no lo había leído.
func (r *Repository) Unfollowed(ctx context.Context, followerID, followedID int64) error {
	const q = `
		DELETE FROM notifications
		WHERE user_id = $2 AND type = 'new_follower' AND actor_id = $1 AND read_at IS NULL`
	if _, err := r.db.Exec(ctx, q, followerID, followedID); err != nil {
		return fmt.Errorf("retirar aviso de seguidor: %w", err)
	}
	return nil
}

// StoryPublished avisa a los seguidores del autor de que publicó la historia, si ya está
// publicada y visible. Cada seguidor recibe como mucho un aviso por historia, aunque se llame
// varias veces (por ejemplo, si vuelve a borrador y se publica otra vez).
func (r *Repository) StoryPublished(ctx context.Context, storyID int64) error {
	const q = `
		INSERT INTO notifications (user_id, type, actor_id, story_id)
		SELECT f.follower_id, 'new_story', s.author_id, s.id
		FROM stories s JOIN follows f ON f.followed_id = s.author_id
		WHERE s.id = $1 AND s.status <> 'draft' AND s.hidden_at IS NULL
			AND NOT EXISTS (
				SELECT 1 FROM notifications n
				WHERE n.user_id = f.follower_id AND n.type = 'new_story' AND n.story_id = s.id)`
	if _, err := r.db.Exec(ctx, q, storyID); err != nil {
		return fmt.Errorf("notificar historia nueva: %w", err)
	}
	return nil
}

// ---------- Leer ----------

// visibleFrom son las notificaciones de $1 que se pueden mostrar: de los tipos que se dibujan, y
// sin las que apuntan a algo que ya no se ve (una historia en borrador u oculta, un capítulo
// sin publicar, un comentario borrado). Lo borrado de verdad ya no está: la clave foránea borra
// la notificación en cascada. List y UnreadCount usan las mismas condiciones, para que el
// número de la cabecera cuente lo mismo que la página.
const visibleFrom = `
	FROM notifications n
		LEFT JOIN users a ON a.id = n.actor_id
		LEFT JOIN stories s ON s.id = n.story_id
		LEFT JOIN chapters ch ON ch.id = n.chapter_id
		LEFT JOIN comments c ON c.id = n.comment_id
	WHERE n.user_id = $1
		AND n.type IN ('comment_reply', 'new_comment', 'new_follower', 'new_story')
		AND (n.story_id IS NULL OR (s.status <> 'draft' AND s.hidden_at IS NULL))
		AND (n.chapter_id IS NULL OR ch.is_published)
		AND (n.comment_id IS NULL OR c.deleted_at IS NULL)`

// List devuelve una página de las notificaciones de userID, la más reciente primero.
func (r *Repository) List(ctx context.Context, userID int64, limit, offset int) ([]Notification, error) {
	const q = `
		SELECT n.id, n.type, n.created_at, n.read_at IS NULL,
			coalesce(a.id, 0), coalesce(a.username::text, ''), coalesce(a.display_name, ''), coalesce(a.avatar_url, ''),
			coalesce(s.id, 0), coalesce(s.title, ''), coalesce(s.slug, ''),
			coalesce(ch.id, 0), coalesce(ch.title, ''),
			coalesce(c.id, 0), coalesce(c.body, '')
		` + visibleFrom + `
		ORDER BY n.created_at DESC, n.id DESC
		LIMIT $2 OFFSET $3`
	rows, err := r.db.Query(ctx, q, userID, limit, offset)
	if err != nil {
		return nil, fmt.Errorf("listar notificaciones: %w", err)
	}
	list, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Notification, error) {
		var n Notification
		err := row.Scan(&n.ID, &n.Type, &n.CreatedAt, &n.Unread,
			&n.ActorID, &n.ActorUsername, &n.ActorDisplayName, &n.ActorAvatarURL,
			&n.StoryID, &n.StoryTitle, &n.StorySlug, &n.ChapterID, &n.ChapterTitle,
			&n.CommentID, &n.CommentBody)
		return n, err
	})
	if err != nil {
		return nil, fmt.Errorf("listar notificaciones: %w", err)
	}
	return list, nil
}

// UnreadCount es cuántas notificaciones visibles de userID están sin leer.
func (r *Repository) UnreadCount(ctx context.Context, userID int64) (int, error) {
	var n int
	if err := r.db.QueryRow(ctx, `SELECT count(*) `+visibleFrom+` AND n.read_at IS NULL`, userID).Scan(&n); err != nil {
		return 0, fmt.Errorf("contar notificaciones sin leer: %w", err)
	}
	return n, nil
}

// MarkRead marca como leídas las notificaciones de userID hasta la upToID incluida. El límite
// evita marcar una que llegue mientras se dibuja la página y que el usuario aún no ha visto.
func (r *Repository) MarkRead(ctx context.Context, userID, upToID int64) error {
	const q = `UPDATE notifications SET read_at = now() WHERE user_id = $1 AND id <= $2 AND read_at IS NULL`
	if _, err := r.db.Exec(ctx, q, userID, upToID); err != nil {
		return fmt.Errorf("marcar notificaciones como leídas: %w", err)
	}
	return nil
}

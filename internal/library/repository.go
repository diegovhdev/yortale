package library

import (
	"context"
	"errors"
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

// listName es el nombre de la fila de reading_lists. No se muestra: la interfaz la llama
// «Mi biblioteca» en cada idioma; solo hace falta porque name es NOT NULL.
const listName = "Biblioteca"

// Add guarda la historia en la biblioteca del usuario, creando la lista si aún no la tiene.
// Guardarla dos veces no es un error. ON CONFLICT … DO UPDATE (que no cambia nada) es para
// que RETURNING devuelva el id también cuando la lista ya existía; el conflicto se detecta
// con el índice parcial reading_lists_one_system_list, por eso lleva su mismo WHERE.
func (r *Repository) Add(ctx context.Context, userID, storyID int64) error {
	const q = `
		WITH list AS (
			INSERT INTO reading_lists (user_id, name, kind) VALUES ($1, $3, 'library')
			ON CONFLICT (user_id, kind) WHERE kind <> 'custom' DO UPDATE SET kind = EXCLUDED.kind
			RETURNING id
		)
		INSERT INTO reading_list_items (list_id, story_id)
		SELECT id, $2 FROM list
		ON CONFLICT (list_id, story_id) DO NOTHING`
	if _, err := r.db.Exec(ctx, q, userID, storyID, listName); err != nil {
		return fmt.Errorf("añadir a la biblioteca: %w", err)
	}
	return nil
}

// Remove quita la historia de la biblioteca del usuario. Si no estaba, no hace nada. El
// progreso de lectura se conserva: si vuelve a guardarla, sigue por donde iba.
func (r *Repository) Remove(ctx context.Context, userID, storyID int64) error {
	const q = `
		DELETE FROM reading_list_items i USING reading_lists l
		WHERE l.id = i.list_id AND l.user_id = $1 AND l.kind = 'library' AND i.story_id = $2`
	if _, err := r.db.Exec(ctx, q, userID, storyID); err != nil {
		return fmt.Errorf("quitar de la biblioteca: %w", err)
	}
	return nil
}

// Contains dice si la historia está en la biblioteca del usuario.
func (r *Repository) Contains(ctx context.Context, userID, storyID int64) (bool, error) {
	const q = `
		SELECT EXISTS (SELECT 1 FROM reading_list_items i JOIN reading_lists l ON l.id = i.list_id
			WHERE l.user_id = $1 AND l.kind = 'library' AND i.story_id = $2)`
	var ok bool
	if err := r.db.QueryRow(ctx, q, userID, storyID).Scan(&ok); err != nil {
		return false, fmt.Errorf("buscar en la biblioteca: %w", err)
	}
	return ok, nil
}

// progressQuery calcula el progreso de cada historia de la biblioteca de $1. Solo salen las
// historias publicadas y no ocultas (las demás siguen guardadas y vuelven a salir si cambian).
//
// «Sin leer» son los capítulos publicados posteriores al último leído (rc), por posición: los
// publicados van siempre antes que los borradores y en orden de lectura, así que es lo mismo
// que «publicados después». Si ese capítulo se borró (reading_progress.chapter_id queda NULL),
// se cuentan los publicados después de la última lectura; si nunca la empezó, todos.
// La misma subconsulta da el siguiente capítulo por leer, para el enlace «Seguir leyendo», y
// cuántos de los que faltan son nuevos: publicados después de la última lectura. Un capítulo
// que ya existía cuando el lector lo dejó está sin leer, pero no es nuevo.
// Si el último leído volvió a borrador, sigue sirviendo para contar, pero no se enlaza.
const progressQuery = `SELECT ` + progressColumns + progressFrom

// progressColumns y progressFrom son las dos mitades de progressQuery: Latest añade una columna.
const progressColumns = `i.story_id, i.added_at, p.story_id IS NOT NULL,
		CASE WHEN rc.is_published THEN rc.id END, CASE WHEN rc.is_published THEN rc.title END,
		unread.next_id, unread.next_title, unread.n, unread.new`

const progressFrom = `
	FROM reading_lists l
		JOIN reading_list_items i ON i.list_id = l.id
		JOIN stories s ON s.id = i.story_id
		LEFT JOIN reading_progress p ON p.user_id = l.user_id AND p.story_id = i.story_id
		LEFT JOIN chapters rc ON rc.id = p.chapter_id
		CROSS JOIN LATERAL (
			SELECT count(*) AS n,
				count(*) FILTER (WHERE c.published_at > p.updated_at) AS new,
				(array_agg(c.id ORDER BY c.position))[1] AS next_id,
				(array_agg(c.title ORDER BY c.position))[1] AS next_title
			FROM chapters c
			WHERE c.story_id = s.id AND c.is_published
				AND CASE
					WHEN rc.id IS NOT NULL THEN c.position > rc.position
					WHEN p.story_id IS NOT NULL THEN c.published_at > p.updated_at
					ELSE true
				END
		) unread
	WHERE l.user_id = $1 AND l.kind = 'library' AND s.status <> 'draft' AND s.hidden_at IS NULL`

// progressRow recibe una fila de progressColumns.
type progressRow struct {
	p                    Progress
	lastID, nextID       *int64
	lastTitle, nextTitle *string
}

func (r *progressRow) dest() []any {
	return []any{&r.p.StoryID, &r.p.AddedAt, &r.p.Started, &r.lastID, &r.lastTitle, &r.nextID, &r.nextTitle, &r.p.Unread, &r.p.New}
}

func (r *progressRow) progress() Progress {
	p := r.p
	if r.lastID != nil {
		p.LastRead = &ChapterRef{ID: *r.lastID, Title: *r.lastTitle}
	}
	if r.nextID != nil {
		p.Next = &ChapterRef{ID: *r.nextID, Title: *r.nextTitle}
	}
	return p
}

func scanProgress(row pgx.CollectableRow) (Progress, error) {
	var r progressRow
	if err := row.Scan(r.dest()...); err != nil {
		return Progress{}, err
	}
	return r.progress(), nil
}

func (r *Repository) queryProgress(ctx context.Context, q string, args ...any) ([]Progress, error) {
	rows, err := r.db.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, scanProgress)
}

// List devuelve una página de la biblioteca, empezando por las historias actualizadas más
// recientemente: las que tienen capítulos nuevos quedan arriba.
func (r *Repository) List(ctx context.Context, userID int64, limit, offset int) ([]Progress, error) {
	q := progressQuery + `
		ORDER BY coalesce(s.last_chapter_at, s.published_at) DESC NULLS LAST, s.id DESC
		LIMIT $2 OFFSET $3`
	list, err := r.queryProgress(ctx, q, userID, limit, offset)
	if err != nil {
		return nil, fmt.Errorf("listar la biblioteca: %w", err)
	}
	return list, nil
}

// Latest devuelve la historia de la biblioteca que el lector abrió más recientemente o, si no
// empezó ninguna, la última que guardó. pending es cuántas historias empezadas de la biblioteca
// tienen capítulos sin leer, ella incluida (la ventana de la función se calcula antes del
// LIMIT, sobre toda la biblioteca). ok es false si no hay ninguna historia que mostrar.
func (r *Repository) Latest(ctx context.Context, userID int64) (p Progress, pending int, ok bool, err error) {
	const q = `SELECT ` + progressColumns + `,
			count(*) FILTER (WHERE p.story_id IS NOT NULL AND unread.n > 0) OVER ()` + progressFrom + `
		ORDER BY p.updated_at DESC NULLS LAST, i.added_at DESC, s.id DESC
		LIMIT 1`
	var row progressRow
	err = r.db.QueryRow(ctx, q, userID).Scan(append(row.dest(), &pending)...)
	if errors.Is(err, pgx.ErrNoRows) {
		return Progress{}, 0, false, nil
	}
	if err != nil {
		return Progress{}, 0, false, fmt.Errorf("buscar la última historia leída: %w", err)
	}
	return row.progress(), pending, true, nil
}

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

// listKind es el tipo de una lista de reading_lists que maneja library: la biblioteca (lo que
// el lector sigue) o sus favoritas. Las dos son listas de sistema: como mucho una de cada tipo
// por usuario (índice reading_lists_one_system_list).
type listKind string

const (
	kindLibrary   listKind = "library"
	kindFavorites listKind = "favorites"
)

// name es el nombre de la fila de reading_lists. No se muestra (la interfaz las llama «Mi
// biblioteca» y «Favoritas» en cada idioma); solo hace falta porque name es NOT NULL y único
// por usuario.
func (k listKind) name() string {
	if k == kindFavorites {
		return "Favoritas"
	}
	return "Biblioteca"
}

// counter es la columna de stories que cuenta en cuántas listas de este tipo está la historia.
// Solo devuelve uno de estos dos nombres fijos, así que puede concatenarse a la consulta.
func (k listKind) counter() string {
	if k == kindFavorites {
		return "favorites_count"
	}
	return "library_count"
}

// Add guarda la historia en la lista kind del usuario, creando la lista si aún no la tiene
// (las favoritas, públicas; la biblioteca, privada), y suma uno a su contador en stories en
// la misma sentencia. Guardarla dos veces no es un error ni cuenta dos veces.
// ON CONFLICT … DO UPDATE (que no cambia nada) es para que RETURNING devuelva el id también
// cuando la lista ya existía; el conflicto se detecta con el índice parcial
// reading_lists_one_system_list, por eso lleva su mismo WHERE.
func (r *Repository) Add(ctx context.Context, userID, storyID int64, kind listKind) error {
	q := `
		WITH list AS (
			INSERT INTO reading_lists (user_id, name, kind, is_public) VALUES ($1, $3, $4, $5)
			ON CONFLICT (user_id, kind) WHERE kind <> 'custom' DO UPDATE SET kind = EXCLUDED.kind
			RETURNING id
		), added AS (
			INSERT INTO reading_list_items (list_id, story_id)
			SELECT id, $2 FROM list
			ON CONFLICT (list_id, story_id) DO NOTHING
			RETURNING story_id
		)
		UPDATE stories SET ` + kind.counter() + ` = ` + kind.counter() + ` + 1
		WHERE id IN (SELECT story_id FROM added)`
	if _, err := r.db.Exec(ctx, q, userID, storyID, kind.name(), string(kind), kind == kindFavorites); err != nil {
		return fmt.Errorf("añadir a la lista %s: %w", kind, err)
	}
	return nil
}

// Remove quita la historia de la lista kind del usuario y resta uno a su contador. Si no
// estaba, no hace nada. El progreso de lectura se conserva: si vuelve a guardarla en la
// biblioteca, sigue por donde iba.
func (r *Repository) Remove(ctx context.Context, userID, storyID int64, kind listKind) error {
	q := `
		WITH removed AS (
			DELETE FROM reading_list_items i USING reading_lists l
			WHERE l.id = i.list_id AND l.user_id = $1 AND l.kind = $3 AND i.story_id = $2
			RETURNING i.story_id
		)
		UPDATE stories SET ` + kind.counter() + ` = ` + kind.counter() + ` - 1
		WHERE id IN (SELECT story_id FROM removed)`
	if _, err := r.db.Exec(ctx, q, userID, storyID, string(kind)); err != nil {
		return fmt.Errorf("quitar de la lista %s: %w", kind, err)
	}
	return nil
}

// Membership dice si la historia está en la biblioteca del usuario y en sus favoritas.
func (r *Repository) Membership(ctx context.Context, userID, storyID int64) (Membership, error) {
	const q = `
		SELECT coalesce(bool_or(l.kind = 'library'), false), coalesce(bool_or(l.kind = 'favorites'), false)
		FROM reading_list_items i JOIN reading_lists l ON l.id = i.list_id
		WHERE l.user_id = $1 AND i.story_id = $2`
	var m Membership
	if err := r.db.QueryRow(ctx, q, userID, storyID).Scan(&m.InLibrary, &m.Favorite); err != nil {
		return Membership{}, fmt.Errorf("buscar en las listas: %w", err)
	}
	return m, nil
}

// FavoritesCount es cuántos lectores tienen la historia en sus favoritas.
func (r *Repository) FavoritesCount(ctx context.Context, storyID int64) (int64, error) {
	var n int64
	if err := r.db.QueryRow(ctx, `SELECT favorites_count FROM stories WHERE id = $1`, storyID).Scan(&n); err != nil {
		return 0, fmt.Errorf("contar favoritas: %w", err)
	}
	return n, nil
}

// Favorites devuelve los ids de una página de las favoritas del usuario, la última marcada
// primero. Solo las publicadas y no ocultas.
func (r *Repository) Favorites(ctx context.Context, userID int64, limit, offset int) ([]int64, error) {
	const q = `
		SELECT i.story_id
		FROM reading_lists l
			JOIN reading_list_items i ON i.list_id = l.id
			JOIN stories s ON s.id = i.story_id
		WHERE l.user_id = $1 AND l.kind = 'favorites' AND s.status <> 'draft' AND s.hidden_at IS NULL
		ORDER BY i.added_at DESC, i.story_id DESC
		LIMIT $2 OFFSET $3`
	rows, err := r.db.Query(ctx, q, userID, limit, offset)
	if err != nil {
		return nil, fmt.Errorf("listar favoritas: %w", err)
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[int64])
	if err != nil {
		return nil, fmt.Errorf("listar favoritas: %w", err)
	}
	return ids, nil
}

// FavoritesPublic dice si las favoritas del usuario salen en su perfil. Lo son hasta que él
// diga lo contrario, también antes de tener la lista.
func (r *Repository) FavoritesPublic(ctx context.Context, userID int64) (bool, error) {
	var public bool
	err := r.db.QueryRow(ctx, `SELECT is_public FROM reading_lists WHERE user_id = $1 AND kind = 'favorites'`, userID).Scan(&public)
	if errors.Is(err, pgx.ErrNoRows) {
		return true, nil
	}
	if err != nil {
		return false, fmt.Errorf("leer la visibilidad de las favoritas: %w", err)
	}
	return public, nil
}

// SetFavoritesPublic cambia si las favoritas del usuario salen en su perfil, creando la lista
// si aún no la tiene.
func (r *Repository) SetFavoritesPublic(ctx context.Context, userID int64, public bool) error {
	const q = `
		INSERT INTO reading_lists (user_id, name, kind, is_public) VALUES ($1, $2, 'favorites', $3)
		ON CONFLICT (user_id, kind) WHERE kind <> 'custom' DO UPDATE SET is_public = EXCLUDED.is_public`
	if _, err := r.db.Exec(ctx, q, userID, kindFavorites.name(), public); err != nil {
		return fmt.Errorf("cambiar la visibilidad de las favoritas: %w", err)
	}
	return nil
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
		LEFT JOIN chapters rc ON rc.id = p.chapter_id` + unreadLateral + `
	WHERE l.user_id = $1 AND l.kind = 'library' AND s.status <> 'draft' AND s.hidden_at IS NULL`

// unreadLateral calcula, para la historia s con la lectura p (puede ser NULL) y el último
// capítulo leído rc, los capítulos publicados sin leer (n), cuántos son nuevos (new) y el
// siguiente por leer (next_id, next_title). Ver progressQuery.
const unreadLateral = `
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
		) unread`

// historyQuery son las historias que el lector abrió y no tiene en su biblioteca (leídas
// recientemente), con las mismas columnas que progressColumns; added_at es su última lectura.
// No salen las suyas: las lecturas del autor no se registran.
const historyQuery = `
	SELECT p.story_id, p.updated_at, true,
		CASE WHEN rc.is_published THEN rc.id END, CASE WHEN rc.is_published THEN rc.title END,
		unread.next_id, unread.next_title, unread.n, unread.new
	FROM reading_progress p
		JOIN stories s ON s.id = p.story_id
		LEFT JOIN chapters rc ON rc.id = p.chapter_id` + unreadLateral + `
	WHERE p.user_id = $1 AND s.status <> 'draft' AND s.hidden_at IS NULL
		AND NOT EXISTS (
			SELECT 1 FROM reading_list_items li JOIN reading_lists ll ON ll.id = li.list_id
			WHERE ll.user_id = $1 AND ll.kind = 'library' AND li.story_id = p.story_id)
	ORDER BY p.updated_at DESC, p.story_id DESC
	LIMIT $2 OFFSET $3`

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

// History devuelve una página de las historias leídas recientemente que no están en la
// biblioteca, la última abierta primero (ver historyQuery).
func (r *Repository) History(ctx context.Context, userID int64, limit, offset int) ([]Progress, error) {
	list, err := r.queryProgress(ctx, historyQuery, userID, limit, offset)
	if err != nil {
		return nil, fmt.Errorf("listar historias leídas: %w", err)
	}
	return list, nil
}

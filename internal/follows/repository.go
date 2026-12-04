package follows

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
)

type Repository struct {
	db *pgxpool.Pool
}

func NewRepository(db *pgxpool.Pool) *Repository {
	return &Repository{db: db}
}

// Follow hace que followerID siga a followedID y dice si es nuevo: seguirle dos veces no es un
// error, pero la segunda vez devuelve false.
func (r *Repository) Follow(ctx context.Context, followerID, followedID int64) (bool, error) {
	const q = `INSERT INTO follows (follower_id, followed_id) VALUES ($1, $2) ON CONFLICT DO NOTHING`
	tag, err := r.db.Exec(ctx, q, followerID, followedID)
	if err != nil {
		return false, fmt.Errorf("seguir: %w", err)
	}
	return tag.RowsAffected() == 1, nil
}

// Unfollow hace que followerID deje de seguir a followedID y dice si le seguía.
func (r *Repository) Unfollow(ctx context.Context, followerID, followedID int64) (bool, error) {
	const q = `DELETE FROM follows WHERE follower_id = $1 AND followed_id = $2`
	tag, err := r.db.Exec(ctx, q, followerID, followedID)
	if err != nil {
		return false, fmt.Errorf("dejar de seguir: %w", err)
	}
	return tag.RowsAffected() == 1, nil
}

// Stats devuelve cuántos seguidores tiene followedID y si viewerID es uno de ellos (viewerID 0,
// un visitante, nunca lo es). Se cuenta al leer, con el índice follows_followed_idx, en lugar de
// guardar un contador en users.
func (r *Repository) Stats(ctx context.Context, followedID, viewerID int64) (followers int64, following bool, err error) {
	const q = `
		SELECT count(*), coalesce(bool_or(follower_id = $2), false)
		FROM follows WHERE followed_id = $1`
	if err := r.db.QueryRow(ctx, q, followedID, viewerID).Scan(&followers, &following); err != nil {
		return 0, false, fmt.Errorf("contar seguidores: %w", err)
	}
	return followers, following, nil
}

package moderation

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/diegovhdev/yortale/internal/auth"
	"github.com/jackc/pgx/v5"
)

var (
	ErrCoverChanged     = errors.New("la portada cambió desde que se abrió el formulario")
	ErrCoverUnavailable = errors.New("el servicio de imágenes no está configurado")
)

type coverDeleter interface {
	Delete(context.Context, string) error
}

// SetCoverStore conecta el mismo servicio de imágenes que usan las historias.
func (s *Service) SetCoverStore(covers coverDeleter) { s.covers = covers }

func (s *Service) RemoveCover(ctx context.Context, actor *auth.User, storyID int64, expectedURL, reason string) error {
	if actor == nil || !actor.IsStaff() {
		return ErrForbidden
	}
	reason, msg := cleanModReason(reason, "Indica por qué se retira la portada.")
	if msg != "" {
		return auth.ValidationErrors{"reason": msg}
	}
	if expectedURL == "" {
		return ErrCoverChanged
	}
	if s.covers == nil {
		return ErrCoverUnavailable
	}
	return s.store.RemoveCover(ctx, actor.ID, storyID, expectedURL, reason, func(ctx context.Context, imageURL string) error {
		deleteCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
		defer cancel()
		return s.covers.Delete(deleteCtx, imageURL)
	})
}

// RemoveCover bloquea la historia para no borrar una portada que el autor acaba de cambiar.
// Prepara primero el cambio y el historial: cualquier fallo SQL evita llamar a Cloudinary.
// Si Cloudinary falla, revierte SQL. Un fallo de COMMIT posterior a la eliminación remota
// no puede restaurar la imagen: el moderador puede reintentar (Delete es idempotente).
func (r *Repository) RemoveCover(ctx context.Context, moderatorID, storyID int64, expectedURL, reason string,
	deleteImage func(context.Context, string) error) error {
	return pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		var imageURL, title string
		var authorID int64
		err := tx.QueryRow(ctx, `SELECT coalesce(cover_url, ''), title, author_id FROM stories WHERE id=$1 FOR UPDATE`, storyID).
			Scan(&imageURL, &title, &authorID)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("buscar portada para moderar: %w", err)
		}
		if imageURL == "" {
			return ErrNoChange
		}
		if imageURL != expectedURL {
			return ErrCoverChanged
		}
		if _, err = tx.Exec(ctx, `UPDATE stories SET cover_url=NULL WHERE id=$1`, storyID); err != nil {
			return err
		}
		if err = logAction(ctx, tx, actionParams{ModeratorID: moderatorID, Action: ActionRemoveCover,
			TargetUserID: authorID, StoryID: storyID, Reason: reason,
			Details: fmt.Sprintf("Portada retirada de «%s»: %s", title, imageURL)}); err != nil {
			return err
		}
		return deleteImage(ctx, imageURL)
	})
}

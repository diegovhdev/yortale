package moderation

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/diegovhdev/yortale/internal/auth"
	"github.com/diegovhdev/yortale/internal/platform/dbtest"
)

type coverDeleteStub struct {
	calls []string
	err   error
}

func (c *coverDeleteStub) Delete(_ context.Context, url string) error {
	c.calls = append(c.calls, url)
	return c.err
}

func TestRemoveCoverIntegration(t *testing.T) {
	pool := dbtest.New(t)
	ctx := context.Background()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	migration, err := os.ReadFile("../../db/migrations/002_cover_moderation.sql")
	must(err)
	for range 2 {
		_, err = pool.Exec(ctx, string(migration))
		must(err)
	}
	author := withRole(t, pool, "autora", auth.RoleUser)
	mod := withRole(t, pool, "moderador", auth.RoleModerator)
	admin := withRole(t, pool, "admin", auth.RoleAdmin)
	const oldURL = "https://res.cloudinary.com/test/image/upload/covers/old"
	const newURL = "https://res.cloudinary.com/test/image/upload/covers/new"
	var id int64
	must(pool.QueryRow(ctx, `INSERT INTO stories (author_id,title,slug,status,cover_url) VALUES ($1,'Historia','historia','ongoing',$2) RETURNING id`, author.ID, oldURL).Scan(&id))
	repo := NewRepository(pool)
	svc := NewService(repo, nil, nil)
	remote := &coverDeleteStub{}
	svc.SetCoverStore(remote)
	assertState := func(wantURL string, wantActions int) {
		t.Helper()
		var url, status string
		var hidden bool
		var count int
		must(pool.QueryRow(ctx, `SELECT coalesce(cover_url,''),status,hidden_at IS NOT NULL FROM stories WHERE id=$1`, id).Scan(&url, &status, &hidden))
		must(pool.QueryRow(ctx, `SELECT count(*) FROM moderation_actions WHERE action='remove_cover'`).Scan(&count))
		if url != wantURL || status != "ongoing" || hidden || count != wantActions {
			t.Fatalf("estado: portada=%q, estado=%q, oculta=%v, acciones=%d", url, status, hidden, count)
		}
	}
	for _, actor := range []*auth.User{nil, author} {
		if err := svc.RemoveCover(ctx, actor, id, oldURL, "Motivo"); !errors.Is(err, ErrForbidden) {
			t.Fatalf("permisos: %v", err)
		}
	}
	for _, reason := range []string{"  ", strings.Repeat("ñ", 501)} {
		var ve auth.ValidationErrors
		if err := svc.RemoveCover(ctx, mod, id, oldURL, reason); !errors.As(err, &ve) {
			t.Fatalf("validación: %v", err)
		}
	}
	if err := svc.RemoveCover(ctx, mod, id, newURL, "Motivo"); !errors.Is(err, ErrCoverChanged) {
		t.Fatalf("portada cambiada: %v", err)
	}
	if err := svc.RemoveCover(ctx, mod, -1, oldURL, "Motivo"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("inexistente: %v", err)
	}
	// Si el historial no se puede guardar, la imagen remota no se toca.
	if err := svc.RemoveCover(ctx, &auth.User{ID: -1, Role: auth.RoleModerator}, id, oldURL, "Motivo"); err == nil {
		t.Fatal("se esperaba fallo de FK")
	}
	if len(remote.calls) != 0 {
		t.Fatal("Cloudinary se llamó antes de validar permisos, destino e historial")
	}
	assertState(oldURL, 0)
	remote.err = errors.New("servicio no disponible")
	if err := svc.RemoveCover(ctx, mod, id, oldURL, "Motivo"); err == nil {
		t.Fatal("se ocultó el fallo remoto")
	}
	assertState(oldURL, 0)
	remote.err = nil
	must(svc.RemoveCover(ctx, mod, id, oldURL, "  Imagen inapropiada\r\nconfirmada  "))
	assertState("", 1)
	actions, err := repo.Actions(ctx, ActionFilter{StoryID: id}, 10, 0)
	must(err)
	if len(actions) != 1 || actions[0].Action != ActionRemoveCover || actions[0].Reason != "Imagen inapropiada\nconfirmada" || !strings.Contains(actions[0].Details, oldURL) {
		t.Fatalf("historial: %+v", actions)
	}
	if err := svc.RemoveCover(ctx, mod, id, oldURL, "Motivo"); !errors.Is(err, ErrNoChange) {
		t.Fatalf("repetido: %v", err)
	}
	if len(remote.calls) != 2 {
		t.Fatalf("llamadas de borrado: %v", remote.calls)
	}
	// Una portada nueva se permite; un formulario viejo no puede eliminarla.
	_, err = pool.Exec(ctx, `UPDATE stories SET cover_url=$2 WHERE id=$1`, id, newURL)
	must(err)
	if err := svc.RemoveCover(ctx, mod, id, oldURL, "Motivo"); !errors.Is(err, ErrCoverChanged) {
		t.Fatalf("formulario viejo: %v", err)
	}
	assertState(newURL, 1)
	svc.SetCoverStore(nil)
	if err := svc.RemoveCover(ctx, admin, id, newURL, "Motivo"); !errors.Is(err, ErrCoverUnavailable) {
		t.Fatalf("sin Cloudinary: %v", err)
	}
	svc.SetCoverStore(remote)
	must(svc.RemoveCover(ctx, admin, id, newURL, "Otra portada inapropiada"))
	assertState("", 2)
}

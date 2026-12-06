package moderation

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/diegovhdev/yortale/internal/auth"
	"github.com/diegovhdev/yortale/internal/stories"
)

type commentReportStore struct {
	store
	comment ReportComment
	err     error
	saved   []ReportParams
}

func (s *commentReportStore) ReportableComment(context.Context, int64) (ReportComment, error) {
	return s.comment, s.err
}

func (s *commentReportStore) CreateReport(_ context.Context, p ReportParams) error {
	s.saved = append(s.saved, p)
	return nil
}

type commentReportStories struct {
	storyFinder
	story stories.Story
	err   error
}

func (s commentReportStories) Visible(context.Context, *auth.User, int64) (stories.Story, error) {
	return s.story, s.err
}

func TestCommentReportPermissions(t *testing.T) {
	reader := &auth.User{ID: 1}
	otherID := int64(2)
	now := time.Now()
	for _, tc := range []struct {
		name       string
		viewer     *auth.User
		authorID   *int64
		status     string
		hiddenAt   *time.Time
		commentErr error
		storyErr   error
		want       error
	}{
		{name: "comentario ajeno en historia propia", viewer: reader, authorID: &otherID},
		{name: "autor del comentario eliminado", viewer: reader},
		{name: "sin sesión", authorID: &otherID, want: ErrForbidden},
		{name: "comentario propio", viewer: reader, authorID: &reader.ID, want: ErrOwnContent},
		{name: "historia borrador", viewer: reader, status: stories.StatusDraft, want: ErrNotFound},
		{name: "historia oculta", viewer: reader, hiddenAt: &now, want: ErrNotFound},
		{name: "comentario no reportable", viewer: reader, commentErr: ErrNotFound, want: ErrNotFound},
		{name: "historia no visible", viewer: reader, storyErr: stories.ErrNotFound, want: ErrNotFound},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := &commentReportStore{comment: ReportComment{ID: 30, StoryID: 10, ChapterID: 20,
				ChapterTitle: "Uno", AuthorID: tc.authorID, Body: "Texto"}, err: tc.commentErr}
			finder := commentReportStories{story: stories.Story{ID: 10, AuthorID: reader.ID,
				Status: tc.status, HiddenAt: tc.hiddenAt}, err: tc.storyErr}
			svc := NewService(repo, finder, nil)
			target, err := svc.Report(context.Background(), tc.viewer, ReportInput{CommentID: 30, Reason: "spam"})
			if !errors.Is(err, tc.want) {
				t.Fatalf("error = %v; esperado %v", err, tc.want)
			}
			if tc.want != nil {
				if len(repo.saved) != 0 {
					t.Fatal("se guardó un reporte sin permiso")
				}
				return
			}
			if target.CommentBody != "Texto" || target.URL() != "/comments/30" || len(repo.saved) != 1 {
				t.Fatalf("destino o guardado inesperado: %+v, %+v", target, repo.saved)
			}
			p := repo.saved[0]
			if p.StoryID != 10 || p.ChapterID != 20 || p.CommentID != 30 || p.ReporterID != reader.ID {
				t.Fatalf("contexto incorrecto: %+v", p)
			}
		})
	}
}

func TestCommentReportValidation(t *testing.T) {
	for _, tc := range []struct {
		name, reason, details, field string
		storyID, chapterID           int64
		wrongTarget                  bool
	}{
		{name: "spam", reason: "spam"},
		{name: "plagio", reason: "plagiarism"},
		{name: "acoso", reason: "harassment"},
		{name: "inapropiado", reason: "inappropriate"},
		{name: "otro sin detalles", reason: ReasonOther},
		{name: "motivo obligatorio", field: "reason"},
		{name: "motivo inválido", reason: "aburrido", field: "reason"},
		{name: "1000 caracteres Unicode", reason: "spam", details: strings.Repeat("ñ", 1000)},
		{name: "1001 caracteres", reason: "spam", details: strings.Repeat("ñ", 1001), field: "details"},
		{name: "normalizar detalles", reason: "spam", details: "  texto\r\nnuevo  "},
		{name: "historia manipulada", reason: "spam", storyID: 99, wrongTarget: true},
		{name: "capítulo manipulado", reason: "spam", chapterID: 99, wrongTarget: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := &commentReportStore{comment: ReportComment{ID: 30, StoryID: 10, ChapterID: 20}}
			svc := NewService(repo, commentReportStories{story: stories.Story{ID: 10, Status: "ongoing"}}, nil)
			_, err := svc.Report(context.Background(), &auth.User{ID: 1}, ReportInput{
				CommentID: 30, StoryID: tc.storyID, ChapterID: tc.chapterID, Reason: tc.reason, Details: tc.details,
			})
			var verrs auth.ValidationErrors
			switch {
			case tc.wrongTarget:
				if !errors.Is(err, ErrNotFound) {
					t.Fatalf("destino manipulado: %v", err)
				}
			case tc.field != "":
				if !errors.As(err, &verrs) || verrs[tc.field] == "" {
					t.Fatalf("se esperaba error en %s: %v", tc.field, err)
				}
			default:
				if err != nil || len(repo.saved) != 1 {
					t.Fatalf("reporte válido: %v, %+v", err, repo.saved)
				}
				want := strings.TrimSpace(strings.ReplaceAll(tc.details, "\r\n", "\n"))
				if repo.saved[0].Details != want {
					t.Fatalf("detalles = %q; esperado %q", repo.saved[0].Details, want)
				}
			}
			if (tc.wrongTarget || tc.field != "") && len(repo.saved) != 0 {
				t.Fatal("se guardó un reporte inválido")
			}
		})
	}
}

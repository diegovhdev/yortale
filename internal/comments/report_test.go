package comments

import (
	"bytes"
	"context"
	"strings"
	"testing"
	"time"

	"github.com/diegovhdev/yortale/internal/auth"
	"github.com/diegovhdev/yortale/internal/stories"
)

func TestReportLinkVisibility(t *testing.T) {
	reader := &auth.User{ID: 1}
	other := int64(2)
	now := time.Now()
	for _, tc := range []struct {
		name                                             string
		viewer                                           *auth.User
		author                                           *int64
		deleted, draft, unpublished, hidden, reply, want bool
	}{
		{name: "ajeno", viewer: reader, author: &other, want: true},
		{name: "respuesta", viewer: reader, author: &other, reply: true, want: true},
		{name: "cuenta eliminada", viewer: reader, want: true},
		{name: "propio", viewer: reader, author: &reader.ID},
		{name: "visitante", author: &other},
		{name: "borrado", viewer: reader, author: &other, deleted: true},
		{name: "historia borrador", viewer: reader, author: &other, draft: true},
		{name: "capítulo borrador", viewer: reader, author: &other, unpublished: true},
		{name: "historia oculta", viewer: reader, author: &other, hidden: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := Scope{Viewer: tc.viewer, Story: stories.Story{ID: 10, AuthorID: 1, Status: "ongoing"},
				Chapter: stories.Chapter{ID: 20, IsPublished: !tc.unpublished}}
			if tc.draft {
				s.Story.Status = stories.StatusDraft
			}
			if tc.hidden {
				s.Story.HiddenAt = &now
			}
			c := Comment{ID: 30, StoryID: 10, ChapterID: 20, UserID: tc.author, Deleted: tc.deleted, Body: "Texto"}
			if tc.reply {
				c.ParentID = &other
			}
			var out bytes.Buffer
			if err := Article(s, c).Render(context.Background(), &out); err != nil {
				t.Fatal(err)
			}
			if got := strings.Contains(out.String(), ">Reportar</a>"); got != tc.want {
				t.Fatalf("enlace visible = %v; esperado %v", got, tc.want)
			}
			if tc.want && !strings.Contains(out.String(), "/reports/new?story=10&amp;chapter=20&amp;comment=30") {
				t.Fatal("el enlace no identifica el comentario y su contexto")
			}
		})
	}
}

package home

import (
	"testing"
	"time"

	"github.com/diegovhdev/yortale/internal/library"
	"github.com/diegovhdev/yortale/internal/stories"
	"github.com/diegovhdev/yortale/web/components"
)

func TestAgo(t *testing.T) {
	now := time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)
	tests := []struct {
		d    time.Duration
		want string
	}{
		{30 * time.Second, "ahora"},
		{5 * time.Minute, "hace 5 min"},
		{3 * time.Hour, "hace 3 h"},
		{30 * time.Hour, "hace 1 día"},
		{3 * 24 * time.Hour, "hace 3 días"},
		{40 * 24 * time.Hour, "hace 1 mes"},
		{100 * 24 * time.Hour, "hace 3 meses"},
		{400 * 24 * time.Hour, "hace más de un año"},
	}
	for _, tt := range tests {
		if got := ago(now.Add(-tt.d), now); got != tt.want {
			t.Errorf("ago(-%v) = %q, se esperaba %q", tt.d, got, tt.want)
		}
	}
}

func TestReadingWindow(t *testing.T) {
	story := stories.Story{ID: 7, Slug: "el-faro", Title: "El faro"}
	ch := func(id int64, title string) *library.ChapterRef { return &library.ChapterRef{ID: id, Title: title} }
	chapterURL := func(id int64) string { return stories.Chapter{ID: id}.URL(story) }

	tests := []struct {
		name                            string
		progress                        library.Progress
		others                          int
		url, chapter, status, kind, go_ string
		othersText                      string
	}{
		{
			name:     "sin empezar",
			progress: library.Progress{Next: ch(1, "Uno"), Unread: 2},
			url:      chapterURL(1), status: "Sin empezar", go_: "Empezar →",
		},
		{
			name:     "con capítulos nuevos",
			progress: library.Progress{Started: true, LastRead: ch(1, "Uno"), Next: ch(2, "Dos"), Unread: 2, New: 2},
			others:   1,
			url:      chapterURL(2), chapter: "Uno", status: "2 nuevos", kind: components.StatusNew, go_: "Seguir →",
			othersText: "Y 1 historia más con capítulos sin leer",
		},
		{
			name:     "sin leer pero no nuevos",
			progress: library.Progress{Started: true, LastRead: ch(1, "Uno"), Next: ch(2, "Dos"), Unread: 3},
			others:   2,
			url:      chapterURL(2), chapter: "Uno", status: "3 sin leer", kind: components.StatusUnread, go_: "Seguir →",
			othersText: "Y 2 historias más con capítulos sin leer",
		},
		{
			name:     "al día",
			progress: library.Progress{Started: true, LastRead: ch(3, "Tres")},
			url:      chapterURL(3), chapter: "Tres", status: "Al día", kind: components.StatusDone,
		},
		{
			name:     "sin capítulos publicados",
			progress: library.Progress{},
			url:      story.URL(), status: "Sin empezar",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l := readingWindow(library.Entry{Story: story, Progress: tt.progress}, tt.others)
			got := []string{l.Story.URL, l.Chapter, l.Status, l.StatusKind, l.Action, l.Others}
			want := []string{tt.url, tt.chapter, tt.status, tt.kind, tt.go_, tt.othersText}
			for i := range got {
				if got[i] != want[i] {
					t.Errorf("campo %d = %q, se esperaba %q", i, got[i], want[i])
				}
			}
		})
	}
}

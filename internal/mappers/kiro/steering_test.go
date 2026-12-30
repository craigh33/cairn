package kiro_test

import (
	"testing"

	"github.com/craigh33/cairn/internal/mappers/kiro"
)

func TestMode(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, fields string
		invalid      bool
	}{
		{"implicit", "title: Example", false},
		{"always", "inclusion: always", false},
		{"blank", "inclusion:", true},
		{"empty", "inclusion: ''", true},
		{"null", "inclusion: null", true},
		{"missing pattern", "inclusion: fileMatch", true},
		{"null pattern", "inclusion: fileMatch\nfileMatchPattern: null", true},
		{"pattern without inclusion", "fileMatchPattern: null", true},
		{"manual with pattern", "inclusion: manual\nfileMatchPattern: '*.go'", true},
		{"auto with pattern", "inclusion: auto\nname: demo\ndescription: Release\nfileMatchPattern: '*.go'", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			mode, err := kiro.Mode("demo.md", []byte("---\n"+tc.fields+"\n---\nBody."))
			if (err != nil) != tc.invalid || mode.Mode != "" || mode.Selector != "" {
				t.Fatalf("unexpected activation %+v, error %v", mode, err)
			}
		})
	}
}

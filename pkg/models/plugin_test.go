package models_test

import (
	"testing"

	"github.com/craigh33/cairn/pkg/models"
)

func TestValidRepository(t *testing.T) {
	t.Parallel()
	for _, repo := range []string{"team/standards", "git@github.com:team/go.git", "https://code.example.com/org/go", "local:demo", "ssh://git@code.example/go/repo"} {
		if !models.ValidRepository(repo) {
			t.Errorf("rejected %s", repo)
		}
	}
	for _, repo := range []string{"../bad", "https://user@code.example/go", "/tmp/absolute", "https://git.example/repo?token=foo", "file:///root", "ext::bad", "a/b/c"} {
		if models.ValidRepository(repo) {
			t.Errorf("accepted %s", repo)
		}
	}
}

func TestValidRef(t *testing.T) {
	t.Parallel()
	for _, s := range []string{"--upload-pack", "bad..ref", "bad\x00", "ref.lock", "dev~2", "bad@{1}", "/main"} {
		if models.ValidRef(s) {
			t.Errorf("accepted %s", s)
		}
	}
	if !models.ValidRef("refs/heads/feat/a") {
		t.Fatal("valid ref rejected")
	}
}

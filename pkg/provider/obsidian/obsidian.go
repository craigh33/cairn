// Package obsidian reads an explicit selection of local Markdown notes.
package obsidian

import (
	"bytes"
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"

	"go.yaml.in/yaml/v3"

	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/service"
)

const (
	// Tool identifies an Obsidian note.
	Tool           = "obsidian"
	markdownFormat = "markdown"
	maxNote        = 256 << 10
	maxBytes       = 32 << 20
	maxFiles       = 2048
	unavailable    = "selected Obsidian folder unavailable"
	missing        = "missing, moved or unreadable"
	ignored        = "excluded folder, link or unsupported file"
)

// Preview lists eligible files and counts exclusions without recording rejected names.
type Preview struct {
	Files      []models.File
	Skipped    map[string]int
	Duplicates map[string]bool
	Missing    int
}

func excluded(name string) bool {
	switch strings.ToLower(name) {
	case "trash", "attachments", "node_modules", "$recycle.bin", "cvs":
		return true
	}
	return strings.HasPrefix(name, ".") || strings.IndexFunc(name, unicode.IsControl) >= 0
}

// CheckFolder rejects hidden and reserved trees, even when selected directly.
func CheckFolder(dir string) error {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return errors.New(unavailable)
	}
	dir = abs
	for cur := dir; cur != filepath.Dir(cur); cur = filepath.Dir(cur) {
		if excluded(filepath.Base(cur)) {
			return errors.New("choose a visible folder outside configuration, attachments and trash")
		}
	}
	return nil
}

// Scan walks only on explicit review. A non-nil selection reads just those paths.
func Scan(ctx context.Context, dir string, selection []string) (Preview, error) {
	if err := CheckFolder(dir); err != nil {
		return Preview{}, err
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return Preview{}, errors.New(unavailable)
	}
	defer root.Close()
	p := Preview{Skipped: map[string]int{}, Duplicates: map[string]bool{}}
	titles := map[string]bool{}
	size := 0
	add := func(name string) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		f, reason := read(root, name)
		if reason != "" {
			p.Skipped[reason]++
			if reason == missing {
				p.Missing++
			}
			return nil
		}
		size += len(f.Data)
		if size > maxBytes || len(p.Files) >= maxFiles {
			return errors.New("select a smaller Obsidian folder (maximum 32 MiB or 2048 notes)")
		}
		title := strings.ToLower(path.Base(name))
		if titles[title] {
			p.Duplicates[title] = true
		}
		titles[title] = true
		p.Files = append(p.Files, f)
		return nil
	}
	if selection == nil {
		err = walk(ctx, root, &p, add)
		return p, err
	}
	for _, name := range selection {
		if err = add(name); err != nil {
			return Preview{}, err
		}
	}
	return p, ctx.Err()
}

func walk(ctx context.Context, root *os.Root, p *Preview, add func(string) error) error {
	return fs.WalkDir(root.FS(), ".", func(name string, d fs.DirEntry, err error) error {
		switch {
		case ctx.Err() != nil:
			return ctx.Err()
		case err != nil:
			if name == "." {
				return errors.New(unavailable)
			}
			p.Skipped[missing]++
		case name == ".":
			return nil
		case excluded(d.Name()) || d.Type()&fs.ModeSymlink != 0:
			p.Skipped[ignored]++
			if d.IsDir() {
				return fs.SkipDir
			}
		case !d.IsDir():
			return add(name)
		}
		return nil
	})
}

func read(root *os.Root, name string) (models.File, string) {
	if !models.ValidPath(name) || !strings.EqualFold(path.Ext(name), ".md") {
		return models.File{}, ignored
	}
	cur := ""
	for part := range strings.SplitSeq(name, "/") {
		cur = path.Join(cur, part)
		if excluded(part) {
			return models.File{}, ignored
		}
		info, err := root.Lstat(filepath.FromSlash(cur))
		if err != nil {
			return models.File{}, missing
		}
		if info.Mode()&fs.ModeSymlink != 0 || cur == name && !info.Mode().IsRegular() {
			return models.File{}, ignored
		}
	}
	f, err := root.Open(filepath.FromSlash(name))
	if err != nil {
		return models.File{}, missing
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxNote+1))
	if err != nil {
		return models.File{}, missing
	}
	file := models.File{Path: name, Data: data}
	switch {
	case len(data) > maxNote:
		return models.File{}, "larger than 256 KiB"
	case !utf8.Valid(data) || bytes.IndexFunc(data, unsafeControl) >= 0:
		return models.File{}, "binary or invalid UTF-8"
	case service.Sensitive(file) || service.Sensitive(models.File{Data: []byte(name)}):
		return models.File{}, "potentially sensitive"
	}
	body, ok := Body(string(data))
	if !ok {
		return models.File{}, "invalid YAML properties"
	}
	if strings.TrimSpace(body) == "" {
		return models.File{}, "empty body"
	}
	return file, ""
}

func unsafeControl(r rune) bool {
	return unicode.IsControl(r) && r != '\t' && r != '\r' && r != '\n'
}

// Body removes a leading YAML property block without interpreting any values as instructions.
func Body(raw string) (string, bool) {
	text := strings.TrimPrefix(raw, "\ufeff")
	line, rest, _ := strings.Cut(text, "\n")
	if strings.TrimSpace(line) != "---" {
		return text, true
	}
	for tail := rest; tail != ""; {
		line, next, _ := strings.Cut(tail, "\n")
		if strings.TrimSpace(line) == "---" && strings.HasPrefix(line, "---") {
			var properties map[string]any
			if yaml.Unmarshal([]byte(rest[:len(rest)-len(tail)]), &properties) != nil {
				return "", false
			}
			return next, true
		}
		tail = next
	}
	return "", false
}

// Memory keeps raw Markdown inactive. Agent search requires an independent local grant.
func Memory(source string, scope models.Scope, file models.File) models.Memory {
	id := models.StableID(Tool, scope, source+"\x00"+file.Path)
	return models.Memory{Entry: models.Entry{
		ID: id, Kind: models.Note, Scope: scope, Path: scope.Prefix() + "/notes/obsidian/" + id + ".md",
		Source: models.Origin{Tool: Tool, Format: markdownFormat}, Targets: []string{Tool},
		Extensions: map[string]string{"native.path": file.Path},
	}, Content: string(file.Data)}
}

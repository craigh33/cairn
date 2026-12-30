package claude

import (
	"bytes"
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/craigh33/cairn/internal/filesystem"
	mapper "github.com/craigh33/cairn/internal/mappers/claude"
	"github.com/craigh33/cairn/pkg/models"
)

const indexFile = "MEMORY.md"

// Topics inspects one explicitly selected memory directory and logical project.
// Index diagnostics are separate so even an empty directory can report missing topics.
func (p Provider) Topics(ctx context.Context, project string) ([]models.Artifact, []string, error) {
	result, err := p.topics(ctx, project, false)
	return result.items, result.warnings, err
}

// SyncTopics reads inactive Markdown notes including standalone index prose.
// It counts and skips links, unreadable files, invalid text and files over 1 MiB.
func (p Provider) SyncTopics(ctx context.Context, project string) ([]models.Artifact, int, error) {
	result, err := p.topics(ctx, project, true)
	return result.items, result.skipped, err
}

type topicScan struct {
	indexInfo fs.FileInfo
	items     []models.Artifact
	warnings  []string
	skipped   int
}

func (p Provider) topics(ctx context.Context, project string, automatic bool) (topicScan, error) {
	if err := ctx.Err(); err != nil {
		return topicScan{}, err
	}
	if !models.ValidName(project) {
		return topicScan{}, errors.New("memory directory requires a logical project")
	}
	dir, err := filepath.Abs(p.root)
	if p.root == "" || err != nil || !safeDirectory(dir) {
		return topicScan{}, errors.New("select an explicit memory directory")
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return topicScan{}, errors.New("cannot open memory directory")
	}
	defer root.Close()
	entries, err := fs.ReadDir(root.FS(), ".")
	if err != nil {
		return topicScan{}, errors.New("cannot list memory topics")
	}
	var scan topicScan
	scope := models.Scope{Project: project}
	links, err := scan.index(root, scope, automatic)
	if err != nil {
		return topicScan{}, err
	}
	links = resolveIndexLinks(root, entries, links)
	for _, entry := range entries {
		if err := ctx.Err(); err != nil {
			return topicScan{}, err
		}
		name := entry.Name()
		if entry.IsDir() || name == indexFile || !strings.HasSuffix(name, ".md") {
			continue
		}
		data, err := scan.readTopic(root, name, automatic)
		switch {
		case err != nil && !automatic:
			return topicScan{}, err
		case err != nil:
			scan.skipped++
		case data != nil:
			scan.items = append(scan.items, mapper.Topic(name, scope, data, links[name]))
			delete(links, name)
		}
	}
	if len(links) > 0 {
		scan.warnings = append(scan.warnings, "Missing topics referenced by MEMORY.md.")
	}
	return scan, nil
}

// Resolve spelling variants only when both names identify the same
// regular file. Distinct case-sensitive topics keep their own link status.
func resolveIndexLinks(root *os.Root, entries []fs.DirEntry, links map[string]bool) map[string]bool {
	if len(links) == 0 {
		return links
	}
	resolved := make(map[string]bool, len(links))
	names := make(map[string][]string)
	for _, entry := range entries {
		if name := entry.Name(); strings.HasSuffix(name, ".md") {
			key := filesystem.PortablePathKey(name)
			names[key] = append(names[key], name)
		}
	}
	for link := range links {
		aliases := names[filesystem.PortablePathKey(link)]
		resolved[link] = true
		if len(aliases) == 0 || len(aliases) == 1 && aliases[0] == link || !models.ValidPath(link) {
			continue
		}
		info, err := root.Lstat(link)
		if err != nil || !info.Mode().IsRegular() {
			continue
		}
		delete(resolved, link)
		for _, name := range aliases {
			if actual, e := root.Lstat(name); e == nil && os.SameFile(info, actual) {
				resolved[name] = true
			}
		}
	}
	return resolved
}

func (s *topicScan) index(root *os.Root, scope models.Scope, automatic bool) (map[string]bool, error) {
	data, err := s.readTopic(root, indexFile, automatic)
	if errors.Is(err, fs.ErrNotExist) {
		s.warnings = append(s.warnings, "No MEMORY.md index.")
		return map[string]bool{}, nil
	}
	if err != nil {
		if !automatic {
			return nil, err
		}
		s.skipped++
		return map[string]bool{}, nil
	}
	refs := mapper.ParseIndex(data)
	if refs.Prose && !automatic {
		s.warnings = append(s.warnings, "Select a reviewed Markdown excerpt for standalone index text.")
	}
	if refs.Prose && automatic && indexHasText(data) {
		item := mapper.Topic(indexFile, scope, data, false)
		item.Warnings = nil
		s.items = append(s.items, item)
	}
	return refs.Links, nil
}

// Headings and lists of links alone are navigation, not standalone notes.
func indexHasText(data []byte) bool {
	link := regexp.MustCompile(`!?\[[^\]]*\]\([^)]*\)`)
	for line := range strings.SplitSeq(string(data), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "#") {
			continue
		}
		if strings.Trim(link.ReplaceAllString(line, ""), " \t-+*0123456789.)") != "" {
			return true
		}
	}
	return false
}

func (s *topicScan) readTopic(root *os.Root, name string, automatic bool) ([]byte, error) {
	if !models.ValidPath(name) || !utf8.ValidString(name) {
		return nil, errors.New("invalid topic name")
	}
	info, err := root.Lstat(name)
	if errors.Is(err, fs.ErrNotExist) && name == indexFile {
		return nil, fs.ErrNotExist
	}
	if err != nil {
		return nil, errors.New("unreadable topic")
	}
	if name == indexFile {
		s.indexInfo = info
	} else if s.indexInfo != nil && os.SameFile(info, s.indexInfo) {
		return nil, nil
	}
	if info.Mode()&fs.ModeSymlink != 0 {
		return nil, errors.New("refusing linked memory topic")
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New("expected regular file")
	}
	file, err := root.Open(name)
	if err != nil {
		return nil, errors.New("unreadable topic")
	}
	defer file.Close()
	if opened, statErr := file.Stat(); statErr != nil || !os.SameFile(opened, info) {
		return nil, errors.New("topic changed while opening")
	}
	const limit = 1 << 20
	var reader io.Reader = file
	if automatic {
		reader = io.LimitReader(file, limit+1)
	}
	data, err := io.ReadAll(reader)
	if err != nil {
		return nil, errors.New("unreadable topic")
	}
	if automatic &&
		(len(data) > limit || !utf8.Valid(data) || bytes.IndexByte(data, 0) >= 0 || len(bytes.TrimSpace(data)) == 0) {
		return nil, errors.New("expected a non-empty text note up to 1 MiB")
	}
	return data, nil
}

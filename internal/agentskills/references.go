package agentskills

import (
	"errors"
	"net/url"
	"path"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/text"

	"github.com/craigh33/cairn/pkg/models"
)

// ValidateReferences checks local Markdown links against the supplied files alone.
func ValidateReferences(files []models.File) error {
	entries := map[string]bool{".": true}
	for _, file := range files {
		if !models.ValidPath(file.Path) || entries[file.Path] {
			return errors.New("duplicate or unsafe skill asset")
		}
		for name := file.Path; name != "."; name = path.Dir(name) {
			entries[name] = true
		}
	}
	parser := goldmark.New().Parser()
	for _, file := range files {
		if !strings.EqualFold(path.Ext(file.Path), ".md") {
			continue
		}
		doc := parser.Parse(text.NewReader(file.Data))
		err := ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
			if !entering {
				return ast.WalkContinue, nil
			}
			var dest []byte
			switch node := n.(type) {
			case *ast.Link:
				dest = node.Destination
			case *ast.Image:
				dest = node.Destination
			default:
				return ast.WalkContinue, nil
			}
			if err := checkReference(entries, path.Dir(file.Path), string(dest)); err != nil {
				return ast.WalkStop, err
			}
			return ast.WalkContinue, nil
		})
		if err != nil {
			return err
		}
	}
	return nil
}

func checkReference(entries map[string]bool, base, link string) error {
	target, err := url.Parse(link)
	if err != nil {
		return errors.New("invalid skill reference")
	}
	switch target.Scheme {
	case "https", "http", "mailto":
		return nil
	case "":
	default:
		return errors.New("review non-portable skill reference")
	}
	if target.Host != "" || path.IsAbs(target.Path) || strings.Contains(target.Path, "\\") {
		return errors.New("skill link points outside the bundle")
	}
	if !entries[path.Join(base, target.Path)] {
		return errors.New("skill references a missing or external asset")
	}
	return nil
}

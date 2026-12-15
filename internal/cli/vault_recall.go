package cli

import (
	"context"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/craigh33/cairn/internal/config"
	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/provider/obsidian"
)

type vaultRecall struct {
	prefs      config.Settings
	connection config.Vault
	allowed    map[string]string
}

func approvedVault(prefs config.Settings, w Workspace, action string) vaultRecall {
	if action != cmdSearch {
		return vaultRecall{}
	}
	v, err := prefs.Vault()
	if err != nil || w.Repo == "" || v.Repository != w.Repo || v.Project == "" || v.Project != w.Project ||
		v.Storage != prefs.StorageID() {
		return vaultRecall{}
	}
	allowed := map[string]string{}
	for _, name := range v.Notes {
		id := vaultMemory(v, models.File{Path: name}).ID
		allowed[id] = name
	}
	return vaultRecall{prefs: prefs, connection: v, allowed: allowed}
}

// search exposes only exact, still-current imports. Never follow renamed paths,
// expose an edited private copy, or make a vault note eligible for correction.
func (r vaultRecall) search(ctx context.Context, n models.Memory, query string) (string, bool) {
	name, ok := r.allowed[n.ID]
	if !ok || n.Extensions["native.path"] != name || !slices.Equal(n.Targets, []string{obsidian.Tool}) {
		return "", false
	}
	body, valid := obsidian.Body(n.Content)
	if !valid {
		return "", false
	}
	text := excerpt(visibleText(body), query)
	if text == "" {
		return "", false
	}
	v := r.connection
	v.Notes = []string{name}
	preview, err := scanConnection(ctx, r.prefs, v)
	if err != nil || len(preview.Files) != 1 || string(preview.Files[0].Data) != n.Content {
		return "", false
	}
	return text, true
}

func visibleText(body string) string {
	var b strings.Builder
	inComment := false
	for line := range strings.SplitSeq(body, "\n") {
		// Track comment delimiters even on discarded property lines. A
		// comment may span lines or split a field name from its value.
		var visible strings.Builder
		for rest := line; ; {
			part, tail, found := strings.Cut(rest, "%%")
			if !inComment {
				visible.WriteString(part)
			}
			if !found {
				break
			}
			rest, inComment = tail, !inComment
		}
		if !strings.Contains(line, "::") && !strings.Contains(visible.String(), "::") {
			b.WriteString(visible.String())
			b.WriteByte('\n')
		}
	}
	return strings.TrimSpace(b.String())
}

func excerpt(body, query string) string {
	const limit = 1024
	const leadingContext = 256
	if utf8.RuneCountInString(query) > limit {
		return ""
	}
	lower := strings.ToLower(body)
	i := strings.Index(lower, strings.ToLower(query))
	if i < 0 {
		return ""
	}
	text := []rune(body)
	padding := min(leadingContext, limit-utf8.RuneCountInString(query))
	start := max(0, utf8.RuneCountInString(lower[:i])-padding)
	return string(text[start:min(len(text), start+limit)])
}

func (r vaultRecall) candidate(
	ctx context.Context,
	n models.Memory,
	scope models.Scope,
	query string,
) (models.Memory, bool) {
	if n.Source.Tool == obsidian.Tool {
		text, ok := r.search(ctx, n, query)
		if !ok {
			return models.Memory{}, false
		}
		n.Content, n.Targets = text, nil
	}
	return n, eligibleMemory(n, scope)
}

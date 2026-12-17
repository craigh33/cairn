package service_test

import (
	"encoding/json"
	"math"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/craigh33/cairn/pkg/service"
)

func TestDefaultsRequireExplicitCheckoutAndProvider(t *testing.T) {
	t.Parallel()
	var d service.Defaults
	var rules service.Preferences
	const plain = "Include test results"
	const local = "Include the integration test results"
	if err := d.Change("", "add", "", plain, nil); err != nil {
		t.Fatal(err)
	}
	id := d.Items[0].ID
	if uuid.Validate(id) != nil || d.Revision != 1 || len(d.Items[0].Projects) != 0 {
		t.Fatal(d)
	}
	private := d
	recipients := []string{"claude", "codex"}
	if err := d.Change("a", "use", id, "", recipients); err != nil {
		t.Fatal(err)
	}
	recipients[0] = "antigravity"
	if err := d.Change("b", "use", id, local, []string{"codex"}); err != nil {
		t.Fatal(err)
	}
	checkDefaultDelivery(t, d, plain, local)
	if len(private.Items[0].Projects) != 0 {
		t.Fatal("changed the earlier snapshot")
	}
	before := d
	if err := d.Change("a", "use", id, "", []string{"antigravity"}); err != nil {
		t.Fatal(err)
	}
	if got, _ := rules.WithDefaults(d, "a", "claude"); got != "" {
		t.Fatal("replacing recipients kept the old approval")
	}
	if err := d.Change("b", "off", id, "", nil); err != nil {
		t.Fatal(err)
	}
	if _, ok := d.Items[0].Projects["b"]; ok || len(d.Items[0].Projects) != 1 ||
		before.Items[0].Projects["b"].Text != local || !slices.Equal(before.Items[0].Projects["a"].Targets, []string{"claude", "codex"}) {
		t.Fatal(d, before)
	}
	if err := d.Change("", "edit", id, "Use concise examples", nil); err != nil ||
		d.Items[0].ID != id || len(d.Items[0].Projects) != 0 || d.Revision != 6 {
		t.Fatal(err, d)
	}
	if err := d.Change("", "remove", id, "", nil); err != nil || d.Revision != 7 || len(d.Items) != 0 {
		t.Fatal(err, d)
	}
}

func checkDefaultDelivery(t *testing.T, d service.Defaults, plain, local string) {
	t.Helper()
	var rules service.Preferences
	for _, c := range []struct {
		binding, tool, want string
	}{
		{"a", "claude", plain}, {"a", "codex", plain}, {"a", "antigravity", ""},
		{"b", "codex", local}, {"b", "claude", ""}, {"elsewhere", "codex", ""}, {"", "codex", ""},
	} {
		got, overflow := rules.WithDefaults(d, c.binding, c.tool)
		if overflow || (c.want == "" && got != "") || (c.want != "" && !strings.HasSuffix(got, "\n- "+c.want)) {
			t.Error(c, got, overflow)
		}
		if strings.Count(got, "\n- ") > 1 {
			t.Fatal("another rule escaped its approval")
		}
	}
}

func TestDefaultsRejectInvalidChangesAtomically(t *testing.T) {
	t.Parallel()
	var d service.Defaults
	if err := d.Change("", "add", "", "Short summaries", nil); err != nil {
		t.Fatal(err)
	}
	id := d.Items[0].ID
	tools := []string{"codex"}
	if err := d.Change("a", "use", id, "Two lines", tools); err != nil {
		t.Fatal(err)
	}
	before, err := json.Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	for _, bad := range []struct {
		binding, action, id, text string
		tools                     []string
	}{
		{"", "add", "", "short SUMMARIES", nil},
		{"", "add", "", "Hello", tools},
		{"", "add", "", "", nil},
		{"", "edit", id, "invalid\ntext", nil},
		{"", "edit", id, "Use /home/test/notes", nil},
		{"", "remove", "unknown", "", nil},
		{"", "unexpected", id, "", nil},
		{"", "use", id, "", tools},
		{"/unsafe", "use", id, "", tools},
		{"a", "use", id, "", nil},
		{"a", "use", id, "   ", tools},
		{"a", "use", id, "Use password here", tools},
		{"a", "use", id, strings.Repeat("x", 321), tools},
		{"a", "use", id, "", []string{"claude", "claude"}},
		{"a", "use", id, "", []string{"cursor"}},
		{"", "off", id, "", nil},
		{"b", "off", id, "", nil},
	} {
		if d.Change(bad.binding, bad.action, bad.id, bad.text, bad.tools) == nil {
			t.Error("invalid decision accepted", bad.action)
		}
		after, encodeErr := json.Marshal(d)
		if encodeErr != nil || string(before) != string(after) {
			t.Fatal("failed change modified private defaults", bad.action, encodeErr)
		}
	}
}

func TestDefaultsValidateStoredState(t *testing.T) {
	t.Parallel()
	var missing *service.Defaults
	if missing.Check() == nil || missing.Change("", "add", "", "Hello", nil) == nil {
		t.Fatal("accepted nil defaults")
	}
	item := service.Default{ID: "one", Text: "Include sources"}
	limit := service.Defaults{Revision: math.MaxInt64, Items: []service.Default{item}}
	if limit.Change("", "remove", item.ID, "", nil) == nil || limit.Revision != math.MaxInt64 {
		t.Fatal("revision wrapped")
	}
	for _, bad := range []service.Defaults{
		{Revision: -1},
		{Revision: 1, Items: nil},
		{Items: []service.Default{item}},
		{Revision: 1, Items: []service.Default{item, item}},
		{Revision: 1, Items: []service.Default{{ID: "bad/id", Text: item.Text}}},
		{Revision: 1, Items: []service.Default{{ID: "one", Text: "Use a token"}}},
	} {
		if bad.Check() == nil {
			t.Errorf("accepted invalid defaults %+v", bad)
		}
	}
	for _, approvals := range []map[string]service.DefaultUse{
		{"a": {}},
		{"a": {Targets: []string{"cursor"}}},
		{"a": {Targets: []string{"claude", "claude"}}},
		{"a": {Targets: []string{"codex"}, Text: "secret"}},
		{"": {Targets: []string{"codex"}}},
		{"/a": {Targets: []string{"codex"}}},
	} {
		item.Projects = approvals
		d := service.Defaults{Revision: 1, Items: []service.Default{item}}
		if d.Check() == nil {
			t.Fatal("accepted invalid project approval")
		}
	}
	item.Projects = map[string]service.DefaultUse{}
	for i := range 257 {
		item.Projects[strconv.Itoa(i)] = service.DefaultUse{Targets: []string{"codex"}}
	}
	d := service.Defaults{Revision: 1, Items: []service.Default{item}}
	if d.Check() == nil {
		t.Fatal("project limit ignored")
	}
}

func TestDefaultsProjectPriorityAndBudget(t *testing.T) {
	t.Parallel()
	const budget = 2048
	rules := fullProjectRules(t)
	prefix := rules.Context("codex")
	full := strings.Repeat("x", budget-len(prefix)-len("\n- "))
	tools := []string{"codex", "claude"}
	var d service.Defaults
	for i, text := range []string{rules.Items[0].Text, full, "Keep it short"} {
		if err := d.Change("a", "add", "", text, nil); err != nil {
			t.Fatal(err)
		}
		if err := d.Change("a", "use", d.Items[i].ID, "", tools); err != nil {
			t.Fatal(err)
		}
		got, over := rules.WithDefaults(d, "a", "codex")
		want := prefix
		if i > 0 {
			want += "\n- " + full
		}
		if got != want || over != (i == 2) || len(got) > budget {
			t.Fatal("unexpected delivered text or overflow", i, len(got), over)
		}
	}
	if got, over := rules.WithDefaults(d, "a", "claude"); over || !strings.Contains(got, rules.Items[0].Text) ||
		!strings.HasSuffix(got, "Keep it short") {
		t.Fatal("unrelated project rules used the available budget", over)
	}
	if err := d.Change("a", "use", d.Items[1].ID, full+"x", tools); err != nil {
		t.Fatal(err)
	}
	got, over := rules.WithDefaults(d, "a", "codex")
	if !over || got != prefix+"\n- Keep it short" || rules.Context("codex") != prefix {
		t.Fatal("lost project context or truncated a rule", over)
	}
}

func TestOmittedDefaultsMatchDelivery(t *testing.T) {
	t.Parallel()
	rules := fullProjectRules(t)
	large := strings.Repeat("More tests. ", 20) + "Details."
	tools := []string{"codex", "claude"}
	var d service.Defaults
	for i, override := range []string{strings.ToUpper(rules.Items[0].Text), large, large, "Short."} {
		if err := d.Change("", "add", "", "Default "+strconv.Itoa(i), nil); err != nil {
			t.Fatal(err)
		}
		if err := d.Change("here", "use", d.Items[i].ID, override, tools); err != nil {
			t.Fatal(err)
		}
	}
	want := []string{d.Items[1].ID, d.Items[2].ID}
	if got := rules.OmittedDefaults(d, "here", "codex"); !slices.Equal(got, want) {
		t.Fatal("expected both approvals sharing the omitted wording", got)
	}
	if got, over := rules.WithDefaults(d, "here", "codex"); !over || got != rules.Context("codex")+"\n- Short." {
		t.Fatal("a duplicate or oversized default displaced a smaller rule")
	}
	if len(rules.OmittedDefaults(d, "here", "claude")) != 0 || len(rules.OmittedDefaults(d, "other", "codex")) != 0 {
		t.Fatal("overflow leaked across agents or checkouts")
	}
}

func TestDefaultsApprovalLimit(t *testing.T) {
	t.Parallel()
	var d service.Defaults
	for i := range 7 {
		if err := d.Change("", "add", "", strings.Repeat("a", 310)+strconv.Itoa(i), nil); err != nil {
			t.Fatal(err)
		}
		rev := d.Revision
		err := d.Change("a", "use", d.Items[i].ID, "", []string{"codex"})
		if (err != nil) != (i == 6) {
			t.Fatal("wrong budget check", i, err)
		}
		if err != nil && (d.Revision != rev || len(d.Items[i].Projects) != 0) {
			t.Fatal("overflow persisted an unreviewed approval")
		}
	}
	id := d.Items[6].ID
	if err := d.Change("b", "use", id, "", []string{"codex"}); err != nil {
		t.Fatal(err)
	}
	if err := d.Change("a", "use", id, d.Items[0].Text, []string{"codex"}); err != nil {
		t.Fatal("duplicate alternate used extra budget", err)
	}
}

func fullProjectRules(t *testing.T) service.Preferences {
	t.Helper()
	var rules service.Preferences
	for i := range 6 {
		if added, err := rules.Suggest("claude", strings.Repeat("á", 150)+strconv.Itoa(i)); err != nil || !added {
			t.Fatal(err)
		}
		if err := rules.Review(rules.Items[i].ID, "approve", "codex"); err != nil {
			t.Fatal(err)
		}
	}
	return rules
}

func BenchmarkDefaultsCheck(b *testing.B) {
	for _, mode := range []string{"shared", "alternate", "alternateDistinct"} {
		b.Run(mode, func(b *testing.B) {
			d := benchmarkDefaultsCatalog(mode)
			for b.Loop() {
				if err := d.Check(); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func benchmarkDefaultsCatalog(mode string) service.Defaults {
	d := service.Defaults{Revision: 1}
	for i := range 64 {
		name := strconv.Itoa(i)
		item := service.Default{ID: name, Text: "Test case " + name, Projects: map[string]service.DefaultUse{}}
		for j := range 256 {
			key := strconv.Itoa(j)
			use := service.DefaultUse{Targets: service.ProjectAgents()}
			if mode != "shared" {
				use.Text = "Summary " + name + "-" + key
			}
			if mode == "alternateDistinct" {
				key = name + "-" + key
				use.Text += strings.Repeat("á", 150)
			}
			item.Projects[key] = use
		}
		d.Items = append(d.Items, item)
	}
	return d
}

func TestDefaultsRespectProjectWording(t *testing.T) {
	t.Parallel()
	var d service.Defaults
	rules := service.Preferences{Revision: 1, Items: []service.Preference{
		{ID: "private", Source: "codex", Text: "Use short bullets", Targets: []string{"claude"}},
		{ID: "here", Source: "claude", Text: "Prefer Go", Targets: []string{"codex"}},
	}}
	for i, text := range []string{"PREFER GO", "use short bullets"} {
		if err := d.Change("", "add", "", text, nil); err != nil {
			t.Fatal(err)
		}
		if err := d.Change("one", "use", d.Items[i].ID, "", []string{"codex"}); err != nil {
			t.Fatal(err)
		}
	}
	got, over := rules.WithDefaults(d, "one", "codex")
	if over || got != rules.Context("codex")+"\n- use short bullets" {
		t.Fatal("repeated project text or suppressed an independently approved recipient")
	}
}

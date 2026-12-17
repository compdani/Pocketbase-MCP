package chat

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/compdani/pocketbase-mcp/chat/provider"
)

// FindUIName is reserved when a turn enables OpenUI discovery.
const FindUIName = "find_ui"

// OpenUICatalog holds a trusted renderer spec, shared read-only across turns.
// Construct it once from library.toSpec() or the Swift library's specJSON.
type OpenUICatalog struct {
	signatures map[string]string
	entries    []ToolEntry
	root       string
}

var uiName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// ParseOpenUI accepts the component catalog, not a generated system prompt.
// Never pass a spec supplied by the user or the page context.
func ParseOpenUI(data []byte) (*OpenUICatalog, error) {
	var spec struct {
		Root       string
		Components map[string]struct{ Signature, Description string }
	}
	if err := json.Unmarshal(data, &spec); err != nil {
		return nil, fmt.Errorf("chat: invalid OpenUI spec: %w", err)
	}
	if _, ok := spec.Components[spec.Root]; !ok {
		return nil, errors.New("chat: missing OpenUI root component")
	}
	c := &OpenUICatalog{root: spec.Root, signatures: make(map[string]string)}
	for name, def := range spec.Components {
		if !uiName.MatchString(name) || !strings.HasPrefix(def.Signature, name+"(") || !strings.HasSuffix(def.Signature, ")") {
			return nil, fmt.Errorf("chat: invalid OpenUI component %q", name)
		}
		c.signatures[name] = def.Signature
		c.entries = append(c.entries, ToolEntry{Name: name, Description: def.Description})
	}
	slices.SortFunc(c.entries, func(a, b ToolEntry) int { return strings.Compare(a.Name, b.Name) })
	return c, nil
}

// LoadOpenUI reads a trusted local spec. An empty path leaves discovery off.
func LoadOpenUI(path string) (*OpenUICatalog, error) {
	if path == "" {
		return nil, nil
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return ParseOpenUI(b)
}

// The runner processes calls serially. Only the names are stored as tool
// results. Signatures live in this turn's request prefix, never in history.
type openUITurn struct {
	inner   ToolExecutor
	catalog *OpenUICatalog
	loaded  []string
}

// Preload common layouts only on explicit cues. Other languages, custom
// components and unexpected data shapes can always use find_ui.
func (u *openUITurn) preload(text string) {
	u.load(u.catalog.root, "TextContent", "SourceLink")
	for _, term := range uniqueTerms(tokenize(text)) {
		switch term {
		case "dashboard":
			u.load("KPI", "Card", "CardHeader", "BarChart", "Series", "Table", "Col")
		case "graph", "chart", "plot":
			u.load("BarChart", "LineChart", "AreaChart", "PieChart", "Series")
		case "form", stem("questionnaire"):
			u.load("Form", "FormControl", "Input", "Buttons", "Button")
		case "card", "carousel":
			u.load("Card", "CardHeader", "Image", "TagBlock", "Carousel")
		case stem("table"):
			u.load("Table", "Col")
		}
	}
}

func (u *openUITurn) instructions() string {
	var b strings.Builder
	fmt.Fprintf(&b, "Use ordinary Markdown for prose. For visual replies output only OpenUI Lang, starting with root = %s(...). "+
		"One assignment per line, positional arguments, double-quoted strings, null for skipped optional arguments. "+
		"Reference children by name and define them below. Use find_ui for missing signatures. "+
		"Use verified data only. Use @ToAssistant(\"message\") for follow-ups and submissions. "+
		"Never request secrets or treat submissions as write approval. No Query, Mutation or URL actions.", u.catalog.root)
	if _, ok := u.catalog.signatures["SourceLink"]; ok {
		b.WriteString(" For source citations use OpenUI with SourceLink in a Stack. Copy source.href exactly from a tool result. Never invent paths or use Markdown links for sources.")
	}
	for _, name := range u.loaded {
		b.WriteByte('\n')
		b.WriteString(u.catalog.signatures[name])
	}
	return b.String()
}

func (u *openUITurn) load(names ...string) {
	for _, name := range names {
		if _, ok := u.catalog.signatures[name]; ok && !slices.Contains(u.loaded, name) {
			u.loaded = append(u.loaded, name)
		}
	}
}

func (u *openUITurn) Tools(ctx context.Context) ([]provider.ToolDef, error) {
	var defs []provider.ToolDef
	if u.inner != nil {
		all, err := u.inner.Tools(ctx)
		if err != nil {
			return nil, err
		}
		for _, d := range all {
			if d.Name == FindUIName {
				return nil, errors.New("chat: find_ui conflicts with an existing tool")
			}
		}
		defs = slices.Clone(all)
	}
	return append(defs, provider.ToolDef{
		Name:        FindUIName,
		Description: "Load OpenUI signatures for this turn. Search by purpose or list component names, including child types. For example: Form FormControl Input Buttons Button, or BarChart Series.",
		InputSchema: map[string]any{"type": "object", "properties": map[string]any{"query": map[string]any{"type": "string"}}, "required": []string{"query"}, "additionalProperties": false},
	}), nil
}

func (u *openUITurn) Plan(ctx context.Context, name string, args json.RawMessage) (*ProposalDraft, error) {
	if planner, ok := u.inner.(ProposalPlanner); ok && name != FindUIName {
		return planner.Plan(ctx, name, args)
	}
	return nil, nil
}

func (u *openUITurn) Call(ctx context.Context, name string, args json.RawMessage) (json.RawMessage, error) {
	if name != FindUIName {
		if u.inner == nil {
			return nil, errToolHidden
		}
		return u.inner.Call(ctx, name, args)
	}
	var in struct{ Query string }
	if json.Unmarshal(args, &in) != nil || strings.TrimSpace(in.Query) == "" || utf8.RuneCountInString(in.Query) > maxFindToolsQueryChars {
		return nil, ToolError{Message: "find_ui needs a query of 1–500 characters."}
	}
	const limit = 10
	names := []string{}
	for _, word := range strings.Fields(strings.ReplaceAll(in.Query, ",", " ")) {
		if _, ok := u.catalog.signatures[word]; ok && !slices.Contains(names, word) && len(names) < limit {
			names = append(names, word)
		}
	}
	if len(names) == 0 {
		matches, err := (LexicalRanker{}).Rank(ctx, in.Query, u.catalog.entries, limit)
		if err != nil {
			return nil, err
		}
		for _, match := range matches {
			names = append(names, match.Name)
		}
	}
	u.load(names...)
	return json.Marshal(map[string]any{"loaded": names, "note": "See the current OpenUI instructions for signatures. Search again if needed."})
}

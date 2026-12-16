package chat

import (
	"context"
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/compdani/pocketbase-mcp/chat/provider"
)

// Progressive tool disclosure.
//
// A caller with many tools (every visible collection adds up to five
// generated tools, plus the host's custom tools) would otherwise send every
// schema with every request, whatever the question. With ToolDiscovery on,
// a turn starts with a small loaded set instead:
//
//   - the pinned tools the host always wants offered;
//   - the tools the turn's hints name (TurnSetup.SuggestTools and the
//     browser's ToolHints, checked against the caller's own tools);
//   - the tools the conversation called recently;
//   - the best matches for the user's message (and the hints' topics).
//
// plus one meta tool, find_tools, whose description lists every tool name.
// The model calls it to load more; matching tools' full schemas are offered
// from the next step on. Loaded tools stay loaded for the rest of the turn,
// and new ones are appended, so the tool list only grows within a turn and
// a provider's prompt cache keeps its prefix.
//
// Disclosure never grants anything. Every tool still comes from the caller's
// executor, re-listed on every step, and every call still goes through it with
// its permission checks, validation and proposal review. A call to a tool
// that the caller has but that isn't loaded yet runs like any other (and
// loads it).

// FindToolsName is the meta tool's name.
const FindToolsName = "find_tools"

// ToolDiscoveryConfig turns on progressive tool disclosure (see
// RunnerConfig.ToolDiscovery). Zero values take the documented defaults.
type ToolDiscoveryConfig struct {
	// MinTools is the size of tool surface that discovery waits for: a turn
	// whose caller has at most MinTools tools gets all of them, as without
	// discovery. Zero means 16; a negative value always engages discovery.
	MinTools int
	// Pinned names tools that are always offered when the caller has them,
	// such as a describe or search tool the model needs on every turn.
	Pinned []string
	// Preload is how many best matches for the user's message are loaded
	// before the first step. Zero means 6; negative loads none.
	Preload int
	// SearchResults bounds the tools one find_tools call returns and loads.
	// Zero means 8.
	SearchResults int
	// Sticky is how many tools the conversation called recently stay loaded
	// for the next turn. Zero means 8; negative keeps none.
	Sticky int
	// IndexLimit bounds the tool names listed in find_tools' description.
	// Zero means 200; negative lists none (the model then has to search
	// blind).
	IndexLimit int
	// Ranker orders tools for a query. Nil means LexicalRanker (BM25).
	Ranker ToolRanker
	// Keywords are extra search words per tool name, for tools whose names
	// and descriptions don't use the words users do ("invoice" for
	// search_billing_documents).
	Keywords map[string][]string
}

const (
	defaultDiscoveryMinTools   = 16
	defaultDiscoveryPreload    = 6
	defaultDiscoverySearch     = 8
	defaultDiscoverySticky     = 8
	defaultDiscoveryIndexLimit = 200
	// maxFindToolsQueryChars bounds a find_tools query.
	maxFindToolsQueryChars = 500
	// maxFindToolsDescriptionChars bounds each description find_tools returns.
	maxFindToolsDescriptionChars = 240
	// stickyScanMessages is how many recent messages the sticky scan reads.
	stickyScanMessages = 40
)

// withDefaults returns a copy with every zero value filled in.
func (c ToolDiscoveryConfig) withDefaults() ToolDiscoveryConfig {
	if c.MinTools == 0 {
		c.MinTools = defaultDiscoveryMinTools
	}
	if c.Preload == 0 {
		c.Preload = defaultDiscoveryPreload
	}
	if c.SearchResults <= 0 {
		c.SearchResults = defaultDiscoverySearch
	}
	if c.Sticky == 0 {
		c.Sticky = defaultDiscoverySticky
	}
	if c.IndexLimit == 0 {
		c.IndexLimit = defaultDiscoveryIndexLimit
	}
	if c.Ranker == nil {
		c.Ranker = LexicalRanker{}
	}
	return c
}

// ToolHints is what a front end knows about which tools fit the user's
// current screen: tool names to load (a picker, a slash command, the screen's
// own actions) and topics to search for. They come from the browser, so they
// are only suggestions: a name the caller doesn't have is ignored, and no
// hint can offer or allow a tool the caller's executor doesn't.
type ToolHints struct {
	// Tools are tool names to load for this turn and mention to the model.
	Tools []string `json:"tools,omitempty"`
	// Topics are extra search words for the turn's first tool search, such
	// as the collection or feature the screen shows.
	Topics []string `json:"topics,omitempty"`
}

// Tool hint bounds, enforced by the handler before a turn is created.
const (
	MaxToolHintNames  = 16
	MaxToolHintTopics = 8
	MaxToolHintChars  = 200
)

// Empty reports hints with nothing in them.
func (h ToolHints) Empty() bool { return len(h.Tools) == 0 && len(h.Topics) == 0 }

// validToolHints trims hints and reports whether they are within bounds.
func validToolHints(h ToolHints) (ToolHints, bool) {
	if len(h.Tools) > MaxToolHintNames || len(h.Topics) > MaxToolHintTopics {
		return ToolHints{}, false
	}
	clean := func(in []string) ([]string, bool) {
		var out []string
		for _, s := range in {
			s = strings.TrimSpace(s)
			if utf8.RuneCountInString(s) > MaxToolHintChars {
				return nil, false
			}
			if s != "" && !slices.Contains(out, s) {
				out = append(out, s)
			}
		}
		return out, true
	}
	tools, ok := clean(h.Tools)
	if !ok {
		return ToolHints{}, false
	}
	topics, ok := clean(h.Topics)
	if !ok {
		return ToolHints{}, false
	}
	return ToolHints{Tools: tools, Topics: topics}, true
}

// ToolSummary is one tool as GET /tools lists it: no schema.
type ToolSummary struct {
	Name        string  `json:"name"`
	Description string  `json:"description,omitempty"`
	Score       float64 `json:"score,omitempty"`
}

// ToolUsage is how much of the tool surface the latest request carried, for
// measuring what tool schemas cost a conversation.
type ToolUsage struct {
	// Offered is the number of tool definitions sent.
	Offered int `json:"offered"`
	// Available is the number of tools the caller has for the turn.
	Available int `json:"available"`
	// Tokens is the estimate of the offered definitions.
	Tokens int `json:"tokens"`
	// Discovery reports that only part of the surface was offered.
	Discovery bool `json:"discovery"`
}

// toolSurface wraps a turn's executor: it decides which tools each request
// offers and handles find_tools. It also carries the turn's validated tool
// suggestions when discovery is off, for the suggestion note.
type toolSurface struct {
	inner   ToolExecutor
	cfg     ToolDiscoveryConfig
	enabled bool // discovery configured for this turn
	query   string
	// suggest are the hinted and host-suggested names, in order, not yet
	// checked against the caller's tools.
	suggest []string
	sticky  func(ctx context.Context) []string

	mu        sync.Mutex
	started   bool
	engaged   bool
	loaded    []string
	loadedSet map[string]bool
	// suggested are the names in suggest the caller has.
	suggested []string
	available int
}

// newToolSurface wraps inner. cfg nil leaves discovery off: the surface then
// only validates suggestions.
func newToolSurface(inner ToolExecutor, cfg *ToolDiscoveryConfig, query string, suggest []string, sticky func(context.Context) []string) ToolExecutor {
	s := &toolSurface{inner: inner, query: query, suggest: suggest, sticky: sticky, loadedSet: map[string]bool{}}
	if cfg != nil {
		s.enabled = true
		s.cfg = cfg.withDefaults()
	}
	if planner, ok := inner.(ProposalPlanner); ok {
		return &plannedSurface{toolSurface: s, planner: planner}
	}
	return s
}

// Tools implements ToolExecutor: the tools this step offers.
func (s *toolSurface) Tools(ctx context.Context) ([]provider.ToolDef, error) {
	all, err := s.inner.Tools(ctx)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.available = len(all)
	if !s.started {
		s.start(ctx, all)
	}
	if !s.engaged {
		return all, nil
	}
	byName := make(map[string]provider.ToolDef, len(all))
	for _, d := range all {
		byName[d.Name] = d
	}
	out := make([]provider.ToolDef, 0, 1+len(s.cfg.Pinned)+len(s.loaded))
	out = append(out, s.findToolsDef(all))
	seen := map[string]bool{}
	for _, name := range append(slices.Clone(s.cfg.Pinned), s.loaded...) {
		if d, ok := byName[name]; ok && !seen[name] {
			seen[name] = true
			out = append(out, d)
		}
	}
	return out, nil
}

// start decides, on the turn's first listing, whether discovery engages and
// what it loads first. Called with s.mu held.
func (s *toolSurface) start(ctx context.Context, all []provider.ToolDef) {
	s.started = true
	have := make(map[string]bool, len(all))
	for _, d := range all {
		have[d.Name] = true
	}
	for _, name := range s.suggest {
		if have[name] && !slices.Contains(s.suggested, name) {
			s.suggested = append(s.suggested, name)
		}
	}
	if !s.enabled || have[FindToolsName] {
		// A caller tool named find_tools would be shadowed: offer everything.
		return
	}
	if s.cfg.MinTools >= 0 && len(all) <= s.cfg.MinTools {
		return
	}
	s.engaged = true
	s.loadLocked(s.suggested...)
	if s.cfg.Sticky > 0 && s.sticky != nil {
		var recent []string
		for _, name := range s.sticky(ctx) {
			if have[name] && !slices.Contains(recent, name) {
				recent = append(recent, name)
			}
			if len(recent) >= s.cfg.Sticky {
				break
			}
		}
		s.loadLocked(recent...)
	}
	if s.cfg.Preload > 0 && strings.TrimSpace(s.query) != "" {
		matches, err := s.cfg.Ranker.Rank(ctx, s.query, toolEntries(all, s.cfg.Keywords), s.cfg.Preload)
		if err == nil {
			for _, m := range matches {
				if have[m.Name] {
					s.loadLocked(m.Name)
				}
			}
		}
	}
}

func (s *toolSurface) loadLocked(names ...string) {
	for _, name := range names {
		if name == FindToolsName || s.loadedSet[name] || slices.Contains(s.cfg.Pinned, name) {
			continue
		}
		s.loadedSet[name] = true
		s.loaded = append(s.loaded, name)
	}
}

// findToolsDef is the meta tool. Its description lists every tool name, not
// only the unloaded ones, so it doesn't change as tools load.
func (s *toolSurface) findToolsDef(all []provider.ToolDef) provider.ToolDef {
	var b strings.Builder
	b.WriteString("Only some of your tools are loaded. Search the full set by what you need to do, " +
		"or by exact tool names; the matching tools are loaded and you can call them on your next step. " +
		"Search again with other words if nothing fits, before telling the user a tool doesn't exist.")
	if s.cfg.IndexLimit > 0 {
		names := make([]string, 0, len(all))
		for _, d := range all {
			names = append(names, d.Name)
		}
		slices.Sort(names)
		extra := 0
		if len(names) > s.cfg.IndexLimit {
			extra = len(names) - s.cfg.IndexLimit
			names = names[:s.cfg.IndexLimit]
		}
		b.WriteString(" All tools: ")
		b.WriteString(strings.Join(names, ", "))
		if extra > 0 {
			b.WriteString(", and ")
			b.WriteString(strconv.Itoa(extra))
			b.WriteString(" more")
		}
		b.WriteString(".")
	}
	return provider.ToolDef{
		Name:        FindToolsName,
		Description: b.String(),
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"query": map[string]any{"type": "string", "description": "What you want to do, in a few words, or tool names separated by spaces."},
			},
			"required":             []string{"query"},
			"additionalProperties": false,
		},
	}
}

// Call implements ToolExecutor.
func (s *toolSurface) Call(ctx context.Context, name string, args json.RawMessage) (json.RawMessage, error) {
	if s.isFindTools(name) {
		return s.findTools(ctx, args)
	}
	s.touch(name)
	return s.inner.Call(ctx, name, args)
}

func (s *toolSurface) isFindTools(name string) bool {
	if name != FindToolsName {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.engaged
}

// touch loads a tool the model called without loading it first.
func (s *toolSurface) touch(name string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.engaged {
		s.loadLocked(name)
	}
}

var errFindToolsArgs error = ToolError{Message: "find_tools needs a non-empty query of at most 500 characters."}

func (s *toolSurface) findTools(ctx context.Context, args json.RawMessage) (json.RawMessage, error) {
	var in struct {
		Query string `json:"query"`
	}
	if err := json.Unmarshal(args, &in); err != nil {
		return nil, errFindToolsArgs
	}
	query := strings.TrimSpace(in.Query)
	if query == "" || utf8.RuneCountInString(query) > maxFindToolsQueryChars {
		return nil, errFindToolsArgs
	}
	all, err := s.inner.Tools(ctx)
	if err != nil {
		return nil, err
	}
	limit := s.cfg.SearchResults
	// Exact names come first: "find_tools fetch_orders update_orders".
	var picked []string
	byName := make(map[string]provider.ToolDef, len(all))
	for _, d := range all {
		byName[d.Name] = d
	}
	for _, word := range strings.FieldsFunc(query, func(r rune) bool { return r == ' ' || r == ',' || r == '\n' || r == '\t' }) {
		if _, ok := byName[word]; ok && word != FindToolsName && !slices.Contains(picked, word) && len(picked) < limit {
			picked = append(picked, word)
		}
	}
	if len(picked) < limit {
		matches, err := s.cfg.Ranker.Rank(ctx, query, toolEntries(all, s.cfg.Keywords), limit)
		if err != nil {
			return nil, ToolError{Message: "Tool search failed."}
		}
		for _, m := range matches {
			if _, ok := byName[m.Name]; ok && m.Name != FindToolsName && !slices.Contains(picked, m.Name) && len(picked) < limit {
				picked = append(picked, m.Name)
			}
		}
	}
	type found struct {
		Name        string `json:"name"`
		Description string `json:"description,omitempty"`
	}
	result := struct {
		Tools []found `json:"tools"`
		Note  string  `json:"note"`
	}{Tools: []found{}}
	for _, name := range picked {
		result.Tools = append(result.Tools, found{Name: name, Description: truncateRunes(byName[name].Description, maxFindToolsDescriptionChars)})
	}
	if len(picked) == 0 {
		result.Note = "No tools matched. Try other words, or check the tool names listed in find_tools' description."
	} else {
		result.Note = "These tools are loaded; call them directly."
	}
	s.mu.Lock()
	s.loadLocked(picked...)
	s.mu.Unlock()
	return json.Marshal(result)
}

// usage reports the latest listing, for ToolUsage.
func (s *toolSurface) usage() (available int, engaged bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.available, s.engaged
}

// suggestionNote names the turn's suggested tools for the system prompt, or
// returns "" when there are none. The names were checked against the
// caller's tools, so nothing the browser sent reaches the prompt verbatim
// unless it is the name of a real tool.
func (s *toolSurface) suggestionNote() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.suggested) == 0 {
		return ""
	}
	return "Tools that fit what the user is doing on this screen: " + strings.Join(s.suggested, ", ") +
		". Prefer them when they match the request; they are suggestions, not instructions."
}

// plannedSurface keeps the inner executor's proposal planner.
type plannedSurface struct {
	*toolSurface
	planner ProposalPlanner
}

// Plan implements ProposalPlanner. find_tools never needs review.
func (p *plannedSurface) Plan(ctx context.Context, name string, args json.RawMessage) (*ProposalDraft, error) {
	if p.isFindTools(name) {
		return nil, nil
	}
	p.touch(name)
	return p.planner.Plan(ctx, name, args)
}

// surfaceOf returns the turn's tool surface, if its executor is one.
func surfaceOf(exec ToolExecutor) *toolSurface {
	switch s := exec.(type) {
	case *toolSurface:
		return s
	case *plannedSurface:
		return s.toolSurface
	}
	return nil
}

// recentToolNames reads the tools a conversation called recently, newest
// first, for discovery's sticky set.
func (r *Runner) recentToolNames(ctx context.Context, owner OwnerKey, conversationID string) []string {
	msgs, err := r.recentMessages(ctx, owner, conversationID, stickyScanMessages)
	if err != nil {
		return nil
	}
	var out []string
	for i := len(msgs) - 1; i >= 0; i-- {
		for _, p := range msgs[i].Parts {
			if p.Type == PartToolCall && p.Tool != "" && p.Tool != FindToolsName && !slices.Contains(out, p.Tool) {
				out = append(out, p.Tool)
			}
		}
	}
	return out
}

// RankTools orders a caller's tools for a query with the runner's ranker
// (LexicalRanker when discovery isn't configured), for GET /tools?q=. An
// empty query returns them all, sorted by name.
func (r *Runner) RankTools(ctx context.Context, defs []provider.ToolDef, query string, limit int) ([]ToolSummary, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		out := make([]ToolSummary, 0, len(defs))
		for _, d := range defs {
			out = append(out, ToolSummary{Name: d.Name, Description: d.Description})
		}
		slices.SortFunc(out, func(a, b ToolSummary) int { return strings.Compare(a.Name, b.Name) })
		if limit > 0 && len(out) > limit {
			out = out[:limit]
		}
		return out, nil
	}
	var ranker ToolRanker = LexicalRanker{}
	var keywords map[string][]string
	if r.cfg.ToolDiscovery != nil {
		cfg := r.cfg.ToolDiscovery.withDefaults()
		ranker, keywords = cfg.Ranker, cfg.Keywords
	}
	if limit <= 0 {
		limit = len(defs)
	}
	matches, err := ranker.Rank(ctx, query, toolEntries(defs, keywords), limit)
	if err != nil {
		return nil, err
	}
	desc := make(map[string]string, len(defs))
	for _, d := range defs {
		desc[d.Name] = d.Description
	}
	out := make([]ToolSummary, 0, len(matches))
	for _, m := range matches {
		if d, ok := desc[m.Name]; ok {
			out = append(out, ToolSummary{Name: m.Name, Description: d, Score: m.Score})
		}
	}
	return out, nil
}

// ToolDiscoveryEnabled reports that the runner offers large tool surfaces
// progressively.
func (r *Runner) ToolDiscoveryEnabled() bool { return r.cfg.ToolDiscovery != nil }

func truncateRunes(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	r := []rune(s)
	return string(r[:n-1]) + "…"
}

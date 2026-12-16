package chat

import (
	"context"
	"math"
	"sort"
	"strings"
	"unicode"

	"github.com/compdani/pocketbase-mcp/chat/provider"
)

// ToolEntry is one tool as a ToolRanker sees it: its name, description,
// the words of its input schema (property names, their descriptions and enum
// values) and the host's extra keywords. It never carries the schema itself.
type ToolEntry struct {
	Name        string
	Description string
	// SchemaTerms are the words of the tool's input schema.
	SchemaTerms []string
	// Keywords are ToolDiscovery.Keywords for this tool.
	Keywords []string
}

// ToolMatch is one ranked tool.
type ToolMatch struct {
	Name  string
	Score float64
}

// ToolRanker ranks a caller's tools for a query, best first. It returns at
// most limit matches and leaves out tools that don't match at all. It only
// orders tools the runner already resolved for the caller: whatever it
// returns, a tool outside tools is never offered.
//
// The built-in LexicalRanker (BM25) is the default. A host with an embedding
// model can implement a semantic or hybrid ranker here, typically by blending
// its own scores with LexicalRanker's.
type ToolRanker interface {
	Rank(ctx context.Context, query string, tools []ToolEntry, limit int) ([]ToolMatch, error)
}

// LexicalRanker ranks tools with BM25 over their name, keywords, description
// and schema words. Name and keyword matches weigh more than description
// matches. It has no state and no dependencies.
type LexicalRanker struct{}

// Field weights: a term in a tool's name says more than one in its prose.
const (
	weightName        = 3.0
	weightKeyword     = 2.0
	weightDescription = 1.0
	weightSchema      = 0.5
	bm25K1            = 1.2
	bm25B             = 0.75
)

// Rank implements ToolRanker.
func (LexicalRanker) Rank(_ context.Context, query string, tools []ToolEntry, limit int) ([]ToolMatch, error) {
	terms := uniqueTerms(tokenize(query))
	if len(terms) == 0 || len(tools) == 0 || limit <= 0 {
		return nil, nil
	}
	type doc struct {
		tf  map[string]float64
		len float64
	}
	docs := make([]doc, len(tools))
	df := make(map[string]int)
	total := 0.0
	for i, t := range tools {
		tf := make(map[string]float64)
		add := func(words []string, w float64) {
			for _, term := range words {
				tf[term] += w
			}
		}
		add(tokenize(t.Name), weightName)
		for _, k := range t.Keywords {
			add(tokenize(k), weightKeyword)
		}
		add(tokenize(t.Description), weightDescription)
		for _, s := range t.SchemaTerms {
			add(tokenize(s), weightSchema)
		}
		length := 0.0
		for term, n := range tf {
			length += n
			df[term]++
		}
		docs[i] = doc{tf: tf, len: length}
		total += length
	}
	avg := total / float64(len(docs))
	if avg == 0 {
		avg = 1
	}
	n := float64(len(docs))
	var out []ToolMatch
	for i, d := range docs {
		score := 0.0
		for _, term := range terms {
			f := d.tf[term]
			if f == 0 {
				continue
			}
			idf := math.Log(1 + (n-float64(df[term])+0.5)/(float64(df[term])+0.5))
			score += idf * (f * (bm25K1 + 1)) / (f + bm25K1*(1-bm25B+bm25B*d.len/avg))
		}
		if score > 0 {
			out = append(out, ToolMatch{Name: tools[i].Name, Score: score})
		}
	}
	sort.SliceStable(out, func(a, b int) bool {
		if out[a].Score != out[b].Score {
			return out[a].Score > out[b].Score
		}
		return out[a].Name < out[b].Name
	})
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

// toolEntries builds the ranker's view of defs.
func toolEntries(defs []provider.ToolDef, keywords map[string][]string) []ToolEntry {
	out := make([]ToolEntry, 0, len(defs))
	for _, d := range defs {
		e := ToolEntry{Name: d.Name, Description: d.Description, Keywords: keywords[d.Name]}
		schemaTerms(d.InputSchema, 0, &e.SchemaTerms)
		out = append(out, e)
	}
	return out
}

// maxSchemaDepth bounds how deep schemaTerms walks a schema.
const maxSchemaDepth = 4

// schemaTerms collects property names, descriptions and string enum values.
func schemaTerms(schema map[string]any, depth int, out *[]string) {
	if schema == nil || depth > maxSchemaDepth {
		return
	}
	if d, ok := schema["description"].(string); ok && depth > 0 {
		*out = append(*out, d)
	}
	switch enum := schema["enum"].(type) {
	case []string:
		*out = append(*out, enum...)
	case []any:
		for _, v := range enum {
			if s, ok := v.(string); ok {
				*out = append(*out, s)
			}
		}
	}
	if props, ok := schema["properties"].(map[string]any); ok {
		names := make([]string, 0, len(props))
		for name := range props {
			names = append(names, name)
		}
		sort.Strings(names)
		for _, name := range names {
			*out = append(*out, name)
			if sub, ok := props[name].(map[string]any); ok {
				schemaTerms(sub, depth+1, out)
			}
		}
	}
	if items, ok := schema["items"].(map[string]any); ok {
		schemaTerms(items, depth+1, out)
	}
}

// stopwords are left out of queries and documents: they match everything.
var stopwords = map[string]bool{
	"a": true, "an": true, "and": true, "are": true, "as": true, "at": true,
	"be": true, "by": true, "can": true, "do": true, "for": true, "from": true,
	"how": true, "i": true, "in": true, "is": true, "it": true, "me": true,
	"my": true, "of": true, "on": true, "or": true, "please": true, "the": true,
	"this": true, "to": true, "use": true, "want": true, "what": true,
	"with": true, "you": true, "your": true, "one": true, "all": true,
	"record": true, "records": true, "tool": true, "tools": true,
}

// tokenize splits text into lowercase terms: on anything that isn't a letter
// or digit, on underscores and on camelCase boundaries, then folds plurals.
func tokenize(text string) []string {
	var (
		out  []string
		word []rune
	)
	flush := func() {
		if len(word) == 0 {
			return
		}
		lower := strings.ToLower(string(word))
		word = word[:0]
		if stopwords[lower] {
			return
		}
		term := stem(lower)
		if len(term) < 2 || stopwords[term] {
			return
		}
		out = append(out, term)
	}
	var prev rune
	for _, r := range text {
		switch {
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			if unicode.IsUpper(r) && unicode.IsLower(prev) {
				flush()
			}
			word = append(word, r)
		default:
			flush()
		}
		prev = r
	}
	flush()
	return out
}

// stem folds the commonest English inflections, so "listings", "listing"
// and "list" meet, as do "create", "created" and "creating". It is
// deliberately crude: queries and tools both go through it, so it only has to
// be consistent, not correct.
func stem(term string) string {
	switch {
	case len(term) > 4 && strings.HasSuffix(term, "ies"):
		term = term[:len(term)-3] + "y"
	case len(term) > 4 && (strings.HasSuffix(term, "sses") || strings.HasSuffix(term, "xes") || strings.HasSuffix(term, "ches") || strings.HasSuffix(term, "shes")):
		term = term[:len(term)-2]
	case len(term) > 3 && strings.HasSuffix(term, "s") && !strings.HasSuffix(term, "ss") && !strings.HasSuffix(term, "us"):
		term = term[:len(term)-1]
	}
	switch {
	case len(term) > 5 && strings.HasSuffix(term, "ing"):
		term = term[:len(term)-3]
	case len(term) > 4 && strings.HasSuffix(term, "ed"):
		term = term[:len(term)-2]
	}
	if len(term) > 4 && strings.HasSuffix(term, "e") {
		term = term[:len(term)-1]
	}
	return term
}

func uniqueTerms(terms []string) []string {
	seen := make(map[string]bool, len(terms))
	out := terms[:0:0]
	for _, t := range terms {
		if !seen[t] {
			seen[t] = true
			out = append(out, t)
		}
	}
	return out
}

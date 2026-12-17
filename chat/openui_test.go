package chat

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/compdani/pocketbase-mcp/chat/provider"
	"github.com/compdani/pocketbase-mcp/chat/provider/scripted"
)

func uiFixture(t *testing.T) *OpenUICatalog {
	t.Helper()
	c, err := ParseOpenUI([]byte(`{"root":"Stack","components":{
        "Stack":{"signature":"Stack(children: any[])"},
        "Form":{"signature":"Form(name: string)"},
        "Series":{"signature":"Series(category: string, values: number[])"},
        "LineChart":{"signature":"LineChart(labels: string[], series: Series[])"},
        "TransitBadge":{"signature":"TransitBadge(route: string)","description":"railway status"}
    }}`))
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestOpenUIDiscovery(t *testing.T) {
	store := NewMemStore(MemStoreOptions{})
	prov := scripted.New(
		toolCallStep(provider.ToolCall{ID: "ui1", Name: FindUIName, Arguments: json.RawMessage(`{"query":"railway"}`)}),
		textStep(`root = Stack([TransitBadge("A")])`),
		textStep("Hello"),
	)
	tools := &fakeTools{defs: catalogTools()}
	runner := mustRunner(t, RunnerConfig{Store: store, Provider: prov, Model: "m", System: "base",
		OpenUI: uiFixture(t), ToolDiscovery: &ToolDiscoveryConfig{Preload: -1}})
	owner := ownerFixture()
	conv := mustConversation(t, store, owner, "ui")
	for _, q := range []string{"Show a chart", "Hello"} {
		turn, _, err := runner.Submit(context.Background(), owner, conv.ID, q, q, tools, time.Time{})
		if err != nil {
			t.Fatal(err)
		}
		if final := awaitTerminal(t, store, owner, turn.ID); final.State != TurnStateCompleted {
			t.Fatal(final.Error)
		}
	}
	reqs := prov.Requests()
	if len(reqs) != 3 || len(tools.recorded()) != 0 {
		t.Fatal("lookup escaped runner or failed")
	}
	first := reqs[0]
	for _, name := range []string{FindToolsName, FindUIName} {
		if !slices.Contains(toolNames(first.Tools), name) {
			t.Fatal(name)
		}
	}
	if !strings.HasPrefix(first.System, "base") || !strings.Contains(first.System, "Series(") || strings.Contains(first.System, "TransitBadge(") {
		t.Fatal(first.System)
	}
	if !strings.HasPrefix(reqs[1].System, first.System) || !strings.Contains(reqs[1].System, "TransitBadge(route: string)") {
		t.Fatal(reqs[1].System)
	}
	replay, _ := json.Marshal(reqs[2])
	if strings.Contains(string(replay), "route: string") || strings.Contains(reqs[2].System, "Series(") {
		t.Fatalf("catalog leaked across turns: %s", replay)
	}
}

func TestOpenUITurnScope(t *testing.T) {
	c := uiFixture(t)
	runner := mustRunner(t, RunnerConfig{Store: NewMemStore(MemStoreOptions{}), Provider: scripted.New(), Model: "m",
		Setup: func(_ context.Context, in TurnInput) (TurnSetup, error) {
			if in.Text == "plain" {
				return TurnSetup{}, nil
			}
			return TurnSetup{OpenUI: c, Tools: func(name string) bool { return in.Text != "hidden" }}, nil
		}})
	ctx := context.Background()
	for _, q := range []string{"plain", "hidden", "form"} {
		s, err := runner.settingsFor(ctx, TurnInput{Text: q})
		if err != nil {
			t.Fatal(err)
		}
		exec := runner.turnTools(nil, ownerFixture(), "c", q, s)
		if q != "form" {
			if exec != nil || s.ui != nil {
				t.Fatal("UI enabled unexpectedly")
			}
			continue
		}
		if !strings.Contains(s.ui.instructions(), "Form(") {
			t.Fatal("form missing")
		}
		defs, err := exec.Tools(ctx)
		if err != nil || len(defs) != 1 || defs[0].Name != FindUIName {
			t.Fatal(defs, err)
		}
		for _, q := range []string{"", strings.Repeat("a", 501)} {
			args, _ := json.Marshal(map[string]string{"query": q})
			if _, err := exec.Call(ctx, FindUIName, args); err == nil {
				t.Fatal("invalid query accepted")
			}
		}
		for range 2 {
			if _, err := exec.Call(ctx, FindUIName, json.RawMessage(`{"query":"TransitBadge, Series"}`)); err != nil {
				t.Fatal(err)
			}
		}
		if strings.Count(s.ui.instructions(), "TransitBadge(") != 1 {
			t.Fatal("not deduplicated")
		}
	}
}

func TestOpenUIPlannerAndCollision(t *testing.T) {
	ctx := context.Background()
	planner := &plannerTools{fakeTools{defs: []provider.ToolDef{{Name: FindUIName}}}}
	ui := &openUITurn{catalog: uiFixture(t), inner: planner}
	if _, err := ui.Tools(ctx); err == nil {
		t.Fatal("name collision accepted")
	}
	if draft, _ := ui.Plan(ctx, "update_orders", nil); draft == nil {
		t.Fatal("lost review")
	}
	if draft, _ := ui.Plan(ctx, FindUIName, nil); draft != nil {
		t.Fatal("lookup requires review")
	}
	if _, err := ParseOpenUI([]byte(`{"root":"Unknown"}`)); err == nil {
		t.Fatal("invalid spec")
	}
}

func TestOpenUISourceLinksOptIn(t *testing.T) {
	catalog := uiFixture(t)
	turn := &openUITurn{catalog: catalog}
	turn.preload("Show campaigns")
	if strings.Contains(turn.instructions(), "SourceLink") {
		t.Fatal("advertised unregistered source links")
	}
	catalog.signatures["SourceLink"] = "SourceLink(label: string, href: string)"
	turn.preload("Show campaigns")
	got := turn.instructions()
	if !strings.Contains(got, catalog.signatures["SourceLink"]) || !strings.Contains(got, "source.href") {
		t.Fatalf("missing source link instructions: %s", got)
	}
}

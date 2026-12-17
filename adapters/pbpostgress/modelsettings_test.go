package pbpostgress

import (
	"encoding/json"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/compdani/pb-postgress/apis"
	"github.com/compdani/pb-postgress/core"

	pbmcp "github.com/compdani/pocketbase-mcp"
	"github.com/compdani/pocketbase-mcp/chat/provider/catalog"
)

func managedChatEnv(t *testing.T) *forkChatEnv {
	t.Helper()
	return newForkChatEnv(t, forkChatEnvOptions{
		enable: func(env *forkChatEnv) error {
			return env.srv.EnableChat(ChatConfig{
				CollectionPrefix: env.prefix,
				Options:          pbmcp.ChatOptions{Namespace: env.namespace, Prefix: chatTestPath},
				ManageProviders:  true,
				Providers: []catalog.Provider{{
					ID: "openai", Kind: catalog.KindOpenAI, Enabled: true, BaseURL: "https://example.invalid/v1",
					Models: []catalog.Model{{ID: "m1"}}, DefaultModel: "m1",
				}},
			})
		},
	})
}

func modelSettingsEvent(t *testing.T, app core.App) *core.ServeEvent {
	t.Helper()
	r, err := apis.NewRouter(app)
	if err != nil {
		t.Fatal(err)
	}
	return &core.ServeEvent{App: app, Router: r}
}

func TestRegisterModelSettingsAddsASettingsPage(t *testing.T) {
	env := managedChatEnv(t)
	se := modelSettingsEvent(t, env.app)
	if err := env.srv.RegisterModelSettings(se); err != nil {
		t.Fatal(err)
	}
	if len(se.UIExtensions) != 1 || se.UIExtensions[0].Name != "pbmcp-models" {
		t.Fatalf("extensions = %+v", se.UIExtensions)
	}
	script, err := fs.ReadFile(se.UIExtensions[0].FS, "main.js")
	if err != nil {
		t.Fatal(err)
	}
	// A Settings sidebar page only: not listed in the top bar's Extensions menu.
	if !strings.Contains(string(script), "app.routes.settingsPage(") ||
		strings.Contains(string(script), "inExtensions") || strings.Contains(string(script), "extensionPage(") {
		t.Fatalf("the page must be a settings page only:\n%.300s", script)
	}

	mux, err := se.Router.BuildMux()
	if err != nil {
		t.Fatal(err)
	}
	get := func(token string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, "/api/pbmcp/model-settings", nil)
		if token != "" {
			req.Header.Set("Authorization", token)
		}
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		return rec
	}
	rec := get(env.superToken)
	var cfg struct {
		ProvidersPath string `json:"providersPath"`
	}
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &cfg) != nil || cfg.ProvidersPath != chatTestPath+"/providers" {
		t.Fatalf("superuser config: %d %s", rec.Code, rec.Body.String())
	}
	if rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("config must not be cached: %v", rec.Header())
	}
	for _, token := range []string{"", env.userToken} {
		if rec := get(token); rec.Code == http.StatusOK {
			t.Fatalf("a non-superuser read the settings config: %d", rec.Code)
		}
	}

	if err := env.srv.RegisterModelSettings(se); err == nil {
		t.Fatal("a second registration must fail")
	}
}

func TestRegisterModelSettingsNeedsManagedProviders(t *testing.T) {
	for name, opts := range map[string]forkChatEnvOptions{
		"chat off":    {noEnable: true},
		"legacy chat": {},
		"static catalog": {enable: func(env *forkChatEnv) error {
			return env.srv.EnableChat(ChatConfig{
				CollectionPrefix: env.prefix,
				Options:          pbmcp.ChatOptions{Namespace: env.namespace, Prefix: chatTestPath},
				Providers: []catalog.Provider{{
					ID: "openai", Kind: catalog.KindOpenAI, Enabled: true, BaseURL: "https://example.invalid/v1",
					Models: []catalog.Model{{ID: "m1"}}, DefaultModel: "m1",
				}},
			})
		}},
	} {
		t.Run(name, func(t *testing.T) {
			env := newForkChatEnv(t, opts)
			se := modelSettingsEvent(t, env.app)
			if err := env.srv.RegisterModelSettings(se); err != nil {
				t.Fatal(err)
			}
			if len(se.UIExtensions) != 0 || se.Router.HasRoute(http.MethodGet, "/api/pbmcp/model-settings") {
				t.Fatal("the page was registered without managed providers")
			}
		})
	}
}

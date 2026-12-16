package pocketbase

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"sort"
	"strings"
	"testing"

	"ganigeorgiev.com/pocketbase/pocketbase"
	"ganigeorgiev.com/pocketbase/pocketbase/apis"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	pbmcp "github.com/compdani/pocketbase-mcp"
)

// The adapter requires the compdani/PocketBase fork, so MCP OAuth is the
// fork's own OAuth2 server ("native"). These tests run on SQLite.

func newOAuthApp(t *testing.T) core.App {
	t.Helper()
	app := pocketbase.NewWithConfig(pocketbase.Config{DefaultDataDir: t.TempDir()})
	if err := app.Bootstrap(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { app.ResetBootstrapState() })
	return app
}

func oauthCfg(mode string) pbmcp.Config {
	return pbmcp.Config{
		Path: "/mcp", AliasPaths: []string{"/sse"},
		Auth:     pbmcp.AuthConfig{Collection: "users"},
		OAuth:    pbmcp.OAuthConfig{Enabled: true, Mode: mode},
		Manifest: &pbmcp.Manifest{SchemaVersion: "1"},
	}
}

func enableNative(t *testing.T, app core.App) {
	t.Helper()
	users, err := app.FindCollectionByNameOrId("users")
	if err != nil {
		t.Fatal(err)
	}
	users.OAuth2Server = core.OAuth2ServerConfig{
		Enabled: true, CodeDuration: 600,
		Clients: []core.OAuth2ServerClient{{Id: "chatgpt-dev", Name: "ChatGPT", Secret: "dev-oauth-secret-0123456789abcdef", RedirectURIs: []string{"https://example.com/callback"}}},
	}
	if err := app.Save(users); err != nil {
		t.Fatal(err)
	}
}

func collectionNames(t *testing.T, app core.App) map[string]bool {
	t.Helper()
	cols, err := app.FindAllCollections()
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]bool{}
	for _, c := range cols {
		out[c.Name] = true
	}
	return out
}

func serveMux(t *testing.T, app core.App, srv *Server) http.Handler {
	t.Helper()
	r, err := apis.NewRouter(app)
	if err != nil {
		t.Fatal(err)
	}
	if err := srv.RegisterRoutes(r); err != nil {
		t.Fatal(err)
	}
	mux, err := r.BuildMux()
	if err != nil {
		t.Fatal(err)
	}
	return mux
}

func TestOAuthModeResolution(t *testing.T) {
	t.Run("native with the OAuth2 server off fails startup", func(t *testing.T) {
		app := newOAuthApp(t)
		if _, err := New(app, oauthCfg("native")); err == nil || !strings.Contains(err.Error(), "OAuth2Server") {
			t.Fatalf("err %v", err)
		}
	})
	t.Run("auto resolves to native and needs the OAuth2 server", func(t *testing.T) {
		app := newOAuthApp(t)
		if _, err := New(app, oauthCfg("auto")); err == nil {
			t.Fatal("expected startup error")
		}
		enableNative(t, app)
		srv, err := New(app, oauthCfg("auto"))
		if err != nil {
			t.Fatal(err)
		}
		if plan := srv.Adapter.OAuthPlan(); plan.EffectiveMode != pbmcp.OAuthModeNative || plan.Owner != "native" {
			t.Fatalf("plan %+v", plan)
		}
	})
	t.Run("module mode rejected", func(t *testing.T) {
		app := newOAuthApp(t)
		enableNative(t, app)
		if _, err := New(app, oauthCfg("module")); err == nil || !strings.Contains(err.Error(), "rejected") {
			t.Fatalf("err %v", err)
		}
	})
	t.Run("duplicate registration guard", func(t *testing.T) {
		app := newOAuthApp(t)
		enableNative(t, app)
		if _, err := New(app, oauthCfg("native")); err != nil {
			t.Fatal(err)
		}
		if _, err := New(app, oauthCfg("native")); err == nil || !strings.Contains(err.Error(), "duplicate") {
			t.Fatalf("err %v", err)
		}
	})
	t.Run("superusers collection rejected", func(t *testing.T) {
		app := newOAuthApp(t)
		cfg := oauthCfg("native")
		cfg.Auth.Collection = "_superusers"
		cfg.OAuth.Collection = "_superusers"
		if _, err := New(app, cfg); err == nil {
			t.Fatal("expected error")
		}
	})
	t.Run("external mode serves only resource metadata", func(t *testing.T) {
		app := newOAuthApp(t)
		cfg := oauthCfg("external")
		cfg.OAuth.ExternalIssuer = "https://auth.example.com"
		srv, err := New(app, cfg)
		if err != nil {
			t.Fatal(err)
		}
		rec := httptest.NewRecorder()
		serveMux(t, app, srv).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/.well-known/oauth-protected-resource/mcp", nil))
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "https://auth.example.com") {
			t.Fatalf("external metadata: %d %s", rec.Code, rec.Body.String())
		}
	})
}

func TestNativeModeAddsNoOAuthServer(t *testing.T) {
	app := newOAuthApp(t)
	enableNative(t, app)
	before := collectionNames(t, app)
	srv, err := New(app, oauthCfg("native"))
	if err != nil {
		t.Fatal(err)
	}
	mux := serveMux(t, app, srv)
	if after := collectionNames(t, app); !reflect.DeepEqual(before, after) {
		t.Fatalf("collections changed by native mode: before %v after %v", before, after)
	}
	do := func(method, path string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(method, path, strings.NewReader("")))
		return rec
	}
	for _, p := range []string{"/oauth/login", "/oauth/token", "/oauth/register"} {
		if rec := do(http.MethodGet, p); rec.Code != http.StatusNotFound {
			t.Fatalf("module route %s exists in native mode: %d", p, rec.Code)
		}
	}
	rec := do(http.MethodGet, "/.well-known/oauth-protected-resource/mcp")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "/api/collections/users/oauth2-server") {
		t.Fatalf("native resource metadata: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(http.MethodPost, "/mcp"); rec.Code != http.StatusUnauthorized || !strings.Contains(rec.Header().Get("WWW-Authenticate"), "oauth-protected-resource") {
		t.Fatalf("401 challenge: %d %q", rec.Code, rec.Header().Get("WWW-Authenticate"))
	}
}

// routeList snapshots router declarations without invoking endpoints.
func routeList(v reflect.Value, prefix string) []string {
	if v.Kind() == reflect.Interface || v.Kind() == reflect.Pointer {
		return routeList(v.Elem(), prefix)
	}
	if f := v.FieldByName("RouterGroup"); f.IsValid() {
		return routeList(f, prefix)
	}
	if f := v.FieldByName("Method"); f.IsValid() {
		return []string{f.String() + " " + prefix + v.FieldByName("Path").String()}
	}
	prefix += v.FieldByName("Prefix").String()
	var result []string
	children := v.FieldByName("children")
	for i := 0; i < children.Len(); i++ {
		result = append(result, routeList(children.Index(i), prefix)...)
	}
	sort.Strings(result)
	return result
}

func TestNativeOwnershipInventory(t *testing.T) {
	app := newOAuthApp(t)
	enableNative(t, app)
	jobs := app.Cron().Total()
	authHooks := app.OnRecordAuthWithPasswordRequest().Length()
	r, err := apis.NewRouter(app)
	if err != nil {
		t.Fatal(err)
	}
	baseline := routeList(reflect.ValueOf(r), "")
	srv, err := New(app, oauthCfg("native"))
	if err != nil {
		t.Fatal(err)
	}
	if err := srv.RegisterRoutes(r); err != nil {
		t.Fatal(err)
	}
	for _, route := range routeList(reflect.ValueOf(r), "") {
		if route == "GET /.well-known/oauth-protected-resource" || route == "GET /.well-known/oauth-protected-resource/mcp" ||
			strings.Contains(route, " /mcp") || strings.Contains(route, " /sse") {
			continue
		}
		found := false
		for _, old := range baseline {
			if route == old {
				found = true
			}
		}
		if !found {
			t.Fatalf("native added route %s", route)
		}
	}
	if jobs != app.Cron().Total() || authHooks != app.OnRecordAuthWithPasswordRequest().Length() {
		t.Fatal("native mode changed OAuth jobs or auth hooks")
	}
}

// An MCP client's whole path: challenge, resource metadata, the fork's
// discovery, dynamic registration, hosted sign-in with PKCE, token, tools.
func TestNativeDiscoveryRegistrationPKCE(t *testing.T) {
	app := newOAuthApp(t)
	enableNative(t, app)
	users, _ := app.FindCollectionByNameOrId("users")
	users.OAuth2Server.Registration.Enabled = true
	users.MFA.Enabled = false
	if err := app.Save(users); err != nil {
		t.Fatal(err)
	}
	user := core.NewRecord(users)
	user.Set("email", "native@example.com")
	user.SetPassword("native-password-12345")
	if err := app.Save(user); err != nil {
		t.Fatal(err)
	}
	srv, err := New(app, oauthCfg("native"))
	if err != nil {
		t.Fatal(err)
	}
	mux := serveMux(t, app, srv)
	do := func(method, path, body, ct, token string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		// The hosted sign-in form only accepts same-site posts; httptest
		// requests go to http://example.com.
		req.Header.Set("Origin", "http://example.com")
		if ct != "" {
			req.Header.Set("Content-Type", ct)
		}
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		return rec
	}
	parse := func(rec *httptest.ResponseRecorder) map[string]any {
		t.Helper()
		var data map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &data); err != nil {
			t.Fatalf("JSON %d %s", rec.Code, rec.Body.String())
		}
		return data
	}
	rec := do(http.MethodPost, "/mcp", "", "", "")
	if rec.Code != http.StatusUnauthorized || !strings.Contains(rec.Header().Get("WWW-Authenticate"), "resource_metadata=") {
		t.Fatal(rec.Code, rec.Header())
	}
	md := parse(do(http.MethodGet, "/.well-known/oauth-protected-resource/mcp", "", "", ""))
	issuer := md["authorization_servers"].([]any)[0].(string)
	u, _ := url.Parse(issuer)
	as := parse(do(http.MethodGet, "/.well-known/oauth-authorization-server"+u.Path, "", "", ""))
	register, _ := url.Parse(as["registration_endpoint"].(string))
	rec = do(http.MethodPost, register.Path, `{"client_name":"Native client","redirect_uris":["http://127.0.0.1:32123/callback"],"token_endpoint_auth_method":"none"}`, "application/json", "")
	if rec.Code != http.StatusCreated {
		t.Fatalf("DCR %d %s", rec.Code, rec.Body.String())
	}
	client := parse(rec)["client_id"].(string)
	verifier := strings.Repeat("a", 64)
	sum := sha256.Sum256([]byte(verifier))
	params := url.Values{"client_id": {client}, "redirect_uri": {"http://127.0.0.1:32123/callback"}, "response_type": {"code"},
		"code_challenge_method": {"S256"}, "code_challenge": {base64.RawURLEncoding.EncodeToString(sum[:])}, "scope": {"openid"}}
	rec = do(http.MethodGet, u.Path+"/authorize?"+params.Encode(), "", "", "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "registered itself") || !strings.Contains(rec.Body.String(), "127.0.0.1:32123") {
		t.Fatalf("hosted page %d %s", rec.Code, rec.Body.String())
	}
	params.Set("identity", "native@example.com")
	params.Set("password", "native-password-12345")
	rec = do(http.MethodPost, u.Path+"/authorize", params.Encode(), "application/x-www-form-urlencoded", "")
	loc, _ := url.Parse(rec.Header().Get("Location"))
	code := loc.Query().Get("code")
	if code == "" {
		t.Fatalf("login %d %s", rec.Code, rec.Body.String())
	}
	form := url.Values{"client_id": {client}, "redirect_uri": {"http://127.0.0.1:32123/callback"}, "grant_type": {"authorization_code"}, "code": {code}, "code_verifier": {verifier}}
	rec = do(http.MethodPost, u.Path+"/token", form.Encode(), "application/x-www-form-urlencoded", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("token %d %s", rec.Code, rec.Body.String())
	}
	token := parse(rec)["access_token"].(string)
	rec = do(http.MethodPost, "/mcp", `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`, "application/json", token)
	if rec.Code != http.StatusOK || parse(rec)["error"] != nil {
		t.Fatalf("tools %d %s", rec.Code, rec.Body.String())
	}
}

package pocketbase

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"ganigeorgiev.com/pocketbase/pocketbase/apis"
)

// The advertised issuer must be the one the fork's own discovery document
// reports when a client follows it, or the client refuses to sign in.
func TestNativeIssuerMatchesForkDiscovery(t *testing.T) {
	app := newOAuthApp(t)
	enableNative(t, app)
	settings := app.Settings()
	oldURL := settings.Meta.AppURL
	setAppURL := func(v string) {
		t.Helper()
		settings.Meta.AppURL = v
		if err := app.Save(settings); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() { setAppURL(oldURL) })

	const local, public = "http://localhost:8090", "https://app.example.com"
	for i, tc := range []struct {
		name, appURL, publicURL, request, forwarded, want string
	}{
		{"default application URL", local, "", "http://mcp.example.com", "", "http://mcp.example.com"},
		{"application URL with a path", public + "/base", "", public, "", public},
		{"application URL knows the proxy scheme", public, "", "http://app.example.com", "", public},
		{"forwarded https", local, "", "http://app.example.com", "https", public},
		{"default port", local, "", "https://app.example.com:443", "", public},
		{"configured public URL", local, public, "http://127.0.0.1:8090", "", public},
	} {
		t.Run(tc.name, func(t *testing.T) {
			setAppURL(tc.appURL)
			cfg := oauthCfg("native")
			cfg.Path, cfg.AliasPaths = fmt.Sprintf("/mcp-issuer-%d", i), nil // one mount per app
			cfg.PublicURL = tc.publicURL
			srv, err := New(app, cfg)
			if err != nil {
				t.Fatal(err)
			}
			r, err := apis.NewRouter(app)
			if err != nil {
				t.Fatal(err)
			}
			srv.RegisterRoutes(r)
			mux, err := r.BuildMux()
			if err != nil {
				t.Fatal(err)
			}
			get := func(target string) map[string]any {
				t.Helper()
				req := httptest.NewRequest(http.MethodGet, target, nil)
				if tc.forwarded != "" {
					req.Header.Set("X-Forwarded-Proto", tc.forwarded)
				}
				rec := httptest.NewRecorder()
				mux.ServeHTTP(rec, req)
				var out map[string]any
				if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || rec.Code != http.StatusOK {
					t.Fatalf("%s: %d %s", target, rec.Code, rec.Body.String())
				}
				return out
			}
			issuer := get(tc.request + "/.well-known/oauth-protected-resource")["authorization_servers"].([]any)[0].(string)
			if want := tc.want + "/api/collections/users/oauth2-server"; issuer != want {
				t.Fatalf("advertised issuer %s, want %s", issuer, want)
			}
			u, err := url.Parse(issuer)
			if err != nil {
				t.Fatal(err)
			}
			got := get(u.Scheme + "://" + u.Host + "/.well-known/oauth-authorization-server" + u.Path)["issuer"]
			if got != issuer {
				t.Fatalf("fork reports issuer %v, advertised %s", got, issuer)
			}
		})
	}
}

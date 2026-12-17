package pbpostgress

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"

	"github.com/compdani/pb-postgress/core"
	"github.com/compdani/pb-postgress/tools/router"

	pbmcp "github.com/compdani/pocketbase-mcp"
)

var oauthMountGuard sync.Map // key: app pointer + mount -> bool

// OAuthPlan returns the immutable registration plan computed at startup.
func (a *Adapter) OAuthPlan() pbmcp.OAuthPlan { return a.plan }

func (a *Adapter) initOAuth() error {
	cfg := a.cfg
	plan, err := pbmcp.BuildOAuthPlan(cfg, "fork", "")
	if err != nil {
		return err
	}
	a.plan = plan
	if !plan.Enabled {
		return nil
	}
	mount := cfg.Path
	if mount == "" {
		mount = "/mcp"
	}
	col, err := a.app.FindCollectionByNameOrId(plan.Collection)
	if err != nil || col == nil {
		return fmt.Errorf("oauth: auth collection %q not found", plan.Collection)
	}
	if col.Name == core.CollectionNameSuperusers {
		return fmt.Errorf("oauth: _superusers cannot be the OAuth auth collection")
	}
	if !col.IsAuth() {
		return fmt.Errorf("oauth: collection %q is not an auth collection", col.Name)
	}
	plan.Collection = col.Name
	plan.CollectionID = col.Id
	plan.Mount = mount
	if plan.EffectiveMode == pbmcp.OAuthModeNative {
		if !col.OAuth2Server.Enabled {
			return fmt.Errorf("oauth: native mode requires the OAuth2Server config of auth collection %q to be enabled, but it is disabled", col.Name)
		}
	}
	a.plan = plan
	a.app.Logger().Info("MCP OAuth startup report: "+a.plan.Report(), "acceptedCollections", a.cfg.EffectiveAuthCollections(), "manifestRevision", a.cfg.EffectiveManifest().Revision())
	return nil
}

// registerOAuthRoutes in native/external mode adds ONLY MCP-facing
// protected-resource discovery. It adds zero authorize/token/userinfo/
// login/logout handlers, code collections, cleanup jobs or OAuth hooks;
// the fork owns those (milestone 4 adds fork-side root discovery).
func (a *Adapter) registerOAuthRoutes(r *router.Router[*core.RequestEvent]) {
	if !a.plan.Enabled {
		return
	}
	handler := func(e *core.RequestEvent) error {
		base := a.cfg.PublicBaseFor(e.Request)
		issuer := a.plan.ExternalIssuer
		if issuer == "" {
			if a.plan.EffectiveMode == pbmcp.OAuthModeNative {
				// sign in on the configured app when several apps share the database
				nativeBase := strings.TrimRight(a.cfg.OAuth.IssuerBaseURL, "/")
				if nativeBase == "" {
					if col, err := a.app.FindCachedCollectionByNameOrId(a.plan.Collection); err == nil {
						nativeBase = col.OAuth2Server.IssuerBase()
					}
				}
				if nativeBase == "" {
					nativeBase = nativeIssuerBase(e, a.cfg.PublicBase())
				}
				issuer = nativeBase + "/api/collections/" + a.plan.Collection + "/oauth2-server"
			} else {
				issuer = base
			}
		}
		return e.JSON(http.StatusOK, pbmcp.ProtectedResourceMetadata(base, a.plan.Mount, []string{issuer}))
	}
	r.GET("/.well-known/oauth-protected-resource", handler)
	r.GET(pbmcp.ProtectedResourcePath(a.plan.Mount), handler)
}

// nativeIssuerBase returns the issuer origin of a collection without a sign-in
// app URL. It follows the fork's own rule (the public origin of the request,
// not the Application URL), because clients reject an authorization server
// whose metadata names another issuer. A configured public base wins.
func nativeIssuerBase(e *core.RequestEvent, publicBase string) string {
	if origin := urlOrigin(publicBase); origin != "" {
		return origin
	}
	secure := urlOrigin("https://" + e.Request.Host)
	if e.IsTLS() {
		return secure
	}
	// behind a TLS-terminating proxy the scheme comes from the Application URL
	// (when it names this host) or from X-Forwarded-Proto
	if secure != "" && urlOrigin(e.App.Settings().Meta.AppURL) == secure {
		return secure
	}
	proto, _, _ := strings.Cut(e.Request.Header.Get("X-Forwarded-Proto"), ",")
	if strings.EqualFold(strings.TrimSpace(proto), "https") {
		return secure
	}
	return urlOrigin("http://" + e.Request.Host)
}

// urlOrigin returns the lowercase origin of an http(s) URL without a default
// port, or "".
func urlOrigin(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return ""
	}
	host := strings.ToLower(u.Host)
	if port := u.Port(); (u.Scheme == "https" && port == "443") || (u.Scheme == "http" && port == "80") {
		host = strings.TrimSuffix(host, ":"+port)
	}
	return u.Scheme + "://" + host
}

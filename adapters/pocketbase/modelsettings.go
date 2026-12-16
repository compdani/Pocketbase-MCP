package pocketbase

import (
	"embed"
	"fmt"
	"io/fs"
	"net/http"

	"ganigeorgiev.com/pocketbase/pocketbase/apis"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

const (
	modelSettingsExtension = "pbmcp-models"
	modelSettingsConfig    = "/api/pbmcp/model-settings"
)

//go:embed modelsettings/main.js
var modelSettingsAssets embed.FS

// RegisterModelSettings adds an "MCP Models" page to the dashboard's Settings
// sidebar (Settings → Extensions → MCP Models), where superusers manage chat
// providers, model lists and defaults. It is optional: call it during OnServe
// after EnableChat and RegisterRoutes. It only does something in managed
// provider mode (ChatConfig.ManageProviders); otherwise it returns nil and adds
// nothing. Register it once per dashboard, on the chat server whose provider
// catalog the dashboard should administer.
//
// The page is a dashboard extension of the compdani/PocketBase fork the
// adapter requires. It is listed under Settings only, not in the top bar's
// Extensions menu. Its script is public, like every dashboard asset; the
// provider routes it calls and its config route require a superuser.
func (s *Server) RegisterModelSettings(e *core.ServeEvent) error {
	if s.chat == nil || !s.chat.managed {
		return nil
	}
	for _, extension := range e.UIExtensions {
		if extension.Name == modelSettingsExtension {
			return fmt.Errorf("pocketbase: dashboard extension %q is already registered", modelSettingsExtension)
		}
	}
	if e.Router.HasRoute(http.MethodGet, modelSettingsConfig) || e.Router.HasRoute("", modelSettingsConfig) {
		return fmt.Errorf("pocketbase: model settings route %q is already registered", modelSettingsConfig)
	}

	assets, err := fs.Sub(modelSettingsAssets, "modelsettings")
	if err != nil {
		return err
	}
	e.Router.GET(modelSettingsConfig, func(re *core.RequestEvent) error {
		re.Response.Header().Set("Cache-Control", "no-store")
		return re.JSON(http.StatusOK, map[string]string{"providersPath": s.chat.prefix + "/providers"})
	}).Bind(apis.RequireSuperuserAuth())
	e.UIExtensions = append(e.UIExtensions, core.UIExtension{Name: modelSettingsExtension, FS: assets})
	return nil
}

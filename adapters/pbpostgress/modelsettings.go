package pbpostgress

import (
	"embed"
	"fmt"
	"io/fs"
	"net/http"

	"github.com/pocketbase/pocketbase/apis"
	"github.com/pocketbase/pocketbase/core"
)

const (
	modelSettingsExtension = "pbmcp-models"
	modelSettingsConfig    = "/api/pbmcp/model-settings"
)

//go:embed modelsettings/main.js
var modelSettingsAssets embed.FS

// RegisterModelSettings adds the MCP model settings page to the fork dashboard.
// Call it during OnServe after EnableChat and RegisterRoutes. The page is
// available in managed-provider mode. Register it once per dashboard, on the
// chat server whose provider catalog the dashboard should administer.
func (s *Server) RegisterModelSettings(e *core.ServeEvent) error {
	if s.chat == nil || !s.chat.managed {
		return nil
	}
	for _, extension := range e.UIExtensions {
		if extension.Name == modelSettingsExtension {
			return fmt.Errorf("pbpostgress: dashboard extension %q is already registered", modelSettingsExtension)
		}
	}
	if e.Router.HasRoute(http.MethodGet, modelSettingsConfig) || e.Router.HasRoute("", modelSettingsConfig) {
		return fmt.Errorf("pbpostgress: model settings route %q is already registered", modelSettingsConfig)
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

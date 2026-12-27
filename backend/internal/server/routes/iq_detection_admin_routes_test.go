package routes

import (
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/handler/admin"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestIQDetectionAdminFingerprintRoutes(t *testing.T) {
	router := gin.New()
	handlers := mcpRouteHandlers()
	handlers.Admin.IQDetection = admin.NewIQDetectionHandler(nil)
	registerIQDetectionRoutes(router.Group("/api/v1/admin"), handlers)
	routes := map[string]bool{}
	for _, route := range router.Routes() {
		routes[route.Method+" "+route.Path] = true
	}
	require.True(t, routes["GET /api/v1/admin/iq-detection/groups/:group_id/accounts"])
	require.True(t, routes["GET /api/v1/admin/iq-detection/groups/:group_id/models"])
	require.True(t, routes["POST /api/v1/admin/iq-detection/quarantine-logs/:id/recheck"])
	require.True(t, routes["POST /api/v1/admin/iq-detection/quarantine-logs/:id/recover"])
}

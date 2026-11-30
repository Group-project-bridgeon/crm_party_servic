package api

import (
	"github.com/gofiber/fiber/v2"
	httpHandler "github.com/group-project/crm_party_service/internal/handler/http"
)

// registerOrganizationRoutes registers B2B organization profile endpoints with exact permissions.
func registerOrganizationRoutes(router fiber.Router, orgHandler *httpHandler.OrganizationHandler) {
	orgs := router.Group("/organizations")

	orgs.Post("", RequirePermission("party.organizations:create"), orgHandler.CreateOrganization)
	orgs.Get("/:party_id", RequirePermission("party.organizations:read"), orgHandler.GetOrganizationByPartyID)
	orgs.Put("/:party_id", RequirePermission("party.organizations:update"), orgHandler.UpdateOrganization)
}

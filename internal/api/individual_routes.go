package api

import (
	"github.com/gofiber/fiber/v2"
	httpHandler "github.com/group-project/crm_party_service/internal/handler/http"
)

// registerIndividualRoutes registers B2C individual profile endpoints with exact permissions.
func registerIndividualRoutes(router fiber.Router, indivHandler *httpHandler.IndividualHandler) {
	indivs := router.Group("/individuals")

	indivs.Post("", RequirePermission("party.individuals:create"), indivHandler.CreateIndividual)
	indivs.Get("/:party_id", RequirePermission("party.individuals:read"), indivHandler.GetIndividualByPartyID)
	indivs.Put("/:party_id", RequirePermission("party.individuals:update"), indivHandler.UpdateIndividual)
}

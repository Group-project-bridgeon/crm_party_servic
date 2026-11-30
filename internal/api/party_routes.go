package api

import (
	"github.com/gofiber/fiber/v2"
	httpHandler "github.com/group-project/crm_party_service/internal/handler/http"
)

// registerPartyRoutes registers all Party lifecycle & 360 overview endpoints with exact permissions.
func registerPartyRoutes(router fiber.Router, partyHandler *httpHandler.PartyHandler, compositeHandler *httpHandler.CompositeHandler) {
	parties := router.Group("/parties")

	parties.Post("", RequirePermission("party.parties:create"), partyHandler.CreateParty)
	parties.Get("", RequirePermission("party.parties:read"), partyHandler.ListParties)
	parties.Get("/:id", RequirePermission("party.parties:read"), partyHandler.GetPartyByID)
	parties.Put("/:id", RequirePermission("party.parties:update"), partyHandler.UpdateParty)
	parties.Patch("/:id/status", RequirePermission("party.parties:update"), partyHandler.UpdatePartyStatus)
	parties.Delete("/:id", RequirePermission("party.parties:delete"), partyHandler.DeleteParty)

	// Party 360 Unified Overview
	parties.Get("/:id/360", RequirePermission("party.parties:read"), compositeHandler.GetParty360)
}

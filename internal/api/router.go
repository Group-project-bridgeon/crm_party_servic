package api

import (
	"github.com/gofiber/fiber/v2"
	httpHandler "github.com/group-project/crm_party_service/internal/handler/http"
	"github.com/group-project/crm_party_service/internal/security"
)

// Handlers encapsulates all domain HTTP handlers for route registration.
type Handlers struct {
	Party        *httpHandler.PartyHandler
	Organization *httpHandler.OrganizationHandler
	Individual   *httpHandler.IndividualHandler
	Customer     *httpHandler.CustomerHandler
	Supplier     *httpHandler.SupplierHandler
	Address      *httpHandler.AddressHandler
	Contact      *httpHandler.ContactHandler
	Note         *httpHandler.NoteHandler
	Composite    *httpHandler.CompositeHandler
}

// RegisterRoutes registers all categorized API routes on the Fiber application.
func RegisterRoutes(app *fiber.App, db DBPinger, h Handlers, verifier *security.Verifier) {
	// 1. Health & system status routes (operational endpoints remain un-prefixed and public)
	registerHealthRoutes(app, db)

	// 2. Base API v1 group
	v1 := app.Group("/api/v1")

	// 3. Unified Party business routes group protected by RS256 JWT Authentication
	partyGroup := v1.Group("/party", JWTAuth(verifier))

	// 4. Categorized domain routes under /api/v1/party with exact permission checks
	registerPartyRoutes(partyGroup, h.Party, h.Composite)
	registerOrganizationRoutes(partyGroup, h.Organization)
	registerIndividualRoutes(partyGroup, h.Individual)
	registerCustomerRoutes(partyGroup, h.Customer, h.Composite)
	registerSupplierRoutes(partyGroup, h.Supplier, h.Composite)
	registerAddressRoutes(partyGroup, h.Address)
	registerContactRoutes(partyGroup, h.Contact)
	registerNoteRoutes(partyGroup, h.Note)
}

package api_test

import (
	"crypto/rand"
	"crypto/rsa"
	"testing"

	"github.com/gofiber/fiber/v2"
	"github.com/group-project/crm_party_service/internal/api"
	httpHandler "github.com/group-project/crm_party_service/internal/handler/http"
	"github.com/group-project/crm_party_service/internal/security"
)

func TestRegisterRoutes_AllCategoriesMountedUnderPartyPrefix(t *testing.T) {
	app := fiber.New()

	api.SetupMiddlewares(app)

	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("failed to generate test rsa key: %v", err)
	}
	verifier, err := security.NewVerifier(&key.PublicKey, "erp-auth", "erp-api")
	if err != nil {
		t.Fatalf("failed to create test verifier: %v", err)
	}

	// Register with empty/nil handlers to verify router path registration
	api.RegisterRoutes(app, nil, api.Handlers{
		Party:        httpHandler.NewPartyHandler(nil),
		Organization: httpHandler.NewOrganizationHandler(nil),
		Individual:   httpHandler.NewIndividualHandler(nil),
		Customer:     httpHandler.NewCustomerHandler(nil),
		Supplier:     httpHandler.NewSupplierHandler(nil),
		Address:      httpHandler.NewAddressHandler(nil),
		Contact:      httpHandler.NewContactHandler(nil),
		Note:         httpHandler.NewNoteHandler(nil),
		Composite:    httpHandler.NewCompositeHandler(nil),
	}, verifier)

	// Expected operational endpoints (must NOT have /api/v1/party prefix)
	expectedOperationalPaths := []string{
		"/health",
		"/ready",
		"/metrics",
	}

	// Expected business endpoints under unified /api/v1/party namespace
	expectedPartyBusinessPaths := []string{
		"/api/v1/party/parties",
		"/api/v1/party/parties/:id",
		"/api/v1/party/parties/:id/status",
		"/api/v1/party/parties/:id/360",
		"/api/v1/party/organizations",
		"/api/v1/party/organizations/:party_id",
		"/api/v1/party/individuals",
		"/api/v1/party/individuals/:party_id",
		"/api/v1/party/customers",
		"/api/v1/party/customers/composite",
		"/api/v1/party/customers/:id",
		"/api/v1/party/customers/party/:party_id",
		"/api/v1/party/customers/:id/user-accounts",
		"/api/v1/party/customers/user-accounts/:account_id/status",
		"/api/v1/party/suppliers",
		"/api/v1/party/suppliers/composite",
		"/api/v1/party/suppliers/:id",
		"/api/v1/party/suppliers/party/:party_id",
		"/api/v1/party/suppliers/:id/user-accounts",
		"/api/v1/party/suppliers/user-accounts/:account_id/status",
		"/api/v1/party/parties/:party_id/addresses",
		"/api/v1/party/addresses/:address_id",
		"/api/v1/party/parties/:party_id/contacts",
		"/api/v1/party/contacts/:contact_id",
		"/api/v1/party/parties/:party_id/contact-persons",
		"/api/v1/party/contact-persons/:person_id",
		"/api/v1/party/parties/:party_id/notes",
		"/api/v1/party/notes/:note_id",
	}

	routes := app.GetRoutes()
	registeredPaths := make(map[string]bool)
	for _, r := range routes {
		registeredPaths[r.Path] = true
	}

	// Verify operational paths are registered
	for _, expected := range expectedOperationalPaths {
		if !registeredPaths[expected] {
			t.Errorf("expected operational route %q was not registered", expected)
		}
	}

	// Verify new business routes are registered
	for _, expected := range expectedPartyBusinessPaths {
		if !registeredPaths[expected] {
			t.Errorf("expected party business route %q was not registered", expected)
		}
	}

	// Verify legacy un-prefixed routes are NOT registered
	disallowedLegacyPaths := []string{
		"/api/v1/parties",
		"/api/v1/parties/:id",
		"/api/v1/parties/:id/360",
		"/api/v1/organizations",
		"/api/v1/individuals",
		"/api/v1/customers",
		"/api/v1/customers/composite",
		"/api/v1/suppliers",
		"/api/v1/suppliers/composite",
		"/api/v1/addresses/:address_id",
		"/api/v1/contacts/:contact_id",
		"/api/v1/contact-persons/:person_id",
		"/api/v1/notes/:note_id",
	}

	for _, disallowed := range disallowedLegacyPaths {
		if registeredPaths[disallowed] {
			t.Errorf("legacy route %q should NOT be registered", disallowed)
		}
	}
}

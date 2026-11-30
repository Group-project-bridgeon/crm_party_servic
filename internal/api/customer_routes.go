package api

import (
	"github.com/gofiber/fiber/v2"
	httpHandler "github.com/group-project/crm_party_service/internal/handler/http"
)

// registerCustomerRoutes registers customer, user account, and composite customer onboarding endpoints with exact permissions.
func registerCustomerRoutes(router fiber.Router, custHandler *httpHandler.CustomerHandler, compositeHandler *httpHandler.CompositeHandler) {
	customers := router.Group("/customers")

	// Base Customer CRUD & Search
	customers.Post("", RequirePermission("party.customers:create"), custHandler.CreateCustomer)
	customers.Get("", RequirePermission("party.customers:read"), custHandler.ListCustomers)
	customers.Get("/:id", RequirePermission("party.customers:read"), custHandler.GetCustomerByID)
	customers.Get("/party/:party_id", RequirePermission("party.customers:read"), custHandler.GetCustomerByPartyID)
	customers.Put("/:id", RequirePermission("party.customers:update"), custHandler.UpdateCustomer)

	// Composite Customer Atomic Onboarding
	customers.Post("/composite", RequirePermission("party.customers:create"), compositeHandler.CreateCompositeCustomer)

	// Customer Portal User Accounts
	customers.Post("/:id/user-accounts", RequirePermission("party.customers:create"), custHandler.CreateCustomerUserAccount)
	customers.Get("/:id/user-accounts", RequirePermission("party.customers:read"), custHandler.ListCustomerUserAccounts)
	customers.Patch("/user-accounts/:account_id/status", RequirePermission("party.customers:update"), custHandler.UpdateCustomerUserAccountStatus)
}

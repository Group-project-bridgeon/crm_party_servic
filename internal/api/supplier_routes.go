package api

import (
	"github.com/gofiber/fiber/v2"
	httpHandler "github.com/group-project/crm_party_service/internal/handler/http"
)

// registerSupplierRoutes registers supplier, vendor account, and composite supplier onboarding endpoints with exact permissions.
func registerSupplierRoutes(router fiber.Router, suppHandler *httpHandler.SupplierHandler, compositeHandler *httpHandler.CompositeHandler) {
	suppliers := router.Group("/suppliers")

	// Base Supplier CRUD & Search
	suppliers.Post("", RequirePermission("party.suppliers:create"), suppHandler.CreateSupplier)
	suppliers.Get("", RequirePermission("party.suppliers:read"), suppHandler.ListSuppliers)
	suppliers.Get("/:id", RequirePermission("party.suppliers:read"), suppHandler.GetSupplierByID)
	suppliers.Get("/party/:party_id", RequirePermission("party.suppliers:read"), suppHandler.GetSupplierByPartyID)
	suppliers.Put("/:id", RequirePermission("party.suppliers:update"), suppHandler.UpdateSupplier)

	// Composite Supplier Atomic Onboarding
	suppliers.Post("/composite", RequirePermission("party.suppliers:create"), compositeHandler.CreateCompositeSupplier)

	// Vendor Portal User Accounts
	suppliers.Post("/:id/user-accounts", RequirePermission("party.suppliers:create"), suppHandler.CreateSupplierUserAccount)
	suppliers.Get("/:id/user-accounts", RequirePermission("party.suppliers:read"), suppHandler.ListSupplierUserAccounts)
	suppliers.Patch("/user-accounts/:account_id/status", RequirePermission("party.suppliers:update"), suppHandler.UpdateSupplierUserAccountStatus)
}

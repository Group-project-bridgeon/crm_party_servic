package api

import (
	"github.com/gofiber/fiber/v2"
	httpHandler "github.com/group-project/crm_party_service/internal/handler/http"
)

// registerContactRoutes registers party contact channels and contact persons with exact permissions.
func registerContactRoutes(router fiber.Router, contactHandler *httpHandler.ContactHandler) {
	// 1. Party Contact Channels (Email, Phone, Mobile, WhatsApp, etc.)
	router.Post("/parties/:party_id/contacts", RequirePermission("party.contacts:create"), contactHandler.CreateContact)
	router.Get("/parties/:party_id/contacts", RequirePermission("party.contacts:read"), contactHandler.ListContactsByPartyID)
	router.Get("/contacts/:contact_id", RequirePermission("party.contacts:read"), contactHandler.GetContactByID)
	router.Put("/contacts/:contact_id", RequirePermission("party.contacts:update"), contactHandler.UpdateContact)
	router.Delete("/contacts/:contact_id", RequirePermission("party.contacts:delete"), contactHandler.DeleteContact)

	// 2. Party Contact Persons (Key Account Managers / Executive POCs)
	router.Post("/parties/:party_id/contact-persons", RequirePermission("party.contact-persons:create"), contactHandler.CreateContactPerson)
	router.Get("/parties/:party_id/contact-persons", RequirePermission("party.contact-persons:read"), contactHandler.ListContactPersonsByPartyID)
	router.Get("/contact-persons/:person_id", RequirePermission("party.contact-persons:read"), contactHandler.GetContactPersonByID)
	router.Put("/contact-persons/:person_id", RequirePermission("party.contact-persons:update"), contactHandler.UpdateContactPerson)
	router.Delete("/contact-persons/:person_id", RequirePermission("party.contact-persons:delete"), contactHandler.DeleteContactPerson)
}

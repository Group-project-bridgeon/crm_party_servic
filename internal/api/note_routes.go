package api

import (
	"github.com/gofiber/fiber/v2"
	httpHandler "github.com/group-project/crm_party_service/internal/handler/http"
)

// registerNoteRoutes registers CRM interaction history and note endpoints with exact permissions.
func registerNoteRoutes(router fiber.Router, noteHandler *httpHandler.NoteHandler) {
	router.Post("/parties/:party_id/notes", RequirePermission("party.notes:create"), noteHandler.CreateNote)
	router.Get("/parties/:party_id/notes", RequirePermission("party.notes:read"), noteHandler.ListNotesByPartyID)
	router.Get("/notes/:note_id", RequirePermission("party.notes:read"), noteHandler.GetNoteByID)
	router.Delete("/notes/:note_id", RequirePermission("party.notes:delete"), noteHandler.DeleteNote)
}

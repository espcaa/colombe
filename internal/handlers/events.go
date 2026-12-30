package handlers

import (
	"log"
	"net/http"

	"github.com/google/uuid"
)

// stays open as long as the tab does
func (h *MailHandler) HandleEvents(w http.ResponseWriter, r *http.Request) {
	userID := r.Context().Value(userIDKey).(uuid.UUID)

	log.Printf("watching the inbox")
	err := h.pool.Watch(r.Context(), userID, func() {
		log.Printf("new mail")
	})
	log.Printf("stopped watching the inbox: %v", err)
}

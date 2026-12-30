package handlers

import (
	"fmt"
	"log"
	"net/http"

	"github.com/google/uuid"
)

// tells the tab when there's new mail, stays open as long as the tab does
func (h *MailHandler) HandleEvents(w http.ResponseWriter, r *http.Request) {
	userID := r.Context().Value(userIDKey).(uuid.UUID)

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Accel-Buffering", "no") // nginx would hold the events
	fmt.Fprint(w, "retry: 10000\n\n")         // reconnect after 10s

	err := h.pool.Watch(r.Context(), userID, func() {
		fmt.Fprint(w, "data: new mail\n\n")
		http.NewResponseController(w).Flush()
	})
	if r.Context().Err() == nil {
		log.Printf("stopped watching the inbox: %v", err)
	}
}

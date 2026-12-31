package handlers

import (
	"fmt"
	"net/http"
	"time"

	"github.com/google/uuid"
)

// tells the tab when there's new mail, stays open as long as the tab does
func (h *MailHandler) HandleEvents(w http.ResponseWriter, r *http.Request) {
	userID := r.Context().Value(userIDKey).(uuid.UUID)

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Accel-Buffering", "no") // nginx would hold the events
	fmt.Fprint(w, "retry: 10000\n\n")         // reconnect after 10s

	newMail, leave := h.pool.Watch(userID)
	defer leave()

	for {
		select {
		case <-r.Context().Done():
			return
		case _, ok := <-newMail:
			if !ok {
				return // the browser will reconnect
			}
			fmt.Fprint(w, "data: new mail\n\n")
		case <-time.After(30 * time.Second):
			fmt.Fprint(w, ": still here\n\n") // reverse proxies close quiet connections
		}
		http.NewResponseController(w).Flush()
	}
}

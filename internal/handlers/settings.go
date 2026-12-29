package handlers

import (
	"log"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/a-h/templ"
	"github.com/duvlsag-mail/webmail/db/sqlc"
	"github.com/duvlsag-mail/webmail/templates/components"
	"github.com/google/uuid"
)

func (h *MailHandler) HandleSaveSettings(w http.ResponseWriter, r *http.Request) {
	theme := r.FormValue("theme")
	hue, err := strconv.ParseInt(r.FormValue("hue"), 10, 64)
	if err != nil || !slices.Contains([]string{"system", "light", "dark"}, theme) {
		http.Error(w, "Invalid settings", http.StatusBadRequest)
		return
	}

	err = h.db.UpdateSettings(r.Context(), sqlc.UpdateSettingsParams{
		DisplayName: strings.TrimSpace(r.FormValue("name")),
		AccentHue:   hue,
		Theme:       theme,
		ID:          r.Context().Value(userIDKey).(uuid.UUID),
	})
	if err != nil {
		log.Printf("failed to save settings: %v", err)
		templ.Handler(components.Alert("Couldn't save your settings", components.AlertError), templ.WithStatus(http.StatusInternalServerError)).ServeHTTP(w, r)
	}
}

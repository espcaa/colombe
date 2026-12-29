package handlers

import (
	"net/http"
	"time"

	"github.com/duvlsag-mail/webmail/internal/mail"
)

func isHTMX(r *http.Request) bool {
	return r.Header.Get("HX-Request") == "true"
}

func sessionToken(r *http.Request) string {
	c, err := r.Cookie("token")
	if err != nil {
		return ""
	}
	return c.Value
}

// sent by mail.js with every htmx request
func timezone(r *http.Request) *time.Location {
	loc, err := time.LoadLocation(r.Header.Get("Timezone"))
	if err != nil {
		return time.UTC
	}
	return loc
}

func useTimezone(r *http.Request, msgs []mail.MessageSummary) {
	loc := timezone(r)
	for i := range msgs {
		msgs[i].Date = msgs[i].Date.In(loc)
	}
}

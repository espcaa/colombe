package handlers

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/duvlsag-mail/webmail/internal/mail"
	"github.com/google/uuid"
)

// htmx swaps 500 responses in as html, so error details must never reach the body
func TestMailErrorsAreNotLeaked(t *testing.T) {
	pool := mail.NewPool(func(context.Context, uuid.UUID) (mail.Creds, error) {
		return mail.Creds{}, errors.New("<img src=x onerror=alert(1)>")
	}, time.Minute)
	h := NewMailHandler(pool, pool, nil)

	for _, tc := range []struct {
		name, url, want string
		handler         http.HandlerFunc
	}{
		{"list", "/mail/list", "Try again", h.HandleMessageList},
		{"view", "/mail/view?id=1", "Failed to fetch message", h.HandleMessageView},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodGet, tc.url, nil)
			r = r.WithContext(context.WithValue(r.Context(), userIDKey, uuid.New()))
			w := httptest.NewRecorder()
			tc.handler(w, r)

			if w.Code != http.StatusInternalServerError {
				t.Errorf("got status %d, want 500", w.Code)
			}
			body := w.Body.String()
			if strings.Contains(body, "onerror") {
				t.Errorf("error leaked into response: %s", body)
			}
			if !strings.Contains(body, tc.want) {
				t.Errorf("missing %q in response: %s", tc.want, body)
			}
		})
	}
}

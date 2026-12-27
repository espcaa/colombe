package handlers

import (
	"context"
	"errors"
	"log"
	"net/http"

	"github.com/duvlsag-mail/webmail/internal/auth"
)

type contextKey string

const userIDKey contextKey = "userID"

func RequireAuth(s *auth.AuthService) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			token := ""
			for _, c := range r.Cookies() {
				if c.Name == "token" {
					token = c.Value
					break
				}
			}
			userID, err := s.VerifySession(r.Context(), token)
			if err != nil {
				if errors.Is(err, auth.ErrSessionNotFound) || errors.Is(err, auth.ErrSessionExpired) {
					w.Header().Add("Vary", "HX-Request")
					w.Header().Set("Cache-Control", "no-store")

					if r.Header.Get("HX-Request") == "true" {
						// full-page navigation, so the login page doesn't get swapped into a component
						w.Header().Set("HX-Redirect", "/login")
						w.WriteHeader(http.StatusOK)
						return
					}

					// normal browser request
					http.Redirect(w, r, "/", http.StatusSeeOther)
					return
				}

				log.Printf("session lookup failed: %v", err)
				http.Error(w, "Internal Server Error", http.StatusInternalServerError)
				return
			}

			// stash the user for the handler downstream
			ctx := context.WithValue(r.Context(), userIDKey, userID)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

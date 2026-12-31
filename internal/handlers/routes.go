package handlers

import (
	"net"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/httprate"
)

func (h *AuthHandler) RegisterRoutes(r chi.Router) {
	r.Get("/", h.HandleAuthRouter)
	r.Get("/login", h.HandleLoginPage)
	r.Post("/logout", h.HandleLogout)

	tooMany := httprate.WithLimitHandler(func(w http.ResponseWriter, r *http.Request) {
		h.renderError(w, r, "Too many attempts, try again in a few minutes", http.StatusTooManyRequests)
	})

	r.With(
		httprate.LimitBy(20, 15*time.Minute, keyByIP, tooMany),
		httprate.LimitBy(10, 15*time.Minute, keyByEmail, tooMany),
	).Post("/login", h.HandleLoginRequest)
}

func (h *MailHandler) RegisterRoutes(r chi.Router) {
	r.Get("/mail", h.HandleHome)
	r.Get("/mail/list", h.HandleMessageList)
	r.Get("/mail/view", h.HandleMessageView)
	r.Get("/mail/thread", h.HandleThread)
	r.Post("/mail/send", h.HandleSend)
	r.Get("/mail/folders", h.HandleFolders)
	r.Get("/mail/attachment", h.HandleAttachment)
	r.Get("/mail/events", h.HandleEvents)
	r.Post("/settings", h.HandleSaveSettings)
}

func keyByIP(r *http.Request) (string, error) {
	ip, _, err := net.SplitHostPort(r.RemoteAddr)
	if header := os.Getenv("CLIENT_IP_HEADER"); header != "" {
		ips := strings.Split(strings.Join(r.Header.Values(header), ","), ",")
		ip = strings.TrimSpace(ips[len(ips)-1])
	}
	return httprate.CanonicalizeIP(ip), err
}

func keyByEmail(r *http.Request) (string, error) {
	return strings.ToLower(strings.TrimSpace(r.FormValue("email"))), nil
}

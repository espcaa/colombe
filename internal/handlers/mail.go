package handlers

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"mime"
	"net/http"
	netmail "net/mail"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/a-h/templ"
	"github.com/duvlsag-mail/webmail/db/sqlc"
	"github.com/duvlsag-mail/webmail/internal/mail"
	"github.com/duvlsag-mail/webmail/templates/components"
	"github.com/duvlsag-mail/webmail/templates/pages"
	"github.com/emersion/go-imap/v2/imapclient"
	"github.com/google/uuid"
)

type MailHandler struct {
	pool *mail.Pool
	db   *sqlc.Queries
}

func NewMailHandler(pool *mail.Pool, db *sqlc.Queries) *MailHandler {
	return &MailHandler{
		pool: pool,
		db:   db,
	}
}

func (h *MailHandler) HandleMessageList(w http.ResponseWriter, r *http.Request) {
	// get user id injected by auth middleware in the context
	userID := r.Context().Value(userIDKey).(uuid.UUID)

	folder := r.URL.Query().Get("folder")
	// uh convention ig
	if folder == "" {
		folder = "INBOX"
	}

	before, _ := strconv.ParseInt(r.URL.Query().Get("before"), 10, 32) // default to 0 if not provided
	after, _ := strconv.ParseUint(r.URL.Query().Get("after"), 10, 32)

	var msgs []mail.MessageSummary
	var next uint32

	err := h.pool.With(r.Context(), userID, func(client *imapclient.Client) error {
		var err error
		if r.URL.Query().Has("after") {
			msgs, err = mail.FetchNew(client, folder, uint32(after))
			return err
		}
		msgs, next, err = mail.FetchPage(client, folder, uint32(before))
		return err
	}, true) // retry cause read only, we don't really care

	if err != nil {
		// never send err to the client: htmx swaps 500s in as html and err can contain text from an email
		log.Printf("failed to fetch messages: %v", err)
		// if the request was asking for new messages, don't show an error, just try again in a minute
		if r.URL.Query().Has("after") {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		templ.Handler(components.MailError(folder), templ.WithStatus(http.StatusInternalServerError)).ServeHTTP(w, r)
		return
	}

	me, err := h.pool.Email(r.Context(), userID)
	if err != nil {
		log.Printf("failed to get the user's email: %v", err)
	}
	useTimezone(r, msgs)

	// where to get the emails that arrive later
	newer := ""
	if before == 0 {
		if len(msgs) > 0 {
			after = uint64(msgs[0].UID)
		}
		newer = fmt.Sprintf("/mail/list?folder=%s&after=%d", url.QueryEscape(folder), after)
	}
	rows := components.MessageRows(folder, msgs, next, me, newer)
	if r.URL.Query().Has("after") {
		rows = templ.Join(rows, components.NewReplies(msgs, me))
	}
	templ.Handler(rows).ServeHTTP(w, r)
}

func (h *MailHandler) HandleMessageView(w http.ResponseWriter, r *http.Request) {
	// get user id injected by auth middleware in the context
	userID := r.Context().Value(userIDKey).(uuid.UUID)

	uid, err := strconv.ParseUint(r.URL.Query().Get("id"), 10, 32)
	if err != nil {
		http.Error(w, "Invalid message UID", http.StatusBadRequest)
		return
	}

	folder := r.URL.Query().Get("folder")
	if folder == "" {
		folder = "INBOX"
	}

	allowImagesInt := r.URL.Query().Get("allowImages")
	allowImages := allowImagesInt == "1" || allowImagesInt == "true"

	var msg mail.Message
	err = h.pool.With(r.Context(), userID, func(client *imapclient.Client) error {
		var err error
		msg, err = mail.FetchMessage(client, folder, uint32(uid))
		return err
	}, true) // retry cause read only, we don't really care

	if err != nil {
		// same as above, err can contain text from an email
		log.Printf("failed to fetch message: %v", err)
		http.Error(w, "Failed to fetch message", http.StatusInternalServerError)
		return
	}

	me, err := h.pool.Email(r.Context(), userID)
	if err != nil {
		log.Printf("failed to get the user's email: %v", err)
	}
	msg.Date = msg.Date.In(timezone(r))
	templ.Handler(components.MessageView(msg, folder, allowImages, r.Host, me)).ServeHTTP(w, r)
}

// the other messages of the conversation, loaded after the message
func (h *MailHandler) HandleThread(w http.ResponseWriter, r *http.Request) {
	userID := r.Context().Value(userIDKey).(uuid.UUID)

	q := r.URL.Query()
	uid, err := strconv.ParseUint(q.Get("id"), 10, 32)
	if err != nil {
		http.Error(w, "Invalid message UID", http.StatusBadRequest)
		return
	}
	folder := q.Get("folder")

	var msgs []mail.MessageSummary

	// we're giving it its own connection so the user doesn't need this request to finish before switching to another email
	err = h.pool.Download(r.Context(), userID, func(c *imapclient.Client) error {
		var err error
		msgs, err = mail.FetchThread(c, folder, q.Get("thread"))
		return err
	})
	if err != nil {
		log.Printf("failed to fetch conversation: %v", err)
		http.Error(w, "Failed to load the conversation", http.StatusInternalServerError)
		return
	}

	opened := slices.IndexFunc(msgs, func(m mail.MessageSummary) bool {
		return m.Folder == folder && m.UID == uint32(uid)
	})

	me, err := h.pool.Email(r.Context(), userID)
	if err != nil {
		log.Printf("failed to get the user's email: %v", err)
	}
	useTimezone(r, msgs)
	templ.Handler(components.Thread(msgs, opened, me)).ServeHTTP(w, r)
}

func (h *MailHandler) HandleSend(w http.ResponseWriter, r *http.Request) {
	userID := r.Context().Value(userIDKey).(uuid.UUID)

	fail := func(message string, status int) {
		templ.Handler(components.Alert(message, components.AlertError), templ.WithStatus(status)).ServeHTTP(w, r)
	}

	// get the form values
	addrs, err := netmail.ParseAddressList(r.FormValue("to"))
	if err != nil {
		fail("Not sent: check the addresses in To", http.StatusBadRequest)
		return
	}
	to := make([]mail.Address, len(addrs))
	for i, a := range addrs {
		to[i] = mail.Address{Name: a.Name, Email: a.Address}
	}

	var original mail.Message
	isReply := r.FormValue("uid") != ""
	if isReply {
		uid, err := strconv.ParseUint(r.FormValue("uid"), 10, 32)
		if err != nil {
			fail("Not sent: invalid message", http.StatusBadRequest)
			return
		}
		err = h.pool.With(r.Context(), userID, func(c *imapclient.Client) error {
			var err error
			original, err = mail.FetchMessage(c, r.FormValue("folder"), uint32(uid))
			return err
		}, true)
		if err != nil {
			log.Printf("failed to fetch the message to reply to: %v", err)
			fail("Not sent: couldn't load the email you're replying to", http.StatusInternalServerError)
			return
		}
	}

	original.Date = original.Date.In(timezone(r)) // shown above the quote
	sent, err := h.pool.Send(r.Context(), userID, original, to, r.FormValue("subject"), r.FormValue("text"), r.FormValue("html"))
	if errors.Is(err, mail.ErrMaybeSent) {
		log.Printf("email maybe sent: %v", err)
		fail("This might have been sent, check with them before trying again", http.StatusInternalServerError)
		return
	}
	if err != nil {
		log.Printf("failed to send email: %v", err)
		fail("Not sent: your mail server didn't accept it", http.StatusInternalServerError)
		return
	}

	sent.Date = sent.Date.In(timezone(r))
	templ.Handler(components.Sent(sent, isReply)).ServeHTTP(w, r)
}

func (h *MailHandler) HandleHome(w http.ResponseWriter, r *http.Request) {
	folder := r.URL.Query().Get("folder")
	if folder == "" {
		folder = "INBOX"
	}

	settings, err := h.db.GetSettings(r.Context(), r.Context().Value(userIDKey).(uuid.UUID))
	if err != nil {
		log.Printf("failed to get settings: %v", err)
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
		return
	}

	templ.Handler(pages.Mail(folder, settings)).ServeHTTP(w, r)
}

func (h *MailHandler) HandleAttachment(w http.ResponseWriter, r *http.Request) {
	userID := r.Context().Value(userIDKey).(uuid.UUID)

	// get folder, id and part from url
	q := r.URL.Query()

	uid, err := strconv.ParseUint(q.Get("id"), 10, 32)
	if err != nil {
		http.Error(w, "Invalid UID", http.StatusBadRequest)
		return
	}
	folder := q.Get("folder")
	if folder == "" {
		http.Error(w, "Empty folder name", http.StatusBadRequest)
		return
	}

	var part []int
	for _, s := range strings.Split(q.Get("part"), ".") {
		// til that atoi is faster than ParseInt(10,10,0) for small numbers
		n, err := strconv.Atoi(s)
		if err != nil {
			http.Error(w, "Invalid attachment part", http.StatusBadRequest)
			return
		}
		part = append(part, n)
	}

	started := false

	// embedded images are small, don't open a connection for each of them
	fetch := h.pool.Download
	if q.Has("inline") {
		fetch = func(ctx context.Context, userID uuid.UUID, fn func(*imapclient.Client) error) error {
			return h.pool.With(ctx, userID, fn, false)
		}
	}

	// stream the attachment to not hold it in ram
	err = fetch(
		r.Context(),
		userID,
		func(c *imapclient.Client) error {
			return mail.FetchAttachment(c, folder, uint32(uid), part, func(a mail.Attachment, body io.Reader) error {
				disposition := mime.FormatMediaType("attachment", map[string]string{
					"filename": a.Filename,
				})

				w.Header().Set("Content-Type", "application/octet-stream")
				if a.Inline {
					w.Header().Set("Content-Type", a.MIMEType)
				}
				w.Header().Set("Content-Disposition", disposition)
				w.Header().Set("X-Content-Type-Options", "nosniff")
				w.Header().Set("Cache-Control", "private, no-store")

				started = true
				_, err := io.Copy(w, body)
				return err
			})
		},
	)

	if err != nil {
		if started {
			panic(http.ErrAbortHandler)
		}

		if errors.Is(err, mail.ErrMessageNotFound) {
			http.Error(w, "Attachment not found", http.StatusNotFound)
			return
		}

		log.Printf("failed to fetch attachment: %v", err)

		http.Error(w, "Failed to fetch attachment", http.StatusInternalServerError)
	}

}

func (h *MailHandler) HandleFolders(w http.ResponseWriter, r *http.Request) {
	userID := r.Context().Value(userIDKey).(uuid.UUID)

	var folders []mail.Folder
	err := h.pool.With(r.Context(), userID, func(c *imapclient.Client) error {
		var err error
		folders, err = mail.FetchFolders(c)
		return err
	}, true)
	if err != nil {
		log.Printf("failed to fetch folders: %v", err)
		http.Error(w, "Failed to fetch folders", http.StatusInternalServerError)
		return
	}

	templ.Handler(components.Folders(folders, r.URL.Query().Get("folder"))).ServeHTTP(w, r)
}

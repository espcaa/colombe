package mail

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net/smtp"
	"net/textproto"
	"slices"
	"strings"
	"time"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"
	gomail "github.com/emersion/go-message/mail"
	"github.com/google/uuid"
)

var ErrMaybeSent = errors.New("the email might have been sent")

// sends a plain text reply and saves it in the sent folder
func (p *Pool) Reply(ctx context.Context, userID uuid.UUID, original Message, text string) error {
	creds, err := p.load(ctx, userID)
	if err != nil {
		return err
	}

	to := original.ReplyTo
	if len(to) == 0 {
		to = original.From
	}

	// replying to your own email continues the conversation with the same people
	if len(original.From) > 0 && strings.EqualFold(original.From[0].Email, creds.Username) {
		to = original.To
	}

	raw, err := buildReply(original, creds.Username, to, text)
	if err != nil {
		return err
	}

	// don't stop halfway if the user closes the page
	ctx = context.WithoutCancel(ctx)
	if err := send(ctx, creds, to, raw); err != nil {
		return err
	}

	err = p.Download(ctx, userID, func(c *imapclient.Client) error { return saveSent(c, raw) })
	if err != nil {
		log.Printf("reply sent but not saved: %v", err)
	}
	return nil
}

func buildReply(original Message, from string, to []Address, text string) ([]byte, error) {
	var h gomail.Header
	h.SetDate(time.Now())
	h.SetAddressList("From", []*gomail.Address{{Address: from}})
	h.SetContentType("text/plain", map[string]string{"charset": "utf-8"})
	h.Set("Content-Transfer-Encoding", "quoted-printable")

	recipients := make([]*gomail.Address, len(to))
	for i, a := range to {
		recipients[i] = &gomail.Address{Name: a.Name, Address: a.Email}
	}
	h.SetAddressList("To", recipients)

	h.SetSubject(original.Subject)
	if !strings.HasPrefix(strings.ToLower(original.Subject), "re:") {
		h.SetSubject("Re: " + original.Subject)
	}

	// what puts the reply in the right conversation
	if original.MessageID != "" {
		h.SetMsgIDList("In-Reply-To", []string{original.MessageID})
		h.SetMsgIDList("References", slices.Compact([]string{original.Thread, original.MessageID}))
	}

	_, domain, _ := strings.Cut(from, "@")
	if err := h.GenerateMessageIDWithHostname(domain); err != nil {
		return nil, err
	}

	if original.TextBody != "" && len(original.From) > 0 {
		text += fmt.Sprintf("\n\nOn %s, %s <%s> wrote:\n\n> %s",
			original.Date.Local().Format("2 Jan 2006, at 15:04"),
			original.From[0].Name, original.From[0].Email,
			strings.ReplaceAll(strings.TrimSpace(original.TextBody), "\n", "\n> "))
	}

	var raw bytes.Buffer
	w, err := gomail.CreateSingleInlineWriter(&raw, h)
	if err != nil {
		return nil, err
	}
	io.WriteString(w, text)
	err = w.Close()
	return raw.Bytes(), err
}

func send(ctx context.Context, creds Creds, to []Address, raw []byte) error {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()

	conn, tlsConfig, err := connect(ctx, creds.SMTP)
	if err != nil {
		return err
	}
	defer conn.Close()

	c, err := smtp.NewClient(conn, creds.SMTP.Host)
	if err != nil {
		return err
	}
	if creds.SMTP.Encryption == "starttls" {
		if err := c.StartTLS(tlsConfig); err != nil {
			return err
		}
	}
	// refuses to send the password if the connection isn't encrypted, except on localhost
	if err := c.Auth(smtp.PlainAuth("", creds.Username, creds.Password, creds.SMTP.Host)); err != nil {
		return err
	}

	if err := c.Mail(creds.Username); err != nil {
		return err
	}
	for _, a := range to {
		if err := c.Rcpt(a.Email); err != nil {
			return err
		}
	}
	w, err := c.Data()
	if err != nil {
		return err
	}
	if _, err := w.Write(raw); err != nil {
		return err
	}

	// waits for the server to accept it
	err = w.Close()
	var refused *textproto.Error
	if err != nil && !errors.As(err, &refused) {
		return fmt.Errorf("%w: %v", ErrMaybeSent, err)
	}
	return err
}

func saveSent(c *imapclient.Client, raw []byte) error {
	folders, err := FetchFolders(c)
	if err != nil {
		return err
	}

	sent := "Sent"
	for _, f := range folders {
		if f.Role == imap.MailboxAttrSent {
			sent = f.ImapName
		}
	}

	cmd := c.Append(sent, int64(len(raw)), &imap.AppendOptions{Flags: []imap.Flag{imap.FlagSeen}})
	cmd.Write(raw)
	if err := cmd.Close(); err != nil {
		return err
	}
	_, err = cmd.Wait()
	return err
}

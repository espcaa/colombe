package mail

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"html"
	"io"
	"log"
	"net/smtp"
	"net/textproto"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"
	gomail "github.com/emersion/go-message/mail"
	"github.com/google/uuid"
)

var ErrMaybeSent = errors.New("the email might have been sent")

// embedded images would have to be attached again
var embeddedImage = regexp.MustCompile(`<img [^>]*src="cid:[^>]*>`)

// sends an email and saves it in the sent folder, original is empty if it's not a reply
func (p *Pool) Send(ctx context.Context, userID uuid.UUID, original Message, to []Address, subject, text, htmlBody string) (MessageSummary, error) {
	creds, err := p.load(ctx, userID)
	if err != nil {
		return MessageSummary{}, err
	}

	sent := MessageSummary{From: []Address{{Name: creds.Name, Email: creds.Username}}, To: to, Subject: subject, Date: time.Now()}
	raw, err := buildEmail(original, sent, text, htmlBody)
	if err != nil {
		return MessageSummary{}, err
	}

	// don't stop halfway if the user closes the page
	ctx = context.WithoutCancel(ctx)
	if err := send(ctx, creds, to, raw); err != nil {
		return MessageSummary{}, err
	}

	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	err = p.Download(ctx, userID, func(c *imapclient.Client) error {
		var err error
		sent.Folder, sent.UID, err = saveSent(c, raw)
		return err
	})
	if err != nil {
		log.Printf("email sent but not saved: %v", err)
	}
	return sent, nil
}

func buildEmail(original Message, email MessageSummary, text, htmlBody string) ([]byte, error) {
	from := email.From[0]

	var h gomail.Header
	h.SetDate(email.Date)
	h.SetAddressList("From", []*gomail.Address{{Name: from.Name, Address: from.Email}})
	h.SetSubject(email.Subject)

	to := make([]*gomail.Address, len(email.To))
	for i, a := range email.To {
		to[i] = &gomail.Address{Name: a.Name, Address: a.Email}
	}
	h.SetAddressList("To", to)

	// what puts the reply in the right conversation
	if original.MessageID != "" {
		h.SetMsgIDList("In-Reply-To", []string{original.MessageID})
		h.SetMsgIDList("References", slices.Compact([]string{original.Thread, original.MessageID}))
	}

	_, domain, _ := strings.Cut(from.Email, "@")
	if err := h.GenerateMessageIDWithHostname(domain); err != nil {
		return nil, err
	}

	htmlBody = policy.Sanitize(htmlBody)
	if len(original.From) > 0 {
		wrote := fmt.Sprintf("On %s, %s wrote:",
			original.Date.Local().Format("2 Jan 2006, at 15:04"),
			strings.TrimSpace(original.From[0].Name+" <"+original.From[0].Email+">"))

		if original.TextBody != "" {
			text += "\n\n" + wrote + "\n\n> " + strings.ReplaceAll(strings.TrimSpace(original.TextBody), "\n", "\n> ")
		}

		quote := embeddedImage.ReplaceAllString(policy.Sanitize(original.HTMLBody), "")
		if quote == "" {
			quote = `<div style="white-space:pre-wrap">` + html.EscapeString(original.TextBody) + `</div>`
		}
		htmlBody += "<br><div>" + html.EscapeString(wrote) + `</div><blockquote type="cite">` + quote + "</blockquote>"
	}

	var raw bytes.Buffer
	w, err := gomail.CreateInlineWriter(&raw, h)
	if err != nil {
		return nil, err
	}
	for _, part := range [][2]string{{"text/plain", text}, {"text/html", htmlBody}} {
		var ph gomail.InlineHeader
		ph.SetContentType(part[0], map[string]string{"charset": "utf-8"})
		ph.Set("Content-Transfer-Encoding", "quoted-printable")
		pw, err := w.CreatePart(ph)
		if err != nil {
			return nil, err
		}
		io.WriteString(pw, part[1])
		if err := pw.Close(); err != nil {
			return nil, err
		}
	}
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

func saveSent(c *imapclient.Client, raw []byte) (string, uint32, error) {
	folders, err := FetchFolders(c)
	if err != nil {
		return "", 0, err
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
		return "", 0, err
	}
	data, err := cmd.Wait()
	if err != nil {
		return "", 0, err
	}
	return sent, uint32(data.UID), nil
}

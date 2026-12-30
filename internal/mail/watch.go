package mail

import (
	"context"

	"github.com/emersion/go-imap/v2"
	"github.com/google/uuid"
)

// calls onMail when an email arrives in the inbox
func (p *Pool) Watch(ctx context.Context, userID uuid.UUID, onMail func()) error {
	creds, err := p.load(ctx, userID)
	if err != nil {
		return err
	}
	creds.Config.onMail = onMail

	// idle blocks the connection so it needs its own
	conn, err := p.Login(ctx, creds)
	if err != nil {
		return err
	}
	defer conn.Close()
	defer context.AfterFunc(ctx, func() { conn.Close() })()

	if _, err := conn.imapclient.Select("INBOX", &imap.SelectOptions{ReadOnly: true}).Wait(); err != nil {
		return err
	}
	onMail() // something could have arrived while we were connecting

	idle, err := conn.imapclient.Idle()
	if err != nil {
		return err
	}
	return idle.Wait()
}

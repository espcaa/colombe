package mail

import (
	"context"
	"errors"
	"io"
	"net"
	"testing"
	"time"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"
	"github.com/emersion/go-imap/v2/imapserver"
	"github.com/emersion/go-imap/v2/imapserver/imapmemserver"
	"github.com/google/uuid"
)

// newTestPool returns a pool connected to an in-memory imap server with an empty INBOX
func newTestPool(t *testing.T) *Pool {
	t.Helper()

	user := imapmemserver.NewUser("user", "pass")
	if err := user.Create("INBOX", nil); err != nil {
		t.Fatal(err)
	}
	mem := imapmemserver.New()
	mem.AddUser(user)

	srv := imapserver.New(&imapserver.Options{
		NewSession: func(*imapserver.Conn) (imapserver.Session, *imapserver.GreetingData, error) {
			return mem.NewSession(), nil, nil
		},
		InsecureAuth: true,
		Caps:         imap.CapSet{imap.CapIMAP4rev1: {}},
	})
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go srv.Serve(ln)
	t.Cleanup(func() { srv.Close() })

	host, port, err := net.SplitHostPort(ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	return NewPool(func(context.Context, uuid.UUID) (Creds, error) {
		return Creds{
			Config:   Config{Host: host, Port: port, Encryption: "none"},
			Username: "user",
			Password: "pass",
		}, nil
	}, time.Minute)
}

func TestFetchAttachmentMissingMessage(t *testing.T) {
	p := newTestPool(t)

	err := p.With(t.Context(), uuid.New(), func(c *imapclient.Client) error {
		return FetchAttachment(c, "INBOX", 999, []int{1}, func(Attachment, io.Reader) error { return nil })
	}, false)
	if !errors.Is(err, ErrMessageNotFound) {
		t.Fatalf("got %v, want ErrMessageNotFound", err)
	}
}

func TestDownloadDoesNotBlockOtherRequests(t *testing.T) {
	p := newTestPool(t)
	userID := uuid.New()

	err := p.Download(t.Context(), userID, func(*imapclient.Client) error {
		done := make(chan error, 1)
		go func() {
			done <- p.With(context.Background(), userID, func(c *imapclient.Client) error { return c.Noop().Wait() }, false)
		}()
		select {
		case err := <-done:
			return err
		case <-time.After(5 * time.Second):
			return errors.New("blocked by the download")
		}
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestPoolUsableAfterPanic(t *testing.T) {
	p := newTestPool(t)
	userID := uuid.New()

	func() {
		defer func() {
			if recover() == nil {
				t.Error("expected the panic to propagate")
			}
		}()
		p.With(t.Context(), userID, func(*imapclient.Client) error { panic("boom") }, false)
	}()

	done := make(chan error, 1)
	go func() {
		done <- p.With(context.Background(), userID, func(c *imapclient.Client) error {
			return c.Noop().Wait()
		}, false)
	}()

	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("pool is still locked after a panic")
	}
}

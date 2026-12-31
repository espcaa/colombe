package mail

import (
	"context"
	"log"

	"github.com/emersion/go-imap/v2"
	"github.com/google/uuid"
)

// only one per user for all of their tabs!
type watcher struct {
	tabs map[chan struct{}]bool
	stop context.CancelFunc
}

// gets a value when an email arrives in the inbox, and stays open as long as the tab does
func (p *Pool) Watch(userID uuid.UUID) (newMail <-chan struct{}, leave func()) {
	p.mu.Lock()
	defer p.mu.Unlock()

	tab := make(chan struct{}, 1)
	w := p.watchers[userID]
	if w == nil {
		ctx, stop := context.WithCancel(context.Background())
		w = &watcher{tabs: map[chan struct{}]bool{}, stop: stop}
		p.watchers[userID] = w
		go p.watch(ctx, userID, w)
	} else {
		tab <- struct{}{} // something could have arrived before this tab joined
	}
	w.tabs[tab] = true

	return tab, func() {
		p.mu.Lock()
		defer p.mu.Unlock()

		delete(w.tabs, tab)
		if len(w.tabs) == 0 {
			p.removeWatcher(userID, w)
		}
	}
}

func (p *Pool) watch(ctx context.Context, userID uuid.UUID, w *watcher) {
	err := p.idle(ctx, userID, func() {
		p.mu.Lock()
		defer p.mu.Unlock()
		for tab := range w.tabs {
			select {
			case tab <- struct{}{}:
			default: // it already has one waiting
			}
		}
	})
	if ctx.Err() == nil {
		log.Printf("stopped watching the inbox: %v", err)
	}

	p.mu.Lock()
	defer p.mu.Unlock()
	p.removeWatcher(userID, w)
	for tab := range w.tabs {
		close(tab)
	}
}

// must be called with p.mu held
func (p *Pool) removeWatcher(userID uuid.UUID, w *watcher) {
	w.stop()
	if p.watchers[userID] == w { // a new one could have replaced it
		delete(p.watchers, userID)
	}
}

// calls onMail when an email arrives in the inbox
func (p *Pool) idle(ctx context.Context, userID uuid.UUID, onMail func()) error {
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

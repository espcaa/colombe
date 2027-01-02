package mail

import (
	"bytes"
	"cmp"
	"context"
	"crypto/tls"
	"errors"
	"io"
	"mime"
	"net"
	"regexp"
	"slices"
	"strings"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"
	"github.com/emersion/go-message"
	"github.com/emersion/go-message/charset"
)

const pageSize = 50
const maxBodySize = 2 << 20

// some servers return nothing if we only ask for References
var headerSection = &imap.FetchItemBodySection{Specifier: imap.PartSpecifierHeader, Peek: true}
var firstReference = regexp.MustCompile(`(?im)^References:\s*<([^>\s]+)>`)

var ErrMessageNotFound = errors.New("message not found")

var (
	ErrInvalidConnection = errors.New("invalid connection")
	ErrInvalidEncryption = errors.New("invalid encryption type")
)

type Config struct {
	Host             string
	Port             string
	Encryption       string // "tls", "starttls", or "none"
	AllowInsecureTLS bool
	onMail           func() // only for Watch
}

func connect(ctx context.Context, cfg Config) (net.Conn, *tls.Config, error) {
	addr := net.JoinHostPort(cfg.Host, cfg.Port)
	tlsConfig := &tls.Config{
		InsecureSkipVerify: cfg.AllowInsecureTLS,
		ServerName:         cfg.Host,
	}

	var conn net.Conn
	var err error
	dialer := &net.Dialer{}

	switch cfg.Encryption {
	case "tls":
		conn, err = (&tls.Dialer{NetDialer: dialer, Config: tlsConfig}).DialContext(ctx, "tcp", addr)
	case "starttls", "none":
		conn, err = dialer.DialContext(ctx, "tcp", addr)
	default:
		err = ErrInvalidEncryption
	}
	if err != nil {
		return nil, nil, err
	}

	// set a deadline for everything
	if deadline, ok := ctx.Deadline(); ok {
		conn.SetDeadline(deadline)
	}
	return conn, tlsConfig, nil
}

func dial(ctx context.Context, cfg Config) (*imapclient.Client, net.Conn, error) {
	conn, tlsConfig, err := connect(ctx, cfg)
	if err != nil {
		return nil, nil, err
	}

	options := &imapclient.Options{
		TLSConfig: tlsConfig,
		// add support for non-utf8 charsets
		WordDecoder: &mime.WordDecoder{CharsetReader: charset.Reader},
	}
	if cfg.onMail != nil {
		options.UnilateralDataHandler = &imapclient.UnilateralDataHandler{
			Mailbox: func(data *imapclient.UnilateralDataMailbox) {
				if data.NumMessages != nil {
					cfg.onMail()
				}
			},
		}
	}
	var client *imapclient.Client
	if cfg.Encryption == "starttls" {
		client, err = imapclient.NewStartTLS(conn, options)
		if err != nil {
			conn.Close()
			return nil, nil, err
		}
	} else {
		client = imapclient.New(conn, options)
	}

	return client, conn, nil
}

func FetchPage(c *imapclient.Client, folder string, before uint32) ([]MessageSummary, uint32, error) {
	// select it
	selected, err := c.Select(folder, &imap.SelectOptions{
		ReadOnly: true,
	}).Wait()
	if err != nil {
		return nil, 0, err
	}

	end := selected.NumMessages

	if before > 0 {
		end = min(end, before-1)
	}

	if end == 0 {
		return nil, 0, nil
	}

	start := uint32(1)
	if end > pageSize {
		start = end - pageSize + 1
	}

	var set imap.SeqSet
	set.AddRange(start, end)

	summaries, err := fetchSummaries(c, set)
	if err != nil {
		return nil, 0, err
	}

	var next uint32
	if start > 1 {
		next = start
	}
	return summaries, next, nil
}

// emails that arrived after the one with this uid
func FetchNew(c *imapclient.Client, folder string, after uint32) ([]MessageSummary, error) {
	if _, err := c.Select(folder, &imap.SelectOptions{ReadOnly: true}).Wait(); err != nil {
		return nil, err
	}

	var set imap.UIDSet
	set.AddRange(imap.UID(after+1), 0)

	// the headers have the conversation id
	summaries, err := fetchSummaries(c, set, headerSection)
	for i := range summaries {
		summaries[i].Folder = folder
	}
	return slices.DeleteFunc(summaries, func(m MessageSummary) bool { return m.UID <= after }), err
}

// newest first
func fetchSummaries(c *imapclient.Client, set imap.NumSet, sections ...*imap.FetchItemBodySection) ([]MessageSummary, error) {
	msgs, err := c.Fetch(set, &imap.FetchOptions{
		UID:          true,
		Envelope:     true,
		InternalDate: true,
		BodySection:  sections,
	}).Collect()
	if err != nil {
		return nil, err
	}

	summaries := make([]MessageSummary, 0, len(msgs))
	for _, m := range msgs {
		summaries = append(summaries, toSummary(m))
	}

	slices.SortFunc(summaries, func(a, b MessageSummary) int {
		return cmp.Compare(b.UID, a.UID)
	})
	return summaries, nil
}

// finds all the messages of a conversation, newest first
func FetchThread(c *imapclient.Client, folder, thread string) ([]MessageSummary, error) {
	if thread == "" {
		return nil, nil
	}

	all, err := FetchFolders(c)
	if err != nil {
		return nil, err
	}

	skipped := []imap.MailboxAttr{imap.MailboxAttrDrafts, imap.MailboxAttrJunk, imap.MailboxAttrTrash}
	folders := []string{folder}
	for _, f := range all {
		if f.ImapName != folder && !slices.Contains(skipped, f.Role) {
			folders = append(folders, f.ImapName)
		}
	}

	header := func(key string) imap.SearchCriteria {
		return imap.SearchCriteria{Header: []imap.SearchCriteriaHeaderField{{Key: key, Value: "<" + thread + ">"}}}
	}
	criteria := &imap.SearchCriteria{Or: [][2]imap.SearchCriteria{{
		header("Message-ID"),
		{Or: [][2]imap.SearchCriteria{{header("References"), header("In-Reply-To")}}},
	}}}

	// ask every folder at once, then read the answers
	readOnly := &imap.SelectOptions{ReadOnly: true}
	selects := make([]*imapclient.SelectCommand, len(folders))
	searches := make([]*imapclient.SearchCommand, len(folders))
	for i, name := range folders {
		selects[i] = c.Select(name, readOnly)
		searches[i] = c.UIDSearch(criteria, nil)
	}

	total := 0
	found := make([][]imap.UID, len(folders))
	for i := range folders {
		_, selectErr := selects[i].Wait()
		result, err := searches[i].Wait()
		if err := cmp.Or(selectErr, err); err != nil {
			if isTransportErr(err) {
				return nil, err
			}
			continue // this folder can't be opened, the others can
		}
		found[i] = result.AllUIDs()
		total += len(found[i])
	}

	// only the opened email
	if total == 1 && len(found[0]) == 1 {
		return nil, nil
	}

	fetches := make([]*imapclient.FetchCommand, len(folders))
	for i, uids := range found {
		if len(uids) > 0 {
			c.Select(folders[i], readOnly)
			fetches[i] = c.Fetch(imap.UIDSetNum(uids...), &imap.FetchOptions{
				UID:          true,
				Envelope:     true,
				InternalDate: true,
			})
		}
	}

	var summaries []MessageSummary
	var fetchErr error
	seen := map[string]bool{} // the same email can be in many folders

	for i, fetch := range fetches {
		if fetch == nil {
			continue
		}
		// don't stop at an error, the connection is stuck until everything is read
		msgs, err := fetch.Collect()
		fetchErr = cmp.Or(fetchErr, err)

		for _, m := range msgs {
			if m.Envelope == nil || seen[m.Envelope.MessageID] {
				continue
			}
			seen[m.Envelope.MessageID] = m.Envelope.MessageID != ""

			s := toSummary(m)
			s.Folder = folders[i]
			summaries = append(summaries, s)
		}
	}
	if fetchErr != nil {
		return nil, fetchErr
	}

	slices.SortFunc(summaries, func(a, b MessageSummary) int {
		return b.Date.Compare(a.Date)
	})
	return summaries, nil
}

func toSummary(m *imapclient.FetchMessageBuffer) MessageSummary {
	s := MessageSummary{
		UID:  uint32(m.UID),
		Date: m.InternalDate,
	}
	if m.Envelope != nil {
		s.Subject = m.Envelope.Subject
		s.From = toAddresses(m.Envelope.From)
		s.To = toAddresses(m.Envelope.To)
		s.ReplyTo = toAddresses(m.Envelope.ReplyTo)

		s.Thread = m.Envelope.MessageID
		if len(m.Envelope.InReplyTo) > 0 {
			s.Thread = m.Envelope.InReplyTo[0]
		}
		if ref := firstReference.FindSubmatch(m.FindBodySection(headerSection)); ref != nil {
			s.Thread = string(ref[1])
		}

		if !m.Envelope.Date.IsZero() {
			s.Date = m.Envelope.Date
		}
	}
	return s
}

func toAddresses(in []imap.Address) []Address {
	out := make([]Address, 0, len(in))
	for _, a := range in {
		if a.IsGroupStart() || a.IsGroupEnd() {
			continue
		}
		out = append(out, Address{Name: strings.Trim(a.Name, `"`), Email: a.Addr()})
	}
	return out
}

func FetchMessage(c *imapclient.Client, folder string, uid uint32) (Message, error) {

	message := Message{}

	selected := c.Select(folder, &imap.SelectOptions{ReadOnly: true})

	// before downloading it, get its MIME structure to not download & put in ram everything
	msgs, err := c.Fetch(imap.UIDSetNum(imap.UID(uid)), &imap.FetchOptions{
		UID:          true,
		Envelope:     true,
		InternalDate: true,
		BodySection:  []*imap.FetchItemBodySection{headerSection},
		BodyStructure: &imap.FetchItemBodyStructure{
			Extended: true,
		},
	}).Collect()

	if _, selectErr := selected.Wait(); selectErr != nil {
		return Message{}, selectErr
	}
	if err != nil {
		return Message{}, err
	}
	if len(msgs) == 0 || msgs[0].BodyStructure == nil {
		return Message{}, ErrMessageNotFound
	}

	buf := msgs[0]
	message.MessageSummary = toSummary(buf)

	message.Folder = folder
	if buf.Envelope != nil {
		message.MessageID = buf.Envelope.MessageID
		message.Cc = toAddresses(buf.Envelope.Cc)
	}

	bs := buf.BodyStructure

	var htmlPart, textPart []int
	var htmlMeta, textMeta *imap.BodyStructureSinglePart

	bs.Walk(func(partNum []int, part imap.BodyStructure) bool {
		p, ok := part.(*imap.BodyStructureSinglePart)
		if !ok {
			// is a container
			return true
		}

		attachment := isAttachment(p)
		inline := !attachment &&
			p.ID != "" &&
			strings.HasPrefix(p.MediaType(), "image/")

		if attachment || inline {
			message.Attachments = append(message.Attachments, Attachment{
				Filename:  p.Filename(),
				MIMEType:  p.MediaType(),
				Size:      p.Size,
				Part:      slices.Clone(partNum),
				ContentID: strings.Trim(p.ID, "<>"),
				Inline:    inline,
			})
			return true
		}

		switch p.MediaType() {
		case "text/html":
			if htmlPart == nil {
				htmlPart = slices.Clone(partNum)
				htmlMeta = p
			}
		case "text/plain":
			if textPart == nil {
				textPart = slices.Clone(partNum)
				textMeta = p
			}
		}

		return true
	})

	// only fetch html/text but with a size limit
	var sections []*imap.FetchItemBodySection

	for _, partNum := range [][]int{htmlPart, textPart} {
		if partNum == nil {
			continue
		}

		sections = append(sections, &imap.FetchItemBodySection{
			Part: partNum,
			Peek: true,
			Partial: &imap.SectionPartial{
				Offset: 0,
				Size:   maxBodySize + 1,
			},
		})
	}

	if len(sections) == 0 {
		return message, nil
	}

	bodies, err := c.Fetch(imap.UIDSetNum(imap.UID(uid)), &imap.FetchOptions{
		BodySection: sections,
	}).Collect()
	if err != nil {
		return Message{}, err
	}
	if len(bodies) == 0 {
		return Message{}, ErrMessageNotFound
	}

	for _, section := range sections {
		raw := bodies[0].FindBodySection(section)

		if len(raw) > maxBodySize {
			return Message{}, errors.New("message body too large")
		}

		if slices.Equal(section.Part, htmlPart) {
			message.HTMLBody, err = decodeBody(raw, htmlMeta)
		} else {
			message.TextBody, err = decodeBody(raw, textMeta)
		}

		if err != nil {
			return Message{}, err
		}
	}

	return message, nil
}

func decodeBody(raw []byte, p *imap.BodyStructureSinglePart) (string, error) {
	var header message.Header
	header.SetContentType(p.MediaType(), p.Params)
	header.Set("Content-Transfer-Encoding", p.Encoding)

	entity, err := message.New(header, bytes.NewReader(raw))
	if err != nil && !message.IsUnknownCharset(err) {
		return "", err
	}

	body, err := io.ReadAll(io.LimitReader(entity.Body, maxBodySize+1))
	if err != nil {
		return "", err
	}

	if len(body) > maxBodySize {
		return "", errors.New("decoded body too large")
	}

	return string(body), nil
}

func isAttachment(p *imap.BodyStructureSinglePart) bool {
	if isInlineImage(p) {
		return false
	}
	d := p.Disposition()
	return (d != nil && strings.EqualFold(d.Value, "attachment")) ||
		p.Filename() != "" ||
		!strings.HasPrefix(p.MediaType(), "text/")
}

func isInlineImage(p *imap.BodyStructureSinglePart) bool {
	d := p.Disposition()
	return p.ID != "" && strings.HasPrefix(p.MediaType(), "image/") &&
		(d == nil || !strings.EqualFold(d.Value, "attachment"))
}

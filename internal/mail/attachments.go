package mail

import (
	"encoding/base64"
	"errors"
	"io"
	"mime/quotedprintable"
	"slices"
	"strings"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"
)

func FetchAttachment(
	c *imapclient.Client,
	folder string,
	uid uint32,
	part []int,
	fn func(Attachment, io.Reader) error,
) error {
	selected := c.Select(folder, &imap.SelectOptions{ReadOnly: true})

	// get mime structure
	msgs, err := c.Fetch(imap.UIDSetNum(imap.UID(uid)), &imap.FetchOptions{
		BodyStructure: &imap.FetchItemBodyStructure{
			Extended: true,
		},
	}).Collect()

	if _, selectErr := selected.Wait(); selectErr != nil {
		return selectErr
	}
	if err != nil {
		return err
	}

	if len(msgs) == 0 || msgs[0].BodyStructure == nil {
		return ErrMessageNotFound
	}

	bs := msgs[0].BodyStructure

	// find the specific part
	var target *imap.BodyStructureSinglePart

	bs.Walk(func(partNum []int, p imap.BodyStructure) bool {
		if slices.Equal(partNum, part) {
			target, _ = p.(*imap.BodyStructureSinglePart)
			return false
		}

		return true
	})

	if target == nil || (!isAttachment(target) && !isInlineImage(target)) {
		return ErrMessageNotFound
	}

	attachment := Attachment{
		Filename: target.Filename(),
		MIMEType: target.MediaType(),
		Size:     target.Size,
		Part:     slices.Clone(part),
		Inline:   isInlineImage(target),
	}

	section := &imap.FetchItemBodySection{
		Part: part,
		Peek: true,
	}

	cmd := c.Fetch(imap.UIDSetNum(imap.UID(uid)), &imap.FetchOptions{
		BodySection: []*imap.FetchItemBodySection{section},
	})

	for msg := cmd.Next(); msg != nil; msg = cmd.Next() {
		for item := msg.Next(); item != nil; item = msg.Next() {
			section, ok := item.(imapclient.FetchItemDataBodySection)
			if !ok || section.Literal == nil {
				continue
			}

			if section.Section == nil ||
				!slices.Equal(section.Section.Part, part) {
				continue
			}

			body, err := decodeAttachment(section.Literal, target.Encoding)
			if err != nil {
				return errors.Join(err, cmd.Close())
			}

			err = fn(attachment, body)
			return errors.Join(err, cmd.Close())
		}
	}

	if err := cmd.Close(); err != nil {
		return err
	}

	return ErrMessageNotFound
}

func decodeAttachment(r io.Reader, encoding string) (io.Reader, error) {
	switch strings.ToLower(encoding) {
	case "base64":
		return base64.NewDecoder(base64.StdEncoding, r), nil

	case "quoted-printable":
		return quotedprintable.NewReader(r), nil

	case "7bit", "8bit", "binary", "":
		return r, nil

	default:
		return nil, errors.New("unsupported transfer encoding")
	}
}

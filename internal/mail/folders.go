package mail

import (
	"cmp"
	"slices"
	"strings"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"
)

type Folder struct {
	Name     string
	ImapName string
	Role     imap.MailboxAttr
	Unreads  *uint32
}

// order in which they'll be shown
var folderRoles = []imap.MailboxAttr{
	imap.MailboxAttrDrafts,
	imap.MailboxAttrSent,
	imap.MailboxAttrArchive,
	imap.MailboxAttrJunk,
	imap.MailboxAttrTrash,
}

func FetchFolders(c *imapclient.Client) ([]Folder, error) {
	var options *imap.ListOptions

	// get the unread counts in the same round trip if the server can do it
	if caps := c.Caps(); caps.Has(imap.CapListStatus) {
		options = &imap.ListOptions{
			ReturnStatus:     &imap.StatusOptions{NumUnseen: true},
			ReturnSpecialUse: caps.Has(imap.CapSpecialUse),
		}
	}

	list, err := c.List("", "*", options).Collect()
	if err != nil {
		return nil, err
	}

	folders := make([]Folder, 0, len(list))
	for _, l := range list {
		// these only exist to hold other folders, they can't be opened
		if hasAttr(l.Attrs, imap.MailboxAttrNoSelect) || hasAttr(l.Attrs, imap.MailboxAttrNonExistent) {
			continue
		}

		f := Folder{Name: l.Mailbox, ImapName: l.Mailbox}
		if strings.EqualFold(l.Mailbox, "INBOX") {
			f.Name = "Inbox"
		}
		for _, role := range folderRoles {
			if hasAttr(l.Attrs, role) {
				f.Role = role
				break
			}
		}
		if l.Status != nil {
			f.Unreads = l.Status.NumUnseen
		}
		folders = append(folders, f)
	}

	slices.SortFunc(folders, func(a, b Folder) int {
		return cmp.Or(
			cmp.Compare(folderRank(a), folderRank(b)),
			strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)),
		)
	})
	return folders, nil
}

// inbox first, then special folders, then custom ones
func folderRank(f Folder) int {
	if strings.EqualFold(f.ImapName, "INBOX") {
		return -1
	}
	if i := slices.Index(folderRoles, f.Role); i >= 0 {
		return i
	}
	return len(folderRoles)
}

func hasAttr(attrs []imap.MailboxAttr, want imap.MailboxAttr) bool {
	return slices.ContainsFunc(attrs, func(a imap.MailboxAttr) bool {
		return strings.EqualFold(string(a), string(want))
	})
}

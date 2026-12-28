package mail

import "time"

type Address struct {
	Name  string
	Email string
}

type MessageSummary struct {
	UID     uint32 // stable id that we can use in links
	Folder  string
	Thread  string // id of the first message
	From    []Address
	To      []Address
	Subject string
	Date    time.Time
}

type Message struct {
	Truncated bool
	MessageSummary
	MessageID   string
	ReplyTo     []Address
	Cc          []Address
	TextBody    string
	HTMLBody    string
	Attachments []Attachment
}

type Attachment struct {
	Filename  string
	MIMEType  string
	Size      uint32
	Part      []int
	ContentID string
	Inline    bool
}

package components

import (
	"strings"
	"testing"

	"github.com/duvlsag-mail/webmail/internal/mail"
)

func TestMessageAttachments(t *testing.T) {
	inline := mail.Attachment{Inline: true, Filename: "logo.png"}
	file := mail.Attachment{Filename: "file.pdf", Part: []int{1, 2}}
	for _, tc := range []struct {
		name    string
		files   []mail.Attachment
		buttons int
	}{
		{"empty", nil, 0},
		{"inline only", []mail.Attachment{inline}, 0},
		{"mixed", []mail.Attachment{inline, file}, 1},
		{"multiple", []mail.Attachment{file, {Part: []int{3}}}, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			msg := mail.Message{TextBody: "Hello", HTMLBody: "<p>Hello</p>", Attachments: tc.files}
			var out strings.Builder
			if err := MessageView(msg, "INBOX", false, "localhost", "").Render(t.Context(), &out); err != nil {
				t.Fatal(err)
			}
			html := out.String()
			if strings.Count(html, "message-view-attachments") != min(1, tc.buttons) ||
				strings.Count(html, `name="part"`) != tc.buttons || strings.Contains(html, "logo.png") {
				t.Errorf("unexpected attachments in %s", html)
			}
		})
	}
}

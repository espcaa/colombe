package mail

import (
	"slices"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// hides the quoted messages at the end of an email behind a toggle
func foldQuotes(body string) string {
	root := &html.Node{Type: html.ElementNode, Data: "body", DataAtom: atom.Body}
	nodes, err := html.ParseFragment(strings.NewReader(body), root)
	if err != nil {
		return body
	}
	for _, n := range nodes {
		root.AppendChild(n)
	}

	// a quote needs something above it, because some clients wrap the whole email in a blockquote
	var quote *html.Node
	seen := false
	for n := range root.Descendants() {
		inQuote := quote != nil && slices.Contains(slices.Collect(n.Ancestors()), quote)
		if n.DataAtom == atom.Img || n.Type == html.TextNode && strings.TrimSpace(n.Data) != "" {
			seen = true
			if !inQuote {
				quote = nil
			}
		} else if n.DataAtom == atom.Blockquote && seen && quote == nil {
			quote = n
		}
	}
	if quote == nil {
		return body
	}

	first := quote
	for n := quote.PrevSibling; n != nil; n = n.PrevSibling {
		if text := nodeText(n); text != "" {
			if isAttribution(text) {
				first = n
			}
			break
		}
	}

	details := &html.Node{Type: html.ElementNode, Data: "details", DataAtom: atom.Details}
	summary := &html.Node{Type: html.ElementNode, Data: "summary", DataAtom: atom.Summary}
	summary.AppendChild(&html.Node{Type: html.TextNode, Data: "Quoted text"})
	details.AppendChild(summary)
	quote.Parent.InsertBefore(details, first)
	for n := first; ; {
		next := n.NextSibling
		details.Parent.RemoveChild(n)
		details.AppendChild(n)
		if n == quote {
			break
		}
		n = next
	}

	var out strings.Builder
	for n := range root.ChildNodes() {
		if err := html.Render(&out, n); err != nil {
			return body
		}
	}
	return out.String()
}

// separates the "> ..." lines at the end of a plain text email from the rest
func SplitQuote(text string) (body, quote string) {
	lines := strings.Split(text, "\n")
	start, quoted := len(lines), false
	for start > 0 {
		line := strings.TrimSpace(lines[start-1])
		if line != "" && !strings.HasPrefix(line, ">") {
			break
		}
		quoted = quoted || line != ""
		start--
	}
	if !quoted {
		return text, ""
	}

	if start > 0 && isAttribution(lines[start-1]) {
		start--
	} else if start > 1 && isAttribution(lines[start-2]+lines[start-1]) {
		start -= 2
	}

	body = strings.TrimSpace(strings.Join(lines[:start], "\n"))
	if body == "" {
		return text, ""
	}
	return body, strings.TrimSpace(strings.Join(lines[start:], "\n"))
}

type QuoteBlock struct {
	Text        string
	Quoted      bool
	Attribution bool
}

func QuoteBlocks(text string) []QuoteBlock {
	var blocks []QuoteBlock
	for line := range strings.Lines(text) {
		line, quoted := strings.CutPrefix(line, ">")
		if quoted {
			line = strings.TrimPrefix(line, " ")
		}
		attribution := !quoted && isAttribution(line)
		if len(blocks) == 0 || attribution || blocks[len(blocks)-1].Attribution || blocks[len(blocks)-1].Quoted != quoted {
			blocks = append(blocks, QuoteBlock{Quoted: quoted, Attribution: attribution})
		}
		blocks[len(blocks)-1].Text += line
	}
	return blocks
}

// attributions are the "On 27 Dec 2026, at 16:14, Alice wrote:" things
func isAttribution(text string) bool {
	text = strings.TrimSpace(text)
	return len(text) < 300 && strings.HasSuffix(text, ":") && strings.ContainsAny(text, "0123456789")
}

func nodeText(n *html.Node) string {
	text := ""
	if n.Type == html.TextNode {
		text = n.Data
	}
	for d := range n.Descendants() {
		if d.Type == html.TextNode {
			text += d.Data
		}
	}
	return strings.TrimSpace(text)
}

package mail

import (
	"fmt"
	"html"
	"regexp"
	"strings"

	"github.com/duvlsag-mail/webmail/static"
	"github.com/microcosm-cc/bluemonday"
)

const (
	emailCSP = `<meta http-equiv="Content-Security-Policy" content="default-src 'none'; img-src %s; style-src 'unsafe-inline'; font-src data: http://%s; form-action 'none'; base-uri 'none'">`

	quoteStyle = `<style>summary{width:fit-content;margin:.5rem 0;color:#666;cursor:pointer}details blockquote{margin:0!important;padding-left:.75rem!important;border-left:2px solid #ccc!important;color:#666}</style>`

	// don't tell image hosts which page the request came from
	noReferrer = `<meta name="referrer" content="no-referrer">`
)

// for emails that don't choose a font
var fontPath = static.Path("fonts/rubik-latin-wght-normal.woff2")
var emailFont = `<style>@font-face{font-family:Rubik;src:url(` + fontPath + `);font-weight:300 900}body{font-family:Rubik,sans-serif}</style>`

var policy = emailPolicy()

var remoteImage = regexp.MustCompile(`<img [^>]*src="https:`)

func HasRemoteImages(htmlBody string) bool {
	return remoteImage.MatchString(policy.Sanitize(htmlBody))
}

func emailPolicy() *bluemonday.Policy {
	p := bluemonday.UGCPolicy()

	// old email things
	p.AllowAttrs("align", "valign", "width", "height", "bgcolor", "border",
		"cellpadding", "cellspacing").OnElements("table", "tr", "td", "th", "img", "div", "p")

	// inline styles or everything will break
	p.AllowAttrs("style").Globally()

	p.AllowStyles(
		"color", "background-color",
		"font-family", "font-size", "font-weight", "font-style",
		"line-height", "letter-spacing", "word-spacing",
		"text-align", "text-decoration", "text-transform",
		"white-space", "word-break", "overflow-wrap",

		"width", "min-width", "max-width",

		"margin", "margin-top", "margin-bottom",
		"margin-left", "margin-right",

		"padding", "padding-top", "padding-bottom",
		"padding-left", "padding-right",

		"border", "border-radius", "border-collapse",
		"border-spacing", "border-color", "border-style",
		"border-width", "border-top", "border-bottom",
		"border-left", "border-right",

		"display", "vertical-align", "box-sizing",
		"overflow", "opacity", "table-layout",
	).Globally()

	// how apple mail marks quotes
	p.AllowAttrs("type").Matching(regexp.MustCompile(`^cite$`)).OnElements("blockquote")

	// embedded images
	p.AllowURLSchemes("cid")

	// no vh: the iframe is as tall as its content, so they would make each other grow forever
	p.AllowStyles("height", "min-height", "max-height").
		Matching(regexp.MustCompile(`(?i)^([\d.]+(px|pt|r?em|%)?|auto|none)$`)).Globally()

	// links open in a new tab, with noopener added automatically
	p.AddTargetBlankToFullyQualifiedLinks(true)

	return p
}

func SanitizeHTML(htmlBody string, allowImages bool, host string, images map[string]string) string {
	// bluemonday step
	sanitized := foldQuotes(policy.Sanitize(htmlBody))

	for id, url := range images {
		sanitized = strings.ReplaceAll(sanitized, `src="cid:`+html.EscapeString(id)+`"`, `src="`+html.EscapeString(url)+`"`)
	}

	// add the csp, there's always one, allowImages only opens img-src to https
	// 'self' doesn't work in firefox's srcdoc iframes, so use the host (http:// also allows https)
	imgSrc := "data: http://" + host + "/mail/attachment"
	if allowImages {
		imgSrc += " https:"
	}

	return fmt.Sprintf(emailCSP, imgSrc, host+fontPath) + noReferrer + emailFont + quoteStyle + sanitized
}

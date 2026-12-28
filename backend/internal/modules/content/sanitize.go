package content

import "github.com/microcosm-cc/bluemonday"

// bodyPolicy is an allowlist matching what the admin rich-text editor emits.
// Everything else (script, iframe, on* handlers, javascript: URLs, other styles) is dropped.
var bodyPolicy = newBodyPolicy()

func newBodyPolicy() *bluemonday.Policy {
	p := bluemonday.NewPolicy()
	p.AllowElements("p", "br", "strong", "em", "u", "s", "code", "pre", "blockquote",
		"h1", "h2", "h3", "ul", "ol", "li", "hr")
	// media:// is the managed media token (see EmbeddedMedia).
	p.AllowURLSchemes("http", "https", "mailto", "tel", "media")
	p.AllowAttrs("href").OnElements("a")
	p.RequireNoReferrerOnLinks(true)
	p.AllowStyles("text-align").
		MatchingEnum("left", "center", "right", "justify").
		OnElements("p", "h1", "h2", "h3")
	return p
}

// sanitizeBody runs after checkBody, so the stored value is always allowlisted HTML.
func sanitizeBody(body string) string { return bodyPolicy.Sanitize(body) }

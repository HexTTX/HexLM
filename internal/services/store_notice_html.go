package services

import (
	stdhtml "html"
	"net/url"
	"strings"

	"github.com/microcosm-cc/bluemonday"
	xhtml "golang.org/x/net/html"
)

// storeNoticeElements is the formatting a store notice keeps.
var storeNoticeElements = []string{"p", "br", "strong", "b", "em", "i", "u", "s", "del", "ul", "ol", "li", "a"}

var storeNoticePolicy = newStoreNoticePolicy()

func newStoreNoticePolicy() *bluemonday.Policy {
	policy := bluemonday.NewPolicy()
	policy.AllowElements(storeNoticeElements...)
	policy.AllowAttrs("href").OnElements("a")
	policy.AllowURLSchemes("http", "https")
	policy.RequireParseableURLs(true)
	return policy
}

// SanitizeStoreNoticeHTML drops markup outside the notice's formatting and links that are not
// http or https.
func SanitizeStoreNoticeHTML(content string) string {
	return storeNoticePolicy.Sanitize(content)
}

// normalizeStoreNoticeContent sanitizes HTML, and turns text without any allowed tag into one
// paragraph that keeps its line breaks.
func normalizeStoreNoticeContent(content string) string {
	content = strings.TrimSpace(content)
	if content == "" {
		return ""
	}
	if !hasStoreNoticeMarkup(content) {
		content = strings.ReplaceAll(strings.ReplaceAll(content, "\r\n", "\n"), "\r", "\n")
		return "<p>" + strings.ReplaceAll(stdhtml.EscapeString(content), "\n", "<br>") + "</p>"
	}
	return strings.TrimSpace(SanitizeStoreNoticeHTML(content))
}

func hasStoreNoticeMarkup(content string) bool {
	tokenizer := xhtml.NewTokenizer(strings.NewReader(content))
	for {
		switch tokenizer.Next() {
		case xhtml.ErrorToken:
			return false
		case xhtml.StartTagToken, xhtml.EndTagToken, xhtml.SelfClosingTagToken:
			name, _ := tokenizer.TagName()
			for _, element := range storeNoticeElements {
				if strings.EqualFold(string(name), element) {
					return true
				}
			}
		}
	}
}

// storeNoticeTextLength counts the characters a buyer reads, markup left out.
func storeNoticeTextLength(content string) int {
	return len([]rune(strings.TrimSpace(stdhtml.UnescapeString(bluemonday.StrictPolicy().Sanitize(content)))))
}

// isHTTPURL accepts absolute http and https addresses without credentials in them.
func isHTTPURL(value string) bool {
	parsed, err := url.Parse(strings.TrimSpace(value))
	return err == nil && parsed.Host != "" && parsed.User == nil && (parsed.Scheme == "http" || parsed.Scheme == "https")
}

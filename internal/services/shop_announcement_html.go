/******************************************************************************
 *  File: internal/services/shop_announcement_html.go
 *  Description: Business service for shop / announcement, exposing SanitizeShopAnnouncementHTML, NormalizeShopAnnouncementContent, HasShopAnnouncementContent
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-20
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

package services

import (
	stdhtml "html"
	"net/url"
	"strings"

	"github.com/microcosm-cc/bluemonday"
	xhtml "golang.org/x/net/html"
)

var shopAnnouncementHTMLPolicy = newShopAnnouncementHTMLPolicy()

func newShopAnnouncementHTMLPolicy() *bluemonday.Policy {
	policy := bluemonday.NewPolicy()
	policy.AllowElements("p", "br", "strong", "b", "em", "i", "u", "s", "del", "ul", "ol", "li", "a")
	policy.AllowAttrs("href").OnElements("a")
	policy.AllowURLSchemes("http", "https")
	policy.RequireParseableURLs(true)
	return policy
}

// SanitizeShopAnnouncementHTML removes markup outside the small announcement
// formatting vocabulary and rejects unsafe link protocols.
func SanitizeShopAnnouncementHTML(content string) string {
	return shopAnnouncementHTMLPolicy.Sanitize(content)
}

// NormalizeShopAnnouncementContent accepts both rich HTML and legacy plain text.
func NormalizeShopAnnouncementContent(content string) string {
	content = strings.TrimSpace(content)
	if content == "" {
		return ""
	}
	if !containsAllowedShopAnnouncementMarkup(content) {
		escaped := escapeShopAnnouncementText(content)
		return `<p>` + strings.ReplaceAll(escaped, "\n", "<br>") + `</p>`
	}
	return SanitizeShopAnnouncementHTML(content)
}

var allowedShopAnnouncementElements = map[string]struct{}{
	"p": {}, "br": {}, "strong": {}, "b": {}, "em": {}, "i": {}, "u": {}, "s": {}, "del": {},
	"ul": {}, "ol": {}, "li": {}, "a": {},
}

func containsAllowedShopAnnouncementMarkup(content string) bool {
	tokenizer := xhtml.NewTokenizer(strings.NewReader(content))
	for {
		tokenType := tokenizer.Next()
		if tokenType == xhtml.ErrorToken {
			return false
		}
		if tokenType != xhtml.StartTagToken && tokenType != xhtml.EndTagToken {
			continue
		}
		name, _ := tokenizer.TagName()
		if _, ok := allowedShopAnnouncementElements[strings.ToLower(string(name))]; ok {
			return true
		}
	}
}

func escapeShopAnnouncementText(value string) string {
	value = strings.ReplaceAll(value, "\r\n", "\n")
	value = strings.ReplaceAll(value, "\r", "\n")
	return stdhtml.EscapeString(value)
}

func hasShopAnnouncementText(value string) bool {
	return HasShopAnnouncementContent(value)
}

// HasShopAnnouncementContent reports whether sanitized announcement HTML contains visible text.
func HasShopAnnouncementContent(value string) bool {
	return shopAnnouncementVisibleTextLength(value) > 0
}

func shopAnnouncementVisibleTextLength(value string) int {
	return len([]rune(strings.TrimSpace(bluemonday.StrictPolicy().Sanitize(value))))
}

func isSafeShopAnnouncementURL(value string) bool {
	parsed, err := url.Parse(strings.TrimSpace(value))
	return err == nil && parsed.Host != "" && parsed.User == nil && (parsed.Scheme == "http" || parsed.Scheme == "https")
}

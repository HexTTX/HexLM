package oauthlogin

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"html/template"
	"net/http"
	"net/url"
	"strings"
	"time"

	"hexlm/internal/kit"
	"hexlm/internal/oidc"
	"hexlm/internal/services"

	"go.uber.org/zap"
	"gorm.io/gorm"
)

// Result is what the callback page tells the person about the authorization.
type Result int

// Results of a callback.
const (
	ResultDone Result = iota
	ResultDenied
	ResultExpired
	ResultFailed
)

// Page is what the callback page shows.
type Page struct {
	Result  Result
	AppName string
}

// Callback settles tickets from what the provider sends the browser back with.
type Callback struct {
	DB       *gorm.DB
	Tickets  *Tickets
	Exchange Exchanger
}

// Handle reads the code and the state of one callback. A state that names no live ticket of this
// issuer is an expired authorization; a missing code means the person declined. The outcome is
// written to the ticket, where the polling terminal finds it; the page only reports this step.
func (c *Callback) Handle(ctx context.Context, issuer string, query url.Values, now time.Time) Page {
	ticket, err := c.Tickets.ByState(ctx, strings.TrimSpace(query.Get("state")), now)
	if err != nil {
		logWarn("oauth callback could not read its ticket", err, issuer)
		return Page{Result: ResultFailed}
	}
	if ticket == nil || ticket.Issuer != issuer {
		return Page{Result: ResultExpired}
	}
	page := Page{AppName: ticket.AppName}
	switch ticket.Status {
	case StatusAuthorized:
		page.Result = ResultDone
		return page
	case StatusFailed:
		page.Result = failedResult(ticket.Reason)
		return page
	}
	code := strings.TrimSpace(query.Get("code"))
	if code == "" {
		page.Result = c.fail(ctx, ticket, ReasonDenied, now)
		return page
	}
	if services.IsOrgProviderID(issuer) {
		return c.organization(ctx, ticket, issuer, code, page, now)
	}
	app, err := services.NewOAuthAppService(c.DB).EnabledOAuthApp(ticket.OwnerID, issuer)
	if err != nil || app == nil {
		if err != nil {
			logWarn("oauth callback could not read the sign-in app", err, issuer)
		}
		page.Result = c.fail(ctx, ticket, ReasonAppUnavailable, now)
		return page
	}
	subject, err := c.Exchange.Exchange(ctx, *app, code, services.OAuthCallbackURL(issuer))
	if err != nil {
		logWarn("oauth callback could not trade the code", err, issuer)
		page.Result = c.fail(ctx, ticket, ReasonExchangeFailed, now)
		return page
	}
	if err := c.Tickets.Settle(ctx, ticket, subject, "", now); err != nil {
		logWarn("oauth callback could not settle its ticket", err, issuer)
		page.Result = ResultFailed
		return page
	}
	page.Result = ResultDone
	return page
}

// organization trades the code at an organization's identity source and checks its ID token, so
// the ticket carries the person's subject and name.
func (c *Callback) organization(ctx context.Context, ticket *Ticket, providerID, code string, page Page, now time.Time) Page {
	source, err := services.OrgProviderForSignIn(c.DB, ticket.AppID, providerID)
	if err != nil {
		logWarn("oauth callback could not read the identity source", err, providerID)
		page.Result = c.fail(ctx, ticket, ReasonAppUnavailable, now)
		return page
	}
	person, err := services.OIDCClient().Redeem(ctx, oidc.Exchange{
		Issuer: source.Provider.IssuerURL, ClientID: source.Provider.ClientID, ClientSecret: source.ClientSecret, Code: code,
		RedirectURI: services.OAuthCallbackURL(providerID), Verifier: ticket.Verifier, Nonce: ticket.Nonce,
	})
	if err != nil {
		logWarn("oauth callback could not redeem the code at the identity source", err, providerID)
		reason := ReasonExchangeFailed
		if errors.Is(err, oidc.ErrUnreachable) {
			reason = ReasonIdpUnreachable
		}
		page.Result = c.fail(ctx, ticket, reason, now)
		return page
	}
	ticket.DisplayName = person.Name
	if err := c.Tickets.Settle(ctx, ticket, person.Subject, "", now); err != nil {
		logWarn("oauth callback could not settle its ticket", err, providerID)
		page.Result = ResultFailed
		return page
	}
	page.Result = ResultDone
	return page
}

func (c *Callback) fail(ctx context.Context, ticket *Ticket, reason string, now time.Time) Result {
	if err := c.Tickets.Settle(ctx, ticket, "", reason, now); err != nil {
		logWarn("oauth callback could not settle its ticket", err, ticket.Issuer)
	}
	return failedResult(reason)
}

func failedResult(reason string) Result {
	if reason == ReasonDenied {
		return ResultDenied
	}
	return ResultFailed
}

func logWarn(message string, err error, issuer string) {
	if kit.Logger != nil {
		kit.Logger.Warn(message, zap.String("issuer", issuer), zap.Error(err))
	}
}

// pageStyle is the only style of the page; the content security policy allows it by hash, so
// nothing else can run or style the page.
const pageStyle = `:root{color-scheme:light dark;--bg:#f6f7f9;--card:#fff;--text:#1f2329;--muted:#646a73;--ok:#16a34a;--bad:#dc2626;--line:#e4e6eb}
@media (prefers-color-scheme:dark){:root{--bg:#141518;--card:#1e2024;--text:#e8eaed;--muted:#9aa0a6;--ok:#4ade80;--bad:#f87171;--line:#2c2f35}}
*{box-sizing:border-box}body{margin:0;min-height:100vh;display:flex;align-items:center;justify-content:center;padding:16px;background:var(--bg);color:var(--text);font:15px/1.6 system-ui,-apple-system,"PingFang SC","Microsoft YaHei",sans-serif}
main{width:100%;max-width:400px;padding:32px 24px;border:1px solid var(--line);border-radius:12px;background:var(--card);text-align:center}
svg{width:48px;height:48px}.ok{color:var(--ok)}.bad{color:var(--bad)}h1{margin:12px 0 8px;font-size:20px}p{margin:0;color:var(--muted)}`

var pageStyleHash = func() string {
	sum := sha256.Sum256([]byte(pageStyle))
	return "'sha256-" + base64.StdEncoding.EncodeToString(sum[:]) + "'"
}()

var pageTemplate = template.Must(template.New("callback").Parse(`<!doctype html>
<html lang="zh-CN">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<meta name="robots" content="noindex">
<title>{{.Title}}</title>
<style>{{.Style}}</style>
</head>
<body>
<main>
{{if .OK}}<svg class="ok" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><circle cx="12" cy="12" r="10"/><path d="m8 12 3 3 5-6"/></svg>{{else}}<svg class="bad" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><circle cx="12" cy="12" r="10"/><path d="m15 9-6 6M9 9l6 6"/></svg>{{end}}
<h1>{{.Title}}</h1>
<p>{{.Message}}</p>
</main>
</body>
</html>
`))

// pageText returns the title and the sentence of a result. Without the software's name, which an
// unknown ticket does not have, the page says "the software".
func pageText(page Page) (bool, string, string) {
	back := "软件"
	if page.AppName != "" {
		back = "「" + page.AppName + "」"
	}
	switch page.Result {
	case ResultDone:
		return true, "授权完成", "请回到" + back + "继续，这个页面可以关掉了。"
	case ResultDenied:
		return false, "没有完成授权", "你取消了授权，请回到" + back + "重新发起。"
	case ResultExpired:
		return false, "没有完成授权", "这次授权已失效，请回到" + back + "重新发起。"
	}
	return false, "没有完成授权", "换取身份失败，请稍后回到" + back + "重新发起。"
}

// WritePage renders the callback page. It carries no script, is never cached, and sends no
// referrer, so the code in the address does not follow any link.
func WritePage(w http.ResponseWriter, page Page) {
	ok, title, message := pageText(page)
	header := w.Header()
	header.Set("Content-Type", "text/html; charset=utf-8")
	header.Set("Cache-Control", "no-store")
	header.Set("Referrer-Policy", "no-referrer")
	header.Set("X-Robots-Tag", "noindex")
	header.Set("Content-Security-Policy", "default-src 'none'; style-src "+pageStyleHash+"; base-uri 'none'; form-action 'none'; frame-ancestors 'none'")
	w.WriteHeader(http.StatusOK)
	_ = pageTemplate.Execute(w, struct {
		OK             bool
		Title, Message string
		Style          template.CSS
	}{ok, title, message, template.CSS(pageStyle)}) // #nosec G203 -- pageStyle is a constant of this file, never input
}

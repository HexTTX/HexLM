package api

import (
	"slices"
	"sync"
	"time"

	"hexlm/internal/oauthlogin"
	"hexlm/internal/services"

	"github.com/gin-gonic/gin"
)

// oauthCallback settles third-party tickets. It keeps them in the process-wide cache, the store the
// terminal handlers read, and trades codes over the client that refuses private addresses.
var oauthCallback = sync.OnceValue(func() *oauthlogin.Callback {
	return &oauthlogin.Callback{Tickets: oauthlogin.NewTickets(nil), Exchange: oauthlogin.NewHTTPExchanger()}
})

// OAuthCallback serves GET /api/oauth/callback/:issuer, where a provider sends the browser back
// after the person authorized or declined. It answers a small page for the person; the terminal
// learns the outcome from its ticket.
func OAuthCallback(c *gin.Context) {
	issuer := c.Param("issuer")
	page := oauthlogin.Page{Result: oauthlogin.ResultExpired}
	if slices.Contains(services.OAuthIssuers, issuer) || services.IsOrgProviderID(issuer) {
		page = oauthCallback().Handle(c.Request.Context(), issuer, c.Request.URL.Query(), time.Now())
	}
	oauthlogin.WritePage(c.Writer, page)
}

package api

import (
	"context"
	"sync"
	"time"

	"hexlm/internal/kit"
	"hexlm/internal/services"
	"hexlm/internal/termauth"
	"hexlm/internal/termops"
	"hexlm/internal/termserver"
	"hexlm/internal/termsession"

	"github.com/gin-gonic/gin"
)

// termFrameServer runs the terminal frame pipeline. It is built on the first request, after the
// configuration has loaded, because the bootstrap caps are read once; the session store, cache
// and rate limiter still resolve at each request.
var termFrameServer = sync.OnceValue(func() *termserver.Server {
	bootstrap := termauth.New(termauth.Options{})
	return termserver.New(termserver.Options{
		FirstAuth:      bootstrap.FirstAuth(),
		Reissue:        bootstrap.Reissue(),
		Daily:          termops.New(termops.Options{Passwords: bootstrap, Tickets: bootstrap.Tickets()}),
		Risk:           riskSink{},
		Releases:       bootstrap,
		Presence:       presenceSink{},
		Requests:       requestSink{},
		SessionDrift:   sessionDriftSink{},
		RejectSigner:   bootstrap.SignReject,
		GraceRefresher: bootstrap.RefreshGraceGrant,
	})
})

// riskSink hands protocol anomaly streaks to the risk engine, resolving the database at each
// judgment as the handlers above do.
type riskSink struct{}

func (riskSink) FailStreak(ctx context.Context, session termsession.Session, now time.Time) {
	serviceProvider().Risk().FailStreak(ctx, session, now)
}

// presenceSink marks a heartbeat's identity online for the day; a failed mark only costs that
// identity its activity points.
type presenceSink struct{}

func (presenceSink) Online(ctx context.Context, session termsession.Session, now time.Time) {
	_ = services.MarkActive(ctx, serviceProvider().DB(), session.AppID, session.EndUserID, now)
	serviceProvider().Risk().ObserveOnline(session, now)
}

// requestSink hands each daily request's timing to the risk engine.
type requestSink struct{}

func (requestSink) Daily(_ context.Context, session termsession.Session, now time.Time) {
	serviceProvider().Risk().ObserveDaily(session, now)
}

// sessionDriftSink hands the client source of verified heartbeat and daily frames to the risk
// engine so session IP drift and cross-province jumps are caught after sign-in.
type sessionDriftSink struct{}

func (sessionDriftSink) ObserveSessionSource(_ context.Context, session termsession.Session, source string, now time.Time) {
	serviceProvider().Risk().ObserveSessionSource(session, source, now)
}

// TermFrame serves POST /term, the one entry of the terminal protocol. Anything that can be
// answered with a response frame gets 200 and the frame; a body that is not a frame gets 400
// with an empty body.
func TermFrame(c *gin.Context) {
	status, frame := termFrameServer().Serve(c.Request.Context(), kit.NormalizeClientSource(c.ClientIP()), c.Request.Body)
	if frame == nil {
		c.Status(status)
		return
	}
	c.Data(status, termserver.ContentType, frame)
}

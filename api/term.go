package api

import (
	"sync"

	"hexlm/internal/termauth"
	"hexlm/internal/termops"
	"hexlm/internal/termserver"

	"github.com/gin-gonic/gin"
)

// termFrameServer runs the terminal frame pipeline. It is built on the first request, after the
// configuration has loaded, because the bootstrap caps are read once; the session store, cache
// and rate limiter still resolve at each request.
var termFrameServer = sync.OnceValue(func() *termserver.Server {
	bootstrap := termauth.New(termauth.Options{})
	return termserver.New(termserver.Options{
		FirstAuth: bootstrap.FirstAuth(),
		Reissue:   bootstrap.Reissue(),
		Daily:     termops.New(termops.Options{Passwords: bootstrap, Tickets: bootstrap.Tickets()}),
	})
})

// TermFrame serves POST /term, the one entry of the terminal protocol. Anything that can be
// answered with a response frame gets 200 and the frame; a body that is not a frame gets 400
// with an empty body.
func TermFrame(c *gin.Context) {
	status, frame := termFrameServer().Serve(c.Request.Context(), c.ClientIP(), c.Request.Body)
	if frame == nil {
		c.Status(status)
		return
	}
	c.Data(status, termserver.ContentType, frame)
}

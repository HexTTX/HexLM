package api

import (
	"hexlm/internal/termserver"

	"github.com/gin-gonic/gin"
)

// termFrameServer runs the terminal frame pipeline. Its dependencies resolve at each request to
// the process-wide session store, cache and rate limiter.
var termFrameServer = termserver.New(termserver.Options{})

// TermFrame serves POST /term, the one entry of the terminal protocol. Anything that can be
// answered with a response frame gets 200 and the frame; a body that is not a frame gets 400
// with an empty body.
func TermFrame(c *gin.Context) {
	status, frame := termFrameServer.Serve(c.Request.Context(), c.ClientIP(), c.Request.Body)
	if frame == nil {
		c.Status(status)
		return
	}
	c.Data(status, termserver.ContentType, frame)
}

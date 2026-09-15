package api

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

// handleBrowserNotificationStream forwards SMS and call notifications to open
// authenticated browser sessions. Browsers decide whether to show them as OS
// notifications based on the permission granted by the user.
func (s *Server) handleBrowserNotificationStream(c *gin.Context) {
	if s.notifyMgr == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "notification service unavailable"})
		return
	}

	c.Header("Content-Type", "text/event-stream")
	c.Header("Cache-Control", "no-cache")
	c.Header("Connection", "keep-alive")
	c.Header("X-Accel-Buffering", "no")

	events, unsubscribe := s.notifyMgr.Subscribe()
	defer unsubscribe()
	c.SSEvent("connected", gin.H{"message": "browser notifications connected"})
	c.Writer.Flush()

	for {
		select {
		case <-c.Request.Context().Done():
			return
		case event, ok := <-events:
			if !ok {
				return
			}
			c.SSEvent("notification", event)
			c.Writer.Flush()
		}
	}
}

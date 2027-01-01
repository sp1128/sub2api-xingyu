package routes

import (
	"github.com/gin-gonic/gin"

	"github.com/Wei-Shaw/sub2api/internal/archive"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
)

func archiveIdentity(
	c *gin.Context,
) (int64, int64, bool) {
	value, exists := c.Get(
		string(middleware.ContextKeyAPIKey),
	)
	if !exists {
		return 0, 0, false
	}

	apiKey, ok := value.(*service.APIKey)
	if !ok || apiKey == nil {
		return 0, 0, false
	}

	if apiKey.ID <= 0 || apiKey.UserID <= 0 {
		return 0, 0, false
	}

	return apiKey.UserID, apiKey.ID, true
}

func useConversationArchive(
	group *gin.RouterGroup,
	a *archive.Archive,
) {
	if a == nil {
		return
	}

	group.Use(
		archive.ConversationArchive(a, archiveIdentity),
	)
}

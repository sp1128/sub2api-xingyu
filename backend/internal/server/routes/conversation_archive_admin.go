package routes

import (
	"errors"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/Wei-Shaw/sub2api/internal/archive"
	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
)

const (
	conversationArchiveDateLayout      = "2006-01-02"
	conversationArchiveDefaultPageSize = 20
	conversationArchiveMaxPageSize     = 100
)

func registerConversationArchiveRoutes(
	admin *gin.RouterGroup,
	a *archive.Archive,
	stepUpAuth middleware.StepUpAuthMiddleware,
) {
	group := admin.Group("/conversation-archive")
	group.Use(gin.HandlerFunc(stepUpAuth))

	group.GET("", func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		c.Header("Pragma", "no-cache")

		if a == nil {
			response.Error(
				c,
				http.StatusServiceUnavailable,
				"conversation archive disabled",
			)
			return
		}

		filter, ok := parseConversationArchiveFilter(c)
		if !ok {
			return
		}

		items, total, err := a.List(c.Request.Context(), filter)
		if err != nil {
			handleConversationArchiveError(c, "list", 0, err)
			return
		}

		if items == nil {
			items = make([]archive.IndexEntry, 0)
		}

		response.Paginated(
			c,
			items,
			total,
			filter.Page,
			filter.PageSize,
		)
	})

	group.GET("/:id", func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		c.Header("Pragma", "no-cache")

		if a == nil {
			response.Error(
				c,
				http.StatusServiceUnavailable,
				"conversation archive disabled",
			)
			return
		}

		id, err := strconv.ParseInt(c.Param("id"), 10, 64)
		if err != nil || id <= 0 {
			response.BadRequest(c, "invalid conversation archive id")
			return
		}

		entry, record, err := a.Detail(c.Request.Context(), id)
		if err != nil {
			handleConversationArchiveError(c, "detail", id, err)
			return
		}

		response.Success(c, gin.H{
			"entry":  entry,
			"record": record,
		})
	})
}

func parseConversationArchiveFilter(
	c *gin.Context,
) (archive.ListFilter, bool) {
	page, pageSize := response.ParsePagination(c)

	if page < 1 {
		page = 1
	}

	if pageSize < 1 {
		pageSize = conversationArchiveDefaultPageSize
	}

	if pageSize > conversationArchiveMaxPageSize {
		pageSize = conversationArchiveMaxPageSize
	}

	filter := archive.ListFilter{
		Email:    strings.TrimSpace(c.Query("email")),
		Model:    strings.TrimSpace(c.Query("model")),
		Page:     page,
		PageSize: pageSize,
	}

	if rawUserID := strings.TrimSpace(c.Query("user_id")); rawUserID != "" {
		userID, err := strconv.ParseInt(rawUserID, 10, 64)
		if err != nil || userID <= 0 {
			response.BadRequest(c, "invalid user_id")
			return archive.ListFilter{}, false
		}

		filter.UserID = userID
	}

	from, err := parseConversationArchiveTime(c.Query("from"), false)
	if err != nil {
		response.BadRequest(
			c,
			"invalid from: expected RFC3339 or YYYY-MM-DD",
		)
		return archive.ListFilter{}, false
	}

	to, err := parseConversationArchiveTime(c.Query("to"), true)
	if err != nil {
		response.BadRequest(
			c,
			"invalid to: expected RFC3339 or YYYY-MM-DD",
		)
		return archive.ListFilter{}, false
	}

	if from != nil && to != nil && !from.Before(*to) {
		response.BadRequest(c, "from must be earlier than to")
		return archive.ListFilter{}, false
	}

	filter.From = from
	filter.To = to

	return filter, true
}

func parseConversationArchiveTime(
	value string,
	endOfDate bool,
) (*time.Time, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil, nil
	}

	if len(value) == len(conversationArchiveDateLayout) {
		date, err := time.ParseInLocation(
			conversationArchiveDateLayout,
			value,
			time.UTC,
		)
		if err != nil {
			return nil, err
		}

		if endOfDate {
			date = date.AddDate(0, 0, 1)
		}

		return &date, nil
	}

	parsed, err := time.Parse(time.RFC3339, value)
	if err != nil {
		return nil, err
	}

	utc := parsed.UTC()
	return &utc, nil
}

func handleConversationArchiveError(
	c *gin.Context,
	operation string,
	id int64,
	err error,
) {
	switch {
	case errors.Is(err, archive.ErrArchiveDisabled):
		response.Error(
			c,
			http.StatusServiceUnavailable,
			"conversation archive disabled",
		)

	case errors.Is(err, archive.ErrNotFound),
		errors.Is(err, archive.ErrObjectNotFound):
		response.Error(
			c,
			http.StatusNotFound,
			"conversation archive not found",
		)

	default:
		log.Printf(
			"[conversation-archive] operation=%s entry_id=%d error=%v",
			operation,
			id,
			err,
		)

		response.Error(
			c,
			http.StatusInternalServerError,
			"internal server error",
		)
	}
}


package http

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"shorter-url/internal/core"
)

// Handler holds dependencies for HTTP endpoints.
type Handler struct {
	service *core.Service
	logger  *slog.Logger
}

// NewRouter wires Gin with base middleware and routes.
func NewRouter(logger *slog.Logger, service *core.Service, apiKey string) *gin.Engine {
	gin.SetMode(gin.ReleaseMode)

	router := gin.New()
	router.Use(gin.Recovery())
	router.Use(RequestLogger(logger))

	h := &Handler{
		service: service,
		logger:  logger,
	}

	router.GET("/healthz", h.handleHealthz)
	router.POST("/ping", h.handlePing)

	api := router.Group("/api")
	protected := api.Group("", RequireAPIKey(apiKey))

	protected.POST("/shorten", h.handleShorten)
	protected.GET("/links", h.handleList)
	api.GET("/stats/:code", h.handleStats)
	protected.DELETE("/:code", h.handleDelete)

	router.GET("/:code", h.handleRedirect)

	return router
}

type shortenRequest struct {
	URL      string  `json:"url"`
	Alias    string  `json:"alias"`
	ExpireAt *string `json:"expireAt"`
}

func (h *Handler) handleHealthz(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

func (h *Handler) handlePing(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"pong": true})
}

func (h *Handler) handleShorten(c *gin.Context) {
	var req shortenRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		respondError(c, http.StatusBadRequest, "invalid_payload", "invalid JSON payload")
		return
	}

	if req.URL == "" {
		respondError(c, http.StatusBadRequest, "invalid_url", "url is required")
		return
	}

	var expire *time.Time
	if req.ExpireAt != nil {
		ts, err := time.Parse(time.RFC3339, *req.ExpireAt)
		if err != nil {
			respondError(c, http.StatusBadRequest, "invalid_expiry", "expireAt must be RFC3339 format")
			return
		}
		expire = &ts
	}

	link, err := h.service.Shorten(c.Request.Context(), core.ShortenParams{
		URL:      req.URL,
		Alias:    req.Alias,
		ExpireAt: expire,
	})
	if err != nil {
		h.handleServiceError(c, err)
		return
	}

	c.JSON(http.StatusCreated, gin.H{
		"code":       link.Code,
		"target":     link.Target,
		"createdAt":  link.CreatedAt.Format(time.RFC3339),
		"expireAt":   formatTimePtr(link.ExpireAt),
		"hitsTotal":  link.HitsTotal,
		"hitsPerDay": cloneHits(link.HitsPerDay),
	})
}

func (h *Handler) handleRedirect(c *gin.Context) {
	code := c.Param("code")
	if code == "" {
		respondError(c, http.StatusNotFound, "not_found", "code not found")
		return
	}

	link, err := h.service.Resolve(c.Request.Context(), code)
	if err != nil {
		h.handleServiceError(c, err)
		return
	}

	c.Redirect(http.StatusMovedPermanently, link.Target)
}

func (h *Handler) handleStats(c *gin.Context) {
	code := c.Param("code")
	if code == "" {
		respondError(c, http.StatusNotFound, "not_found", "code not found")
		return
	}

	link, err := h.service.Stats(c.Request.Context(), code)
	if err != nil {
		h.handleServiceError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code":         link.Code,
		"target":       link.Target,
		"createdAt":    link.CreatedAt.Format(time.RFC3339),
		"expireAt":     formatTimePtr(link.ExpireAt),
		"hitsTotal":    link.HitsTotal,
		"lastAccessAt": formatTimePtr(link.LastAccessAt),
		"hitsPerDay":   cloneHits(link.HitsPerDay),
	})
}

func (h *Handler) handleList(c *gin.Context) {
	links, err := h.service.List(c.Request.Context())
	if err != nil {
		h.handleServiceError(c, err)
		return
	}

	payload := make([]gin.H, 0, len(links))
	for _, link := range links {
		payload = append(payload, gin.H{
			"code":         link.Code,
			"target":       link.Target,
			"createdAt":    link.CreatedAt.Format(time.RFC3339),
			"expireAt":     formatTimePtr(link.ExpireAt),
			"hitsTotal":    link.HitsTotal,
			"lastAccessAt": formatTimePtr(link.LastAccessAt),
			"hitsPerDay":   cloneHits(link.HitsPerDay),
		})
	}

	c.JSON(http.StatusOK, gin.H{"links": payload})
}

func (h *Handler) handleDelete(c *gin.Context) {
	code := c.Param("code")
	if code == "" {
		respondError(c, http.StatusNotFound, "not_found", "code not found")
		return
	}

	if err := h.service.Delete(c.Request.Context(), code); err != nil {
		h.handleServiceError(c, err)
		return
	}

	c.Status(http.StatusNoContent)
}

func (h *Handler) handleServiceError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, core.ErrInvalidURL):
		respondError(c, http.StatusBadRequest, "invalid_url", "url must be a valid http(s) URL")
	case errors.Is(err, core.ErrAliasInvalid):
		respondError(c, http.StatusBadRequest, "invalid_alias", "alias may only include letters, numbers, '-' or '_' and must be 3-64 characters")
	case errors.Is(err, core.ErrInvalidExpiry):
		respondError(c, http.StatusBadRequest, "invalid_expiry", "expireAt must be in the future")
	case errors.Is(err, core.ErrAliasTaken):
		respondError(c, http.StatusConflict, "alias_taken", "alias already in use")
	case errors.Is(err, core.ErrNotFound):
		respondError(c, http.StatusNotFound, "not_found", "code not found")
	case errors.Is(err, core.ErrExpired):
		respondError(c, http.StatusGone, "link_expired", "link has expired")
	case errors.Is(err, core.ErrGenerationFailed):
		respondError(c, http.StatusInternalServerError, "internal_error", "unable to generate alias")
	case errors.Is(err, context.Canceled):
		respondError(c, 499, "request_canceled", "request canceled by client")
	case errors.Is(err, context.DeadlineExceeded):
		respondError(c, http.StatusRequestTimeout, "deadline_exceeded", "request deadline exceeded")
	default:
		respondError(c, http.StatusInternalServerError, "internal_error", "unexpected server error")
	}
}

func respondError(c *gin.Context, status int, code, message string) {
	c.AbortWithStatusJSON(status, gin.H{
		"error": gin.H{
			"code":    code,
			"message": message,
		},
	})
}

func formatTimePtr(t *time.Time) any {
	if t == nil {
		return nil
	}
	ts := t.UTC().Format(time.RFC3339)
	return ts
}

func cloneHits(src map[string]int64) map[string]int64 {
	if src == nil {
		return map[string]int64{}
	}
	dst := make(map[string]int64, len(src))
	for k, v := range src {
		dst[k] = v
	}
	return dst
}

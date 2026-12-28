package api

import (
	"context"
	"net/http"
	"sync"
	"time"

	"github.com/Nodesfornoses/site-qa-monitor/internal/checker"
	"github.com/gin-gonic/gin"
)

// Store keeps the latest reports in memory for the HTTP API.
type Store struct {
	mu      sync.RWMutex
	reports map[string]checker.SiteReport
}

func NewStore() *Store {
	return &Store{reports: map[string]checker.SiteReport{}}
}

func (s *Store) Put(r checker.SiteReport) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.reports[r.URL] = r
}

func (s *Store) All() []checker.SiteReport {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]checker.SiteReport, 0, len(s.reports))
	for _, r := range s.reports {
		out = append(out, r)
	}
	return out
}

// NewRouter builds the Gin HTTP API.
func NewRouter(store *Store, client *http.Client) *gin.Engine {
	gin.SetMode(gin.ReleaseMode)
	r := gin.New()
	r.Use(gin.Recovery())

	r.GET("/healthz", func(c *gin.Context) { c.JSON(http.StatusOK, gin.H{"status": "ok"}) })

	r.GET("/api/reports", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"reports": store.All()})
	})

	r.POST("/api/check", func(c *gin.Context) {
		var req struct {
			URL string `json:"url" binding:"required"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "url is required"})
			return
		}
		ctx, cancel := context.WithTimeout(c.Request.Context(), 20*time.Second)
		defer cancel()
		rep := checker.CheckSite(ctx, client, req.URL)
		store.Put(rep)
		c.JSON(http.StatusOK, rep)
	})

	r.POST("/api/check-batch", func(c *gin.Context) {
		var req struct {
			URLs []string `json:"urls" binding:"required"`
		}
		if err := c.ShouldBindJSON(&req); err != nil || len(req.URLs) == 0 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "urls is required"})
			return
		}
		ctx, cancel := context.WithTimeout(c.Request.Context(), 60*time.Second)
		defer cancel()
		reports := checker.CheckSites(ctx, client, req.URLs, 4)
		for _, rep := range reports {
			store.Put(rep)
		}
		c.JSON(http.StatusOK, gin.H{"reports": reports})
	})

	return r
}

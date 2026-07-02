package api

import (
	"net/http"
	"path/filepath"

	"github.com/gin-gonic/gin"
)

func NewRouter(cfg Config) *gin.Engine {
	gin.SetMode(gin.ReleaseMode)
	router := gin.New()
	router.Use(gin.Recovery())
	router.Use(hlsHeaders())

	router.POST("/api/upload", uploadHandler(cfg))
	router.GET("/api/videos/:id/status", statusHandler(cfg))
	router.StaticFS("/hls", http.Dir(cfg.HLSOutputDir))

	return router
}

func hlsHeaders() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Writer.Header().Set("Access-Control-Allow-Origin", "*")
		c.Writer.Header().Set("Access-Control-Allow-Methods", "GET, OPTIONS")
		c.Writer.Header().Set("Access-Control-Allow-Headers", "Range, Content-Type")
		if c.Request.Method == http.MethodOptions {
			c.AbortWithStatus(http.StatusNoContent)
			return
		}

		switch filepath.Ext(c.Request.URL.Path) {
		case ".m3u8":
			c.Writer.Header().Set("Content-Type", "application/vnd.apple.mpegurl")
		case ".ts":
			c.Writer.Header().Set("Content-Type", "video/mp2t")
		}
		c.Next()
	}
}

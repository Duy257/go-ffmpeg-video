// Package api cung cấp HTTP handlers cho upload video, tra cứu trạng thái, và phục vụ HLS.
package api

import (
	"net/http"
	"path/filepath"

	"github.com/gin-gonic/gin"
)

// NewRouter tạo Gin router với các endpoint và middleware.
func NewRouter(cfg Config) *gin.Engine {
	gin.SetMode(gin.ReleaseMode)
	router := gin.New()
	router.Use(gin.Recovery())
	router.Use(hlsHeaders()) // Gắn CORS headers và Content-Type cho HLS files

	router.POST("/api/upload", uploadHandler(cfg))
	router.GET("/api/videos", listVideosHandler(cfg))
	router.GET("/api/videos/:id/status", statusHandler(cfg))
	router.StaticFS("/hls", http.Dir(cfg.HLSOutputDir)) // Phục vụ static HLS files

	return router
}

// hlsHeaders trả về middleware thêm CORS headers và Content-Type phù hợp cho HLS.
// Cho phép Range header để hỗ trợ seeking khi phát video.
func hlsHeaders() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Writer.Header().Set("Access-Control-Allow-Origin", "*")
		c.Writer.Header().Set("Access-Control-Allow-Methods", "GET, OPTIONS")
		c.Writer.Header().Set("Access-Control-Allow-Headers", "Range, Content-Type")
		if c.Request.Method == http.MethodOptions {
			c.AbortWithStatus(http.StatusNoContent)
			return
		}

		// Set đúng MIME type cho HLS files để trình phát hiểu được
		switch filepath.Ext(c.Request.URL.Path) {
		case ".m3u8":
			c.Writer.Header().Set("Content-Type", "application/vnd.apple.mpegurl")
		case ".ts":
			c.Writer.Header().Set("Content-Type", "video/mp2t")
		}
		c.Next()
	}
}

package api

import (
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"go-ffmpeg/internal/status"
	"go-ffmpeg/internal/tasks"
)

type Config struct {
	RawUploadDir string
	HLSOutputDir string
	StatusStore  status.Store
	Queue        tasks.Enqueuer
}

type UploadResponse struct {
	VideoID   string `json:"video_id"`
	Status    string `json:"status"`
	StatusURL string `json:"status_url"`
	StreamURL string `json:"stream_url"`
}

type StatusResponse struct {
	VideoID   string `json:"video_id"`
	Status    string `json:"status"`
	StreamURL string `json:"stream_url"`
	Error     string `json:"error"`
}

func uploadHandler(cfg Config) gin.HandlerFunc {
	return func(c *gin.Context) {
		file, err := c.FormFile("video")
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "video file is required"})
			return
		}

		ext := strings.ToLower(filepath.Ext(file.Filename))
		if !supportedExtension(ext) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "unsupported video extension"})
			return
		}

		videoID := uuid.NewString()
		streamURL := "/hls/" + videoID + "/master.m3u8"
		statusURL := "/api/videos/" + videoID + "/status"
		inputPath := filepath.Join(cfg.RawUploadDir, videoID+ext)
		outputDir := filepath.Join(cfg.HLSOutputDir, videoID)

		if err := os.MkdirAll(cfg.RawUploadDir, 0755); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to prepare upload directory"})
			return
		}
		if err := os.MkdirAll(cfg.HLSOutputDir, 0755); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to prepare hls directory"})
			return
		}
		if err := c.SaveUploadedFile(file, inputPath); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to save upload"})
			return
		}

		record := status.Record{
			VideoID:   videoID,
			State:     status.Queued,
			StreamURL: streamURL,
			Error:     "",
			UpdatedAt: time.Now().UTC(),
		}
		if err := cfg.StatusStore.Set(c.Request.Context(), record); err != nil {
			_ = os.Remove(inputPath)
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to write status"})
			return
		}

		err = cfg.Queue.Enqueue(c.Request.Context(), tasks.EncodeHLSPayload{
			VideoID:   videoID,
			InputPath: inputPath,
			OutputDir: outputDir,
		})
		if err != nil {
			_ = os.Remove(inputPath)
			_ = cfg.StatusStore.Set(c.Request.Context(), status.Record{
				VideoID:   videoID,
				State:     status.Failed,
				StreamURL: streamURL,
				Error:     "failed to enqueue encode task",
				UpdatedAt: time.Now().UTC(),
			})
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to enqueue encode task"})
			return
		}

		c.JSON(http.StatusOK, UploadResponse{
			VideoID:   videoID,
			Status:    string(status.Queued),
			StatusURL: statusURL,
			StreamURL: streamURL,
		})
	}
}

func statusHandler(cfg Config) gin.HandlerFunc {
	return func(c *gin.Context) {
		videoID := c.Param("id")
		record, err := cfg.StatusStore.Get(c.Request.Context(), videoID)
		if errors.Is(err, status.ErrNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "video status not found"})
			return
		}
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to read status"})
			return
		}
		c.JSON(http.StatusOK, StatusResponse{
			VideoID:   record.VideoID,
			Status:    string(record.State),
			StreamURL: record.StreamURL,
			Error:     record.Error,
		})
	}
}

func supportedExtension(ext string) bool {
	switch ext {
	case ".mp4", ".mov", ".mkv", ".webm":
		return true
	default:
		return false
	}
}

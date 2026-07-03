// Package api cung cấp HTTP handlers cho upload video, tra cứu trạng thái, và phục vụ HLS.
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

// Config chứa các thành phần phụ thuộc cho API handlers.
type Config struct {
	RawUploadDir string        // Thư mục lưu file upload
	HLSOutputDir string        // Thư mục chứa HLS output
	StatusStore  status.Store  // Store đọc/ghi trạng thái video
	Queue        tasks.Enqueuer // Hàng đợi encode task
}

// UploadResponse trả về sau khi upload thành công.
type UploadResponse struct {
	VideoID   string `json:"video_id"`   // ID của video vừa upload
	Status    string `json:"status"`     // Trạng thái hiện tại (queued)
	StatusURL string `json:"status_url"` // URL để poll trạng thái
	StreamURL string `json:"stream_url"` // URL master.m3u8 khi ready
}

// StatusResponse trả về khi tra cứu trạng thái video.
type StatusResponse struct {
	VideoID   string `json:"video_id"`   // ID video
	Status    string `json:"status"`     // queued | processing | ready | failed
	StreamURL string `json:"stream_url"` // Đường dẫn master.m3u8
	Error     string `json:"error"`      // Thông báo lỗi (nếu failed)
}

// VideoResponse trả về trong danh sách video.
type VideoResponse struct {
	VideoID    string `json:"video_id"`
	Filename   string `json:"filename"`
	Status     string `json:"status"`
	StatusURL  string `json:"status_url"`
	StreamURL  string `json:"stream_url"`
	Error      string `json:"error"`
	UploadedAt string `json:"uploaded_at"`
	UpdatedAt  string `json:"updated_at"`
	SizeBytes  int64  `json:"size_bytes"`
}

// ListVideosResponse trả về từ GET /api/videos.
type ListVideosResponse struct {
	Videos []VideoResponse `json:"videos"`
}

// uploadHandler xử lý POST /api/upload.
// Luồng: validate → sinh UUID → lưu file → ghi trạng thái queued → enqueue → trả về response.
// Nếu có lỗi sau khi lưu file, tự động xoá file để tránh rác.
func uploadHandler(cfg Config) gin.HandlerFunc {
	return func(c *gin.Context) {
		file, err := c.FormFile("video")
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "video file is required"})
			return
		}

		// Kiểm tra extension được hỗ trợ (chỉ validate cơ bản, không kiểm tra magic number)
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

		// Đảm bảo thư mục đầu vào và đầu ra tồn tại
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

		// Ghi trạng thái queued vào Redis
		now := time.Now().UTC()
		record := status.Record{
			VideoID:    videoID,
			Filename:   file.Filename,
			SizeBytes:  file.Size,
			State:      status.Queued,
			StatusURL:  statusURL,
			StreamURL:  streamURL,
			Error:      "",
			UploadedAt: now,
			UpdatedAt:  now,
		}
		if err := cfg.StatusStore.Set(c.Request.Context(), record); err != nil {
			_ = os.Remove(inputPath) // Xoá file nếu ghi status lỗi
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to write status"})
			return
		}

		// Đẩy task encode vào hàng đợi Asynq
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

// statusHandler xử lý GET /api/videos/:id/status.
// Trả về thông tin trạng thái video, 404 nếu không tìm thấy.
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

// listVideosHandler xử lý GET /api/videos.
// Trả về danh sách video mới nhất trước.
func listVideosHandler(cfg Config) gin.HandlerFunc {
	return func(c *gin.Context) {
		records, err := cfg.StatusStore.List(c.Request.Context())
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to list videos"})
			return
		}

		videos := make([]VideoResponse, 0, len(records))
		for _, record := range records {
			videos = append(videos, videoResponse(record))
		}
		c.JSON(http.StatusOK, ListVideosResponse{Videos: videos})
	}
}

func videoResponse(record status.Record) VideoResponse {
	return VideoResponse{
		VideoID:    record.VideoID,
		Filename:   record.Filename,
		Status:     string(record.State),
		StatusURL:  record.StatusURL,
		StreamURL:  record.StreamURL,
		Error:      record.Error,
		UploadedAt: formatAPITime(record.UploadedAt),
		UpdatedAt:  formatAPITime(record.UpdatedAt),
		SizeBytes:  record.SizeBytes,
	}
}

func formatAPITime(value time.Time) string {
	if value.IsZero() {
		return ""
	}
	return value.UTC().Format(time.RFC3339Nano)
}

// supportedExtension kiểm tra xem extension file video có được hỗ trợ không.
// MVP chỉ validate extension, chưa kiểm tra MIME hay magic number.
func supportedExtension(ext string) bool {
	switch ext {
	case ".mp4", ".mov", ".mkv", ".webm":
		return true
	default:
		return false
	}
}

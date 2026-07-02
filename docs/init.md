Dưới đây là thiết kế hệ thống Bất đồng bộ (Asynchronous) sử dụng Golang + Message Queue + FFmpeg Worker.

1. Kiến trúc hệ thống (System Architecture)
Hệ thống sẽ chia làm 4 thành phần chính:
API Server (Golang - Gin/Echo): Nhận file upload, lưu vào thư mục tạm (/raw_uploads), đẩy task vào hàng đợi (Queue) và trả về job_id cho Client.
Message Queue (Redis + Asynq): Lưu trữ các task cần xử lý.
Worker (Golang): Lắng nghe Queue, lấy file từ /raw_uploads, gọi lệnh FFmpeg để cắt video thành .ts (10s) và tạo file .m3u8 lưu vào thư mục /hls_streams.
Static File Server (Nginx hoặc Golang Static Server): Serve file .m3u8 và .ts cho Client (Video Player) tải về.

2. Cấu trúc thư mục lưu trữ (Storage)
/data
  ├── /raw_uploads      # Lưu file gốc (mp4, mov...) người dùng upload (sẽ xóa sau khi encode xong)
  └── /hls_streams      # Lưu kết quả output
       └── /{video_id}  # Mỗi video là 1 folder
            ├── index.m3u8
            ├── segment_000.ts
            ├── segment_001.ts
            └── ...

3. Công nghệ & Thư viện đề xuất
Web Framework: github.com/gin-gonic/gin
Background Worker: github.com/hibiken/asynq (Sử dụng Redis làm broker, rất mạnh mẽ cho Go)
UUID: github.com/google/uuid
Hệ điều hành: Linux (Cần cài sẵn ffmpeg trên server).

4. Mã nguồn cốt lõi (Core Implementation)
A. Lệnh FFmpeg chuẩn bị
Chúng ta sẽ dùng lệnh sau để tạo HLS (HTTP Live Streaming):
```bash
ffmpeg -i input.mp4 -c:v libx264 -c:a aac -strict -2 -f hls -hls_time 10 -hls_list_size 0 -hls_segment_filename /data/hls_streams/{id}/segment_%03d.ts /data/hls_streams/{id}/index.m3u8
```

B. API Server (Xử lý Upload & Tạo Task)
```go
package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/hibiken/asynq"
)

const (
	RAW_UPLOAD_DIR = "/data/raw_uploads"
	HLS_OUTPUT_DIR = "/data/hls_streams"
)

// Redis server
var redisOpt = asynq.RedisClientOpt{Addr: "localhost:6379"}
var client *asynq.Client

func init() {
	os.MkdirAll(RAW_UPLOAD_DIR, os.ModePerm)
	os.MkdirAll(HLS_OUTPUT_DIR, os.ModePerm)
	client = asynq.NewClient(redisOpt)
}

func UploadVideoHandler(c *gin.Context) {
	file, err := c.FormFile("video")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid file"})
		return
	}

	videoID := uuid.New().String()
	rawFilePath := filepath.Join(RAW_UPLOAD_DIR, fmt.Sprintf("%s%s", videoID, filepath.Ext(file.Filename)))

	// Lưu file tạm
	if err := c.SaveUploadedFile(file, rawFilePath); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to save file"})
		return
	}

	// Tạo payload cho Worker
	payload := map[string]string{
		"video_id": videoID,
		"input":    rawFilePath,
		"output":   filepath.Join(HLS_OUTPUT_DIR, videoID),
	}
	payloadBytes, _ := json.Marshal(payload)

	// Đẩy vào Queue
	task := asynq.NewTask("video:encode_hls", payloadBytes)
	info, err := client.Enqueue(task, asynq.Queue("video_processing"), asynq.MaxRetry(3))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to enqueue task"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message":  "Video uploaded successfully. Processing...",
		"job_id":   info.ID,
		"video_id": videoID,
		"stream_url": fmt.Sprintf("/hls/%s/index.m3u8", videoID),
	})
}
```

C. Background Worker (Xử lý FFmpeg)
```go
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"os/exec"

	"github.com/hibiken/asynq"
)

func HandleEncodeHLSTask(ctx context.Context, t *asynq.Task) error {
	var p map[string]string
	if err := json.Unmarshal(t.Payload(), &p); err != nil {
		return fmt.Errorf("json.Unmarshal failed: %v", err)
	}

	videoID := p["video_id"]
	inputPath := p["input"]
	outputDir := p["output"]

	// Tạo folder output
	if err := os.MkdirAll(outputDir, 0755); err != nil {
		return fmt.Errorf("mkdir failed: %v", err)
	}

	outputM3U8 := fmt.Sprintf("%s/index.m3u8", outputDir)
	segmentPattern := fmt.Sprintf("%s/segment_%%03d.ts", outputDir)

	// Build lệnh FFmpeg
	cmdArgs := []string{
		"-i", inputPath,
		"-c:v", "libx264", "-preset", "fast", // preset fast để encode nhanh hơn
		"-c:a", "aac",
		"-f", "hls",
		"-hls_time", "10",
		"-hls_list_size", "0",
		"-hls_segment_filename", segmentPattern,
		outputM3U8,
	}

	log.Printf("Starting FFmpeg for %s", videoID)
	cmd := exec.CommandContext(ctx, "ffmpeg", cmdArgs...)
	
	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("ffmpeg failed: %s, err: %v", string(output), err)
	}

	log.Printf("Successfully encoded %s", videoID)

	// Xóa file gốc để giải phóng dung lượng (Cleanup)
	// os.Remove(inputPath) 

	return nil
}

func StartWorker() {
	srv := asynq.NewServer(
		redisOpt,
		asynq.Config{
			Concurrency: 10, // Số lượng worker chạy song song (Tùy thuộc vào số nhân CPU server)
			Queues: map[string]int{
				"video_processing": 6,
			},
		},
	)

	mux := asynq.NewServeMux()
	mux.HandleFunc("video:encode_hls", HandleEncodeHLSTask)

	if err := srv.Run(mux); err != nil {
		log.Fatalf("could not run server: %v", err)
	}
}
```

D. Serve HLS Files cho Client
HLS yêu cầu server phải serve đúng MIME Type cho file .m3u8 và .ts, đồng thời cần bật CORS nếu frontend của bạn đặt ở domain khác.
```go
func SetupRouter() *gin.Engine {
	r := gin.Default()

	// Bật CORS cho HLS Player (hls.js, video.js)
	r.Use(func(c *gin.Context) {
		c.Writer.Header().Set("Access-Control-Allow-Origin", "*")
		c.Writer.Header().Set("Access-Control-Allow-Methods", "GET, OPTIONS")
		c.Writer.Header().Set("Access-Control-Allow-Headers", "Range")
		if c.Request.Method == "OPTIONS" {
			c.AbortWithStatus(204)
			return
		}
		c.Next()
	})

	// Middleware set đúng MIME type cho HLS files
	r.Use(func(c *gin.Context) {
		if filepath.Ext(c.Request.URL.Path) == ".m3u8" {
			c.Writer.Header().Set("Content-Type", "application/vnd.apple.mpegurl")
		} else if filepath.Ext(c.Request.URL.Path) == ".ts" {
			c.Writer.Header().Set("Content-Type", "video/mp2t")
		}
		c.Next()
	})

	r.POST("/api/upload", UploadVideoHandler)

	// Serve static file HLS
	// Custom MIME types
	r.StaticFS("/hls", http.Dir(HLS_OUTPUT_DIR))
	
	return r
}
```

> **Lưu ý:** Middleware trên đã tự động set đúng MIME type cho `.m3u8` và `.ts`. Nếu dùng Nginx thay vì Gin static server, cần cấu hình tương tự.

5. Những điểm cần lưu ý khi đưa lên Production (Rất quan trọng)
Xử lý File dung lượng lớn (Out of Memory):
Không bao giờ đọc toàn bộ file video vào RAM (io.ReadAll). Hãy dùng c.SaveUploadedFile (như code trên) để stream file trực tiếp xuống ổ đĩa.
Adaptive Bitrate Streaming (ABR - Đa độ phân giải):
Hiện tại code trên chỉ tạo ra 1 chất lượng video. Để xem mượt mà trên mạng yếu, bạn cần FFmpeg encode ra nhiều bản (360p, 720p, 1080p) và tạo ra một Master .m3u8 chứa link trỏ tới các .m3u8 con.
Storage (Lưu trữ):
Ở môi trường Production, không lưu file vào ổ cứng của server API vì khi scale-up (chạy nhiều server API), server A encode nhưng server B lại không thấy file.
Giải pháp: Dùng AWS S3 / MinIO / Cloudflare R2. Worker encode xong ở đâu thì đẩy thẳng .ts và .m3u8 lên S3. Frontend sẽ lấy link từ S3/CDN để phát.
Security (Bảo mật):
Kiểm tra Magic Number (Byte signature) của file upload để đảm bảo đó là file MP4/MOV thật sự, tránh hacker upload file .exe hoặc shell script đổi đuôi thành .mp4 rồi dùng lỗ hổng FFmpeg để chiếm quyền điều khiển server.
Thông báo trạng thái (Webhook / WebSocket):
Vì xử lý bất đồng bộ, Client làm sao biết khi nào video sẵn sàng để phát?
API Server nên cung cấp endpoint: GET /api/status/:video_id hoặc đẩy thông báo qua WebSocket/SSE khi Worker xử lý xong.
Tổng kết luồng đi của dữ liệu:
[User Upload] -> [API Server] -> [Save Disk & Push Redis] -> [Worker lấy task] -> [FFmpeg chạy nền] -> [Ghi file .ts/.m3u8] -> [Static File Server / S3 serve] -> [Video Player].
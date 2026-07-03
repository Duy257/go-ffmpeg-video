package tasks

import (
	"encoding/json"
	"testing"

	"github.com/hibiken/asynq"
)

// TestNewEncodeHLSTask kiểm tra tạo Asynq task đúng loại và payload.
func TestNewEncodeHLSTask(t *testing.T) {
	payload := EncodeHLSPayload{
		VideoID:   "video-1",
		InputPath: "/data/raw_uploads/video-1.mp4",
		OutputDir: "/data/hls_streams/video-1",
	}

	task, err := NewEncodeHLSTask(payload)
	if err != nil {
		t.Fatalf("NewEncodeHLSTask() error = %v", err)
	}
	if task.Type() != TypeEncodeHLS {
		t.Fatalf("Type() = %q, want %q", task.Type(), TypeEncodeHLS)
	}

	var got EncodeHLSPayload
	if err := json.Unmarshal(task.Payload(), &got); err != nil {
		t.Fatalf("json.Unmarshal() error = %v", err)
	}
	if got != payload {
		t.Fatalf("payload = %#v, want %#v", got, payload)
	}
}

// TestDecodeEncodeHLSPayload kiểm tra giải mã payload từ task.
func TestDecodeEncodeHLSPayload(t *testing.T) {
	task, err := NewEncodeHLSTask(EncodeHLSPayload{
		VideoID:   "video-2",
		InputPath: "in.mp4",
		OutputDir: "out",
	})
	if err != nil {
		t.Fatalf("NewEncodeHLSTask() error = %v", err)
	}

	got, err := DecodeEncodeHLSPayload(task)
	if err != nil {
		t.Fatalf("DecodeEncodeHLSPayload() error = %v", err)
	}
	if got.VideoID != "video-2" {
		t.Fatalf("VideoID = %q, want video-2", got.VideoID)
	}
}

// TestDecodeEncodeHLSPayloadRejectsInvalidJSON kiểm tra xử lý JSON không hợp lệ.
func TestDecodeEncodeHLSPayloadRejectsInvalidJSON(t *testing.T) {
	task := asynq.NewTask(TypeEncodeHLS, []byte("{"))

	_, err := DecodeEncodeHLSPayload(task)
	if err == nil {
		t.Fatal("DecodeEncodeHLSPayload() error = nil, want error")
	}
}

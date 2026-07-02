package status

import (
	"context"
	"sync"
)

// FakeStore implements Store dùng in-memory map, phục vụ unit test.
// Có thể inject lỗi qua SetError/GetError để kiểm tra xử lý lỗi.
type FakeStore struct {
	mu      sync.Mutex
	records map[string]Record
	setErr  error // Lỗi giả lập cho Set()
	getErr  error // Lỗi giả lập cho Get()
}

// NewFakeStore tạo store ảo rỗng dùng trong test.
func NewFakeStore() *FakeStore {
	return &FakeStore{records: map[string]Record{}}
}

// SetError cấu hình lỗi giả lập cho các lần Set() tiếp theo.
func (s *FakeStore) SetError(err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.setErr = err
}

// GetError cấu hình lỗi giả lập cho các lần Get() tiếp theo.
func (s *FakeStore) GetError(err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.getErr = err
}

// Set lưu record vào map nội bộ. Trả về lỗi nếu setErr được cài.
func (s *FakeStore) Set(ctx context.Context, record Record) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.setErr != nil {
		return s.setErr
	}
	s.records[record.VideoID] = record
	return nil
}

// Get đọc record từ map nội bộ. Trả về ErrNotFound nếu không tồn tại.
func (s *FakeStore) Get(ctx context.Context, videoID string) (Record, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.getErr != nil {
		return Record{}, s.getErr
	}
	record, ok := s.records[videoID]
	if !ok {
		return Record{}, ErrNotFound
	}
	return record, nil
}

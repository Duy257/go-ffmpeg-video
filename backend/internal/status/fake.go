package status

import (
	"context"
	"sort"
	"sync"
)

// FakeStore implements Store dùng in-memory map, phục vụ unit test.
// Có thể inject lỗi qua SetError/GetError để kiểm tra xử lý lỗi.
type FakeStore struct {
	mu      sync.Mutex
	records map[string]Record
	setErr  error // Lỗi giả lập cho Set()
	getErr  error // Lỗi giả lập cho Get()
	listErr error // Lỗi giả lập cho List()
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

// ListError cấu hình lỗi giả lập cho các lần List() tiếp theo.
func (s *FakeStore) ListError(err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.listErr = err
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

// List trả về tất cả video có UploadedAt, sắp xếp mới nhất trước.
func (s *FakeStore) List(ctx context.Context) ([]Record, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.listErr != nil {
		return nil, s.listErr
	}

	records := make([]Record, 0, len(s.records))
	for _, record := range s.records {
		if record.UploadedAt.IsZero() {
			continue
		}
		records = append(records, record)
	}
	sort.SliceStable(records, func(i, j int) bool {
		return records[i].UploadedAt.After(records[j].UploadedAt)
	})
	return records, nil
}

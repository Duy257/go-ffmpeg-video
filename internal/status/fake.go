package status

import (
	"context"
	"sync"
)

type FakeStore struct {
	mu      sync.Mutex
	records map[string]Record
	setErr  error
	getErr  error
}

func NewFakeStore() *FakeStore {
	return &FakeStore{records: map[string]Record{}}
}

func (s *FakeStore) SetError(err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.setErr = err
}

func (s *FakeStore) GetError(err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.getErr = err
}

func (s *FakeStore) Set(ctx context.Context, record Record) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.setErr != nil {
		return s.setErr
	}
	s.records[record.VideoID] = record
	return nil
}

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

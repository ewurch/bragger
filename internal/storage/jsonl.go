package storage

import (
	"os"
	"time"

	"github.com/ewurch/bragger/internal/models"
)

const DefaultFilePath = "applications.jsonl"

// Store keeps a list of *T in one JSONL file. check, when set, refuses bad
// records on load; touch stamps a record's UpdatedAt on Update.
type Store[T any] struct {
	path  string
	check func(*T) error
	id    func(*T) string
	touch func(*T, time.Time)
}

type Storage = Store[models.Application]

func New(path string) *Storage {
	if path == "" {
		path = DefaultFilePath
	}
	return &Storage{
		path:  path,
		check: func(a *models.Application) error { return a.Validate() },
		id:    func(a *models.Application) string { return a.ID },
		touch: func(a *models.Application, t time.Time) { a.UpdatedAt = t },
	}
}

func (s *Store[T]) Load() ([]*T, error) {
	return readJSONL(s.path, s.check)
}

// Modify passes the stored items to change and saves the list it returns, or
// nothing when it returns nil. It holds the file's lock from load to save, so
// parallel bragger commands never overwrite each other's changes.
func (s *Store[T]) Modify(change func([]*T) ([]*T, error)) error {
	unlock, err := lock(s.path)
	if err != nil {
		return err
	}
	defer unlock()

	items, err := s.Load()
	if err != nil {
		return err
	}
	if items, err = change(items); err != nil || items == nil {
		return err
	}
	return writeJSONL(s.path, items)
}

func (s *Store[T]) Add(item *T) error {
	return s.Modify(func(items []*T) ([]*T, error) {
		return append(items, item), nil
	})
}

func (s *Store[T]) Get(id string) (*T, error) {
	items, err := s.Load()
	if err != nil {
		return nil, err
	}
	for _, item := range items {
		if s.id(item) == id {
			return item, nil
		}
	}
	return nil, os.ErrNotExist
}

func (s *Store[T]) Update(id string, fn func(*T)) error {
	return s.Modify(func(items []*T) ([]*T, error) {
		for _, item := range items {
			if s.id(item) == id {
				fn(item)
				s.touch(item, time.Now())
				return items, nil
			}
		}
		return nil, os.ErrNotExist
	})
}

func (s *Store[T]) Remove(id string) error {
	return s.Modify(func(items []*T) ([]*T, error) {
		for i, item := range items {
			if s.id(item) == id {
				return append(items[:i], items[i+1:]...), nil
			}
		}
		return nil, os.ErrNotExist
	})
}

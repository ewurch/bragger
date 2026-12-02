package storage

import (
	"os"
	"time"

	"github.com/ewurch/bragger/internal/models"
)

const DefaultKBFilePath = "candidate-kb.jsonl"

type KBStorage struct {
	filePath string
}

func NewKBStorage(filePath string) *KBStorage {
	if filePath == "" {
		filePath = DefaultKBFilePath
	}
	return &KBStorage{filePath: filePath}
}

func (s *KBStorage) Load() ([]*models.KBEntry, error) {
	return readJSONL[models.KBEntry](s.filePath, nil)
}

func (s *KBStorage) Save(entries []*models.KBEntry) error {
	return writeJSONL(s.filePath, entries)
}

func (s *KBStorage) Add(entry *models.KBEntry) error {
	entries, err := s.Load()
	if err != nil {
		return err
	}
	entries = append(entries, entry)
	return s.Save(entries)
}

func (s *KBStorage) Get(id string) (*models.KBEntry, error) {
	entries, err := s.Load()
	if err != nil {
		return nil, err
	}

	for _, entry := range entries {
		if entry.ID == id {
			return entry, nil
		}
	}
	return nil, os.ErrNotExist
}

func (s *KBStorage) Update(id string, updateFn func(*models.KBEntry)) error {
	entries, err := s.Load()
	if err != nil {
		return err
	}

	found := false
	for _, entry := range entries {
		if entry.ID == id {
			updateFn(entry)
			entry.UpdatedAt = time.Now()
			found = true
			break
		}
	}

	if !found {
		return os.ErrNotExist
	}

	return s.Save(entries)
}

func (s *KBStorage) Remove(id string) error {
	entries, err := s.Load()
	if err != nil {
		return err
	}

	var filtered []*models.KBEntry
	found := false
	for _, entry := range entries {
		if entry.ID == id {
			found = true
			continue
		}
		filtered = append(filtered, entry)
	}

	if !found {
		return os.ErrNotExist
	}

	return s.Save(filtered)
}

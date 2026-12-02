package storage

import (
	"time"

	"github.com/ewurch/bragger/internal/models"
)

const DefaultKBFilePath = "candidate-kb.jsonl"

type KBStorage = Store[models.KBEntry]

func NewKBStorage(path string) *KBStorage {
	if path == "" {
		path = DefaultKBFilePath
	}
	return &KBStorage{
		path:  path,
		id:    func(e *models.KBEntry) string { return e.ID },
		touch: func(e *models.KBEntry, t time.Time) { e.UpdatedAt = t },
	}
}

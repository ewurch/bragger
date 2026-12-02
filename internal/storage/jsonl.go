package storage

import (
	"os"
	"path/filepath"
	"time"

	"github.com/ewurch/bragger/internal/models"
)

const DefaultFilePath = "applications.jsonl"

type Storage struct {
	filePath string
}

func New(filePath string) *Storage {
	if filePath == "" {
		filePath = DefaultFilePath
	}
	return &Storage{filePath: filePath}
}

func (s *Storage) Load() ([]*models.Application, error) {
	return readJSONL(s.filePath, func(a *models.Application) error { return a.Validate() })
}

// MigrateToTimeline moves v0.4 records (notes field, statuses without
// history) into the timeline. When anything changes it first copies the
// original file to backupPath, and writes nothing if that copy fails. It
// returns the number of records changed.
func (s *Storage) MigrateToTimeline(backupPath string) (int, error) {
	apps, err := readJSONL[models.Application](s.filePath, nil)
	if err != nil {
		return 0, err
	}
	changed := 0
	for _, app := range apps {
		if app.MigrateLegacy() {
			changed++
		}
	}
	if changed == 0 {
		return 0, nil
	}
	original, err := os.ReadFile(s.filePath)
	if err != nil {
		return 0, err
	}
	if err := os.MkdirAll(filepath.Dir(backupPath), 0755); err != nil {
		return 0, err
	}
	if err := os.WriteFile(backupPath, original, 0644); err != nil {
		return 0, err
	}
	if err := writeJSONL(s.filePath, apps); err != nil {
		return 0, err
	}
	return changed, nil
}

func (s *Storage) Save(apps []*models.Application) error {
	return writeJSONL(s.filePath, apps)
}

func (s *Storage) Add(app *models.Application) error {
	apps, err := s.Load()
	if err != nil {
		return err
	}
	apps = append(apps, app)
	return s.Save(apps)
}

func (s *Storage) Update(id string, updateFn func(*models.Application)) error {
	apps, err := s.Load()
	if err != nil {
		return err
	}

	found := false
	for _, app := range apps {
		if app.ID == id {
			updateFn(app)
			app.UpdatedAt = time.Now()
			found = true
			break
		}
	}

	if !found {
		return os.ErrNotExist
	}

	return s.Save(apps)
}

func (s *Storage) Remove(id string) error {
	apps, err := s.Load()
	if err != nil {
		return err
	}

	var filtered []*models.Application
	found := false
	for _, app := range apps {
		if app.ID == id {
			found = true
			continue
		}
		filtered = append(filtered, app)
	}

	if !found {
		return os.ErrNotExist
	}

	return s.Save(filtered)
}

func (s *Storage) Get(id string) (*models.Application, error) {
	apps, err := s.Load()
	if err != nil {
		return nil, err
	}

	for _, app := range apps {
		if app.ID == id {
			return app, nil
		}
	}
	return nil, os.ErrNotExist
}

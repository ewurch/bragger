package storage

import (
	"fmt"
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
// original file to backupPath (never overwriting: if that name is taken it
// uses backupPath.1, .2, ...), and writes nothing if that copy fails. It
// returns the number of records changed and the backup path actually used.
func (s *Storage) MigrateToTimeline(backupPath string) (int, string, error) {
	apps, err := readJSONL[models.Application](s.filePath, nil)
	if err != nil {
		return 0, "", err
	}
	changed := 0
	for _, app := range apps {
		if app.MigrateLegacy() {
			changed++
		}
	}
	for _, app := range apps {
		if problem := migrationProblem(app); problem != "" {
			return 0, "", fmt.Errorf("applications.jsonl: %s: %s. Fix that line by hand, then run 'bragger upgrade' again; nothing was changed.", app.ID, problem)
		}
	}
	if changed == 0 {
		return 0, "", nil
	}
	original, err := os.ReadFile(s.filePath)
	if err != nil {
		return 0, "", err
	}
	if err := os.MkdirAll(filepath.Dir(backupPath), 0755); err != nil {
		return 0, "", err
	}
	used, err := writeNewFile(backupPath, original)
	if err != nil {
		return 0, "", err
	}
	if err := writeJSONL(s.filePath, apps); err != nil {
		return 0, "", err
	}
	return changed, used, nil
}

// migrationProblem describes why a migrated record would be refused on the
// next load, or returns "" when it is fine.
func migrationProblem(app *models.Application) string {
	if err := app.Validate(); err != nil {
		return err.Error()
	}
	if !app.Status.IsValid() {
		return fmt.Sprintf("unknown status %q", app.Status)
	}
	for _, e := range app.History {
		if e.Status != "" && !e.Status.IsValid() {
			return fmt.Sprintf("unknown status %q", e.Status)
		}
	}
	return ""
}

// writeNewFile writes data to path, or to path.1, path.2, ... when the name
// is taken, and returns the name it used. It never overwrites a file.
func writeNewFile(path string, data []byte) (string, error) {
	name := path
	for n := 1; ; n++ {
		f, err := os.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
		if os.IsExist(err) {
			name = fmt.Sprintf("%s.%d", path, n)
			continue
		}
		if err != nil {
			return "", err
		}
		_, werr := f.Write(data)
		if cerr := f.Close(); werr == nil {
			werr = cerr
		}
		if werr != nil {
			os.Remove(name)
			return "", werr
		}
		return name, nil
	}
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

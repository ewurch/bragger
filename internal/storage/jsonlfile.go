package storage

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// readJSONL reads one *T per non-blank line, rejecting malformed lines,
// unknown fields and anything check refuses. A missing file is an empty list.
func readJSONL[T any](path string, check func(*T) error) ([]*T, error) {
	file, err := os.Open(path)
	if os.IsNotExist(err) {
		return []*T{}, nil
	}
	if err != nil {
		return nil, err
	}
	defer file.Close()

	name := filepath.Base(path)
	items := []*T{}
	scanner := bufio.NewScanner(file)
	// Large buffer for big JD content
	scanner.Buffer(make([]byte, 0, 1024*1024), 10*1024*1024)

	n := 0
	for scanner.Scan() {
		n++
		line := scanner.Bytes()
		if len(bytes.TrimSpace(line)) == 0 {
			continue
		}
		dec := json.NewDecoder(bytes.NewReader(line))
		dec.DisallowUnknownFields()
		var item T
		err := dec.Decode(&item)
		if err == nil {
			if _, tail := dec.Token(); tail != io.EOF {
				err = errors.New("unexpected data after the JSON value")
			}
		}
		if err == nil && check != nil {
			err = check(&item)
		}
		if err != nil {
			return nil, lineError(name, n, err)
		}
		items = append(items, &item)
	}
	if err := scanner.Err(); err != nil {
		return nil, lineError(name, n+1, err)
	}
	return items, nil
}

func lineError(name string, n int, err error) error {
	return fmt.Errorf("%s line %d: %w. Fix or remove that line; bragger will not read or save the file until then.", name, n, err)
}

// writeJSONL writes items to a temp file beside path and renames it over path,
// so a failed save leaves the original untouched. It keeps the file's
// permissions and writes through a symlink to its target.
func writeJSONL[T any](path string, items []*T) (err error) {
	perm := os.FileMode(0644)
	if resolved, rerr := filepath.EvalSymlinks(path); rerr == nil {
		path = resolved
		if info, serr := os.Stat(path); serr == nil {
			perm = info.Mode().Perm()
		}
	}
	dir, base := filepath.Dir(path), filepath.Base(path)
	tmp, err := os.CreateTemp(dir, base+".tmp-*")
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			tmp.Close()
			os.Remove(tmp.Name())
		}
	}()

	w := bufio.NewWriter(tmp)
	for _, item := range items {
		data, err := json.Marshal(item)
		if err != nil {
			return err
		}
		if _, err := w.Write(data); err != nil {
			return err
		}
		if err := w.WriteByte('\n'); err != nil {
			return err
		}
	}
	if err = w.Flush(); err != nil {
		return err
	}
	if err = tmp.Sync(); err != nil {
		return err
	}
	if err = tmp.Close(); err != nil {
		return err
	}
	if err = os.Chmod(tmp.Name(), perm); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

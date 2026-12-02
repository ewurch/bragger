package storage

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
)

var unknownFieldRe = regexp.MustCompile(`unknown field "([^"]*)"`)

// readJSONL reads one *T per non-blank line, rejecting malformed lines,
// unknown fields and anything check refuses. A missing file is an empty list.
func readJSONL[T any](path string, check func(*T) error) ([]*T, error) {
	file, err := os.Open(path)
	if os.IsNotExist(err) {
		return []*T{}, nil
	}
	name := filepath.Base(path)
	if err != nil {
		var pathErr *fs.PathError
		if errors.As(err, &pathErr) {
			err = pathErr.Err // drop the full path; the base name is enough
		}
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	defer file.Close()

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
		if err := dec.Decode(&item); err != nil {
			if m := unknownFieldRe.FindStringSubmatch(err.Error()); m != nil {
				return nil, fmt.Errorf("%s line %d: unknown field %q. It was written by a different bragger version or edited by hand. Fix or remove that line.", name, n, m[1])
			}
			var syntaxErr *json.SyntaxError
			if errors.As(err, &syntaxErr) || errors.Is(err, io.ErrUnexpectedEOF) {
				return nil, fmt.Errorf("%s line %d: invalid JSON (%v). Fix or remove that line; bragger will not read or save the file until then.", name, n, err)
			}
			return nil, fmt.Errorf("%s line %d: invalid value (%v). Fix or remove that line; bragger will not read or save the file until then.", name, n, err)
		}
		if _, err := dec.Token(); err != io.EOF {
			return nil, fmt.Errorf("%s line %d: invalid JSON (unexpected data after the first value). Fix or remove that line; bragger will not read or save the file until then.", name, n)
		}
		if check != nil {
			if err := check(&item); err != nil {
				return nil, fmt.Errorf("%s line %d: %w", name, n, err)
			}
		}
		items = append(items, &item)
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("%s line %d: %w", name, n+1, err)
	}
	return items, nil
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

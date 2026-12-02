package storage

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

type item struct {
	ID string `json:"id"`
	V  any    `json:"v,omitempty"`
}

func writeTemp(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "items.jsonl")
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestReadJSONLMissingFile(t *testing.T) {
	items, err := readJSONL[item](filepath.Join(t.TempDir(), "none.jsonl"), nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(items) != 0 {
		t.Errorf("expected 0 items, got %d", len(items))
	}
}

func TestReadJSONLSkipsBlankLines(t *testing.T) {
	path := writeTemp(t, "{\"id\":\"a\"}\n\n{\"id\":\"b\"}\n")
	items, err := readJSONL[item](path, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(items) != 2 {
		t.Errorf("expected 2 items, got %d", len(items))
	}
}

func TestReadJSONLCheckError(t *testing.T) {
	path := writeTemp(t, "{\"id\":\"a\"}\n{\"id\":\"b\"}\n")
	_, err := readJSONL(path, func(i *item) error {
		if i.ID == "b" {
			return errors.New("bad item")
		}
		return nil
	})
	if err == nil {
		t.Fatal("expected error")
	}
	for _, want := range []string{"line 2", "bad item"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q missing %q", err, want)
		}
	}
}

func TestWriteJSONLKeepsOriginalOnError(t *testing.T) {
	path := writeTemp(t, "{\"id\":\"a\"}\n")
	before, _ := os.ReadFile(path)

	err := writeJSONL(path, []*item{{ID: "a"}, {ID: "b", V: make(chan int)}})
	if err == nil {
		t.Fatal("expected error")
	}
	after, _ := os.ReadFile(path)
	if !bytes.Equal(before, after) {
		t.Errorf("file changed: %q -> %q", before, after)
	}
	entries, _ := os.ReadDir(filepath.Dir(path))
	for _, e := range entries {
		if strings.Contains(e.Name(), ".tmp-") {
			t.Errorf("leftover temp file %s", e.Name())
		}
	}
}

func TestWriteJSONLRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "items.jsonl")
	want := []*item{{ID: "a"}, {ID: "b", V: "x"}}
	if err := writeJSONL(path, want); err != nil {
		t.Fatal(err)
	}
	got, err := readJSONL[item](path, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
	info, _ := os.Stat(path)
	if info.Mode().Perm() != 0644 {
		t.Errorf("mode = %v, want 0644", info.Mode().Perm())
	}
}

func TestReadJSONLOversizedLine(t *testing.T) {
	path := writeTemp(t, "{\"id\":\"a\"}\n"+strings.Repeat("x", 11*1024*1024)+"\n")
	_, err := readJSONL[item](path, nil)
	if err == nil {
		t.Fatal("expected error")
	}
	for _, want := range []string{"items.jsonl", "line 2"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q missing %q", err, want)
		}
	}
}

func TestWriteJSONLKeepsFileMode(t *testing.T) {
	path := writeTemp(t, "")
	if err := os.Chmod(path, 0600); err != nil {
		t.Fatal(err)
	}
	if err := writeJSONL(path, []*item{{ID: "a"}}); err != nil {
		t.Fatal(err)
	}
	info, _ := os.Stat(path)
	if info.Mode().Perm() != 0600 {
		t.Errorf("mode = %v, want 0600", info.Mode().Perm())
	}
}

func TestWriteJSONLFollowsSymlink(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "real.jsonl")
	link := filepath.Join(dir, "applications.jsonl")
	if err := os.WriteFile(target, []byte("{\"id\":\"old\"}\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	if err := writeJSONL(link, []*item{{ID: "new"}}); err != nil {
		t.Fatal(err)
	}
	if info, _ := os.Lstat(link); info.Mode()&os.ModeSymlink == 0 {
		t.Error("symlink was replaced")
	}
	if got, _ := os.ReadFile(target); string(got) != "{\"id\":\"new\"}\n" {
		t.Errorf("target = %q", got)
	}
}

func TestReadJSONLRefusesBadLines(t *testing.T) {
	type stamped struct {
		At time.Time `json:"at"`
	}
	const suffix = ". Fix or remove that line; bragger will not read or save the file until then."
	for name, line := range map[string]string{
		"malformed JSON": `{"a":`,
		"unknown field":  `{"zzz":1}`,
		"bad value":      `{"at":"yesterday"}`,
		"trailing data":  `{} {}`,
	} {
		t.Run(name, func(t *testing.T) {
			_, err := readJSONL[stamped](writeTemp(t, "{\"at\":\"2026-01-01T00:00:00Z\"}\n"+line+"\n"), nil)
			if err == nil {
				t.Fatal("expected error")
			}
			if !strings.Contains(err.Error(), "line 2") || !strings.HasSuffix(err.Error(), suffix) {
				t.Errorf("error %q should name line 2 and end with %q", err, suffix)
			}
		})
	}
}

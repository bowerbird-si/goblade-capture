package capture_test

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/bowerbird-si/goblade"
	"github.com/bowerbird-si/goblade-capture"
)

type outcome struct {
	HTML     *string  `json:"html,omitempty"`
	Error    string   `json:"error,omitempty"`
	Message  string   `json:"message,omitempty"`
	Warnings []string `json:"warnings,omitempty"`
}

type difference struct {
	PHP outcome `json:"php"`
	Go  outcome `json:"go"`
}

func readJSON(t *testing.T, path string, into any) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, into); err != nil {
		t.Fatalf("%s: %v", path, err)
	}
}

func renderCase(t *testing.T, id string) outcome {
	t.Helper()
	dir := filepath.Join("testdata", "cases", id)
	body, err := os.ReadFile(filepath.Join(dir, "template.blade.html"))
	if err != nil {
		t.Fatal(err)
	}
	views := map[string]string{"main": string(body)}
	viewRoot := filepath.Join(dir, "views")
	err = filepath.WalkDir(viewRoot, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		if !strings.HasSuffix(path, ".blade.html") {
			return nil
		}
		rel, err := filepath.Rel(viewRoot, path)
		if err != nil {
			return err
		}
		content, err := os.ReadFile(path)
		if err == nil {
			key := strings.ReplaceAll(strings.TrimSuffix(filepath.ToSlash(rel), ".blade.html"), "/", ".")
			views[key] = string(content)
		}
		return err
	})
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		t.Fatal(err)
	}
	var data map[string]any
	path := filepath.Join(dir, "data.json")
	if _, err := os.Stat(path); !errors.Is(err, fs.ErrNotExist) {
		readJSON(t, path, &data)
	}
	opts := []goblade.Option{goblade.WithLoader(goblade.MemoryLoader(views))}
	if id == "arguments/default-constant-expressions" {
		// The pinned PHP oracle has a 64-bit int even when Go CI runs on 386.
		opts = append(opts, goblade.WithShare("php_int_max", int64(1<<63-1)))
	}
	html, err := capture.New(opts...).Render("main", data)
	if err == nil {
		return outcome{HTML: &html}
	}
	var detail *goblade.Error
	if errors.As(err, &detail) && detail.Kind != nil {
		return outcome{Error: detail.Kind.Error(), Message: detail.Message}
	}
	t.Fatalf("unexpected error type: %T %v", err, err)
	return outcome{}
}

func TestConformance(t *testing.T) {
	var differences map[string]difference
	readJSON(t, "testdata/differences.json", &differences)
	fixtures, err := filepath.Glob("testdata/conformance/*.json")
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, file := range fixtures {
		var fixture struct {
			Group string
			Cases []struct {
				ID string
				outcome
			}
		}
		readJSON(t, file, &fixture)
		for _, c := range fixture.Cases {
			id := fixture.Group + "/" + c.ID
			t.Run(id, func(t *testing.T) {
				if seen[id] || c.ID == "" || fixture.Group == "" {
					t.Fatalf("duplicate or empty fixture identity %q", id)
				}
				seen[id] = true
				want := c.outcome
				if diff, ok := differences[id]; ok {
					if !reflect.DeepEqual(diff.PHP, c.outcome) {
						t.Fatalf("PHP %s: got %s, pinned %s", id, asJSON(c.outcome), asJSON(diff.PHP))
					}
					if reflect.DeepEqual(diff.PHP, diff.Go) {
						t.Fatal("remove redundant difference")
					}
					want = diff.Go
				}
				got := renderCase(t, id)
				if !reflect.DeepEqual(got, want) {
					t.Errorf("RESULT %s PHP %s GO %s", id, asJSON(c.outcome), asJSON(got))
				}
			})
		}
	}
	for id := range differences {
		if !seen[id] {
			t.Errorf("difference has no fixture: %s", id)
		}
	}
	if len(seen) != 96 {
		t.Errorf("replayed %d fixtures, want 96", len(seen))
	}
	t.Logf("%d PHP fixtures replayed (%d pinned differences)", len(seen), len(differences))
}

func asJSON(v outcome) string {
	data, _ := json.Marshal(v)
	return string(data)
}

package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestStableSourceURLs(t *testing.T) {
	root := t.TempDir()
	dbDir := filepath.Join(root, "db")
	if err := os.Mkdir(dbDir, 0755); err != nil {
		t.Fatal(err)
	}
	indexFile := filepath.Join(dbDir, "database.json")
	const base = "https://raw.githubusercontent.com/owner/repo/test/branch/"
	published := map[string]string{
		"middle": base + "source2/middle.txt",
		"z-last": base + "source1/z-last.txt",
	}
	for i := 1; i < maxPerFolder; i++ {
		tag := fmt.Sprintf("tag-%03d", i)
		published[tag] = base + "source1/" + tag + ".txt"
	}
	data, err := json.Marshal(published)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(indexFile, data, 0644); err != nil {
		t.Fatal(err)
	}

	all := make(tagSet)
	for tag := range published {
		all.add(tag, "z.example")
		all.add(tag, "a.example")
	}

	run := func() map[string]int {
		t.Helper()
		tags := all.sortedKeys()
		folders, err := updateTagFolders(dbDir, tags)
		if err != nil {
			t.Fatal(err)
		}
		if err := writeTextLists(root, all, tags, folders); err != nil {
			t.Fatal(err)
		}
		for tag, want := range published {
			if got := base + textListPath(tag, folders[tag]); got != want {
				t.Fatalf("%s URL = %s, want %s", tag, got, want)
			}
		}
		return folders
	}

	run()
	// The generated index changes with the active tags. The registry must
	// restore an absent tag even after the index no longer mentions it.
	delete(all, "z-last")
	if err := os.WriteFile(indexFile, []byte(`{"middle":"`+base+`source2/middle.txt"}`), 0644); err != nil {
		t.Fatal(err)
	}
	all.add("a-new", "new.example")
	if got := run()["a-new"]; got != 2 {
		t.Fatalf("new tag assigned to source%d, want source2", got)
	}
	oldFile := filepath.Join(root, "source1", "z-last.txt")
	if _, err := os.Stat(oldFile); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("removed tag still has a file or stat failed: %v", err)
	}

	all.add("z-last", "z.example")
	all.add("z-last", "a.example")
	run()
	content, err := os.ReadFile(oldFile)
	if err != nil {
		t.Fatal(err)
	}
	if string(content) != "a.example\nz.example\n" {
		t.Fatalf("restored list = %q", content)
	}
}

func TestSourceFolderCapacity(t *testing.T) {
	var tags []string
	for i := 0; i < 2*maxPerFolder+1; i++ {
		tags = append(tags, fmt.Sprintf("tag-%04d", i))
	}
	dbDir := filepath.Join(t.TempDir(), "db")
	folders, err := updateTagFolders(dbDir, tags)
	if err != nil {
		t.Fatal(err)
	}
	for i, tag := range tags {
		if got, want := folders[tag], i/maxPerFolder+1; got != want {
			t.Fatalf("%s assigned to source%d, want source%d", tag, got, want)
		}
	}

	folders, err = updateTagFolders(dbDir, []string{"a-new", tags[0]})
	if err != nil {
		t.Fatal(err)
	}
	if folders["a-new"] != 3 || len(folders) != len(tags)+1 {
		t.Fatalf("after removals, new folder = %d, total assignments = %d", folders["a-new"], len(folders))
	}
}

func TestInvalidSourceState(t *testing.T) {
	for _, tc := range []struct {
		file, content, wantError string
	}{
		{"database.json", `{"tag":"https://example.test/source2/another.txt"}`, "invalid source URL"},
		{tagFoldersFile, `{"tag":0}`, "invalid source assignment"},
		{"database.json", "null", "expected a tag-to-URL object"},
		{tagFoldersFile, "null", "expected a tag-to-folder object"},
		{tagFoldersFile, "{", "unexpected end of JSON input"},
	} {
		t.Run(tc.wantError, func(t *testing.T) {
			dbDir := t.TempDir()
			file := filepath.Join(dbDir, tc.file)
			if err := os.WriteFile(file, []byte(tc.content), 0644); err != nil {
				t.Fatal(err)
			}
			if _, err := updateTagFolders(dbDir, []string{"new"}); err == nil || !strings.Contains(err.Error(), tc.wantError) {
				t.Fatalf("updateTagFolders error = %v, want %q", err, tc.wantError)
			}
			data, err := os.ReadFile(file)
			if err != nil || string(data) != tc.content {
				t.Fatalf("invalid input was changed: %q, %v", data, err)
			}
		})
	}
}

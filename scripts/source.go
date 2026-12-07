package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
)

const maxPerFolder = 900
const tagFoldersFile = "tag-folders.json"

func sourceFolder(folder int) string {
	return fmt.Sprintf("source%d", folder)
}

func textListPath(tag string, folder int) string {
	return sourceFolder(folder) + "/" + tag + ".txt"
}

func loadTagFolders(dbDir string) (map[string]int, error) {
	file := filepath.Join(dbDir, tagFoldersFile)
	data, err := os.ReadFile(file)
	if err == nil {
		var folders map[string]int
		if err := json.Unmarshal(data, &folders); err != nil {
			return nil, fmt.Errorf("%s: %w", file, err)
		}
		if folders == nil {
			return nil, fmt.Errorf("%s: expected a tag-to-folder object", file)
		}
		return folders, nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}

	// Seed from the published URLs on the first run after deployment.
	folders := make(map[string]int)
	indexFile := filepath.Join(dbDir, "database.json")
	data, err = os.ReadFile(indexFile)
	if errors.Is(err, os.ErrNotExist) {
		return folders, nil
	}
	if err != nil {
		return nil, err
	}
	var index map[string]string
	if err := json.Unmarshal(data, &index); err != nil {
		return nil, fmt.Errorf("%s: %w", indexFile, err)
	}
	if index == nil {
		return nil, fmt.Errorf("%s: expected a tag-to-URL object", indexFile)
	}
	for tag, url := range index {
		suffix := "/" + tag + ".txt"
		parent, ok := strings.CutSuffix(url, suffix)
		dir := path.Base(parent)
		folder, err := strconv.Atoi(strings.TrimPrefix(dir, "source"))
		if !ok || err != nil || folder < 1 || dir != sourceFolder(folder) {
			return nil, fmt.Errorf("%s: invalid source URL for %q: %q", indexFile, tag, url)
		}
		folders[tag] = folder
	}
	return folders, nil
}

func updateTagFolders(dbDir string, sortedTags []string) (map[string]int, error) {
	folders, err := loadTagFolders(dbDir)
	if err != nil {
		return nil, err
	}

	// Inactive tags keep their original slots so they can return to the same URL.
	counts := make(map[int]int)
	for tag, folder := range folders {
		if folder < 1 || tag == "" || strings.ContainsAny(tag, "/\\") {
			return nil, fmt.Errorf("invalid source assignment for %q: %d", tag, folder)
		}
		counts[folder]++
		if counts[folder] > maxPerFolder {
			return nil, fmt.Errorf("%s exceeds %d tag assignments", sourceFolder(folder), maxPerFolder)
		}
	}
	folder := 1
	for _, tag := range sortedTags {
		if _, exists := folders[tag]; exists {
			continue
		}
		if tag == "" || strings.ContainsAny(tag, "/\\") {
			return nil, fmt.Errorf("invalid source tag %q", tag)
		}
		for counts[folder] == maxPerFolder {
			folder++
		}
		folders[tag] = folder
		counts[folder]++
	}

	data, err := json.MarshalIndent(folders, "", "  ")
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(dbDir, 0755); err != nil {
		return nil, err
	}
	// Save reservations before publishing lists and replace the file atomically.
	tmp, err := os.CreateTemp(dbDir, ".tag-folders-*")
	if err != nil {
		return nil, err
	}
	defer os.Remove(tmp.Name())
	_, writeErr := tmp.Write(append(data, '\n'))
	closeErr := tmp.Close()
	if err := errors.Join(writeErr, closeErr); err != nil {
		return nil, err
	}
	if err := os.Rename(tmp.Name(), filepath.Join(dbDir, tagFoldersFile)); err != nil {
		return nil, err
	}
	return folders, nil
}

func writeTextLists(root string, all tagSet, tags []string, folders map[string]int) error {
	active := make(strSet, len(tags))
	dirs := make(map[int]bool)
	for _, tag := range tags {
		active.add(tag)
		folder := folders[tag]
		if !dirs[folder] {
			if err := os.MkdirAll(filepath.Join(root, sourceFolder(folder)), 0755); err != nil {
				return err
			}
			dirs[folder] = true
		}
		file := filepath.Join(root, textListPath(tag, folder))
		content := strings.Join(all[tag].sorted(), "\n") + "\n"
		if err := os.WriteFile(file, []byte(content), 0644); err != nil {
			return err
		}
	}
	for tag, folder := range folders {
		if active.has(tag) {
			continue
		}
		file := filepath.Join(root, textListPath(tag, folder))
		if err := os.Remove(file); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return nil
}

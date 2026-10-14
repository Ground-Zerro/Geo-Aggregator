package main

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"os"
	"path/filepath"
	"unicode"
	"unicode/utf8"
)

const listRoot = "source"

type host struct {
	dir  string
	base string
}

func listPath(tag string) string {
	first, _ := utf8.DecodeRuneInString(tag)
	return listRoot + "/" + string(unicode.ToLower(first)) + "/" + tag + ".txt"
}

func writeFile(path string, data []byte) {
	os.MkdirAll(filepath.Dir(path), 0755)
	os.WriteFile(path, data, 0644)
}

func writeGzipped(path string, data []byte) {
	writeFile(path, data)
	var buf bytes.Buffer
	gz, _ := gzip.NewWriterLevel(&buf, gzip.BestCompression)
	gz.Write(data)
	gz.Close()
	writeFile(path+".gz", buf.Bytes())
}

func (h host) writeIndex(tags strSet) {
	index := make(map[string]string, len(tags))
	for tag := range tags {
		index[tag] = h.base + listPath(tag)
	}
	data, _ := json.MarshalIndent(index, "", "  ")
	writeGzipped(filepath.Join(h.dir, "database.json"), data)
}

func (h host) writeCatalog(c catalogFile) {
	c.Base = h.base
	data, _ := json.MarshalIndent(c, "", "  ")
	writeGzipped(filepath.Join(h.dir, "catalog.json"), data)
}

package main

import (
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"testing"
)

// Имя могут занять после проверки в togglePlugin: само переименование тоже ничего не заменяет.
func TestRenameExclusive(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "Synth.component")
	target := path + ".disabled"
	for link, to := range map[string]string{path: "plugin", target: "other"} {
		if err := os.Symlink(to, link); err != nil {
			t.Fatal(err)
		}
	}
	before := snapshot(t, dir)

	if err := renameExclusive(path, target); !errors.Is(err, fs.ErrExist) {
		t.Errorf("ошибка %v, want %v", err, fs.ErrExist)
	}
	if got := snapshot(t, dir); !maps.Equal(got, before) {
		t.Errorf("файлы изменились: %v\nwant %v", got, before)
	}
}

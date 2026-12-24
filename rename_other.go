//go:build !darwin

package main

import "os"

// renameExclusive нужна только для сборки и проверок в CI: приложение работает в macOS.
func renameExclusive(path, target string) error {
	return os.Rename(path, target) //nolint:wrapcheck // путь и причину добавляет togglePlugin
}

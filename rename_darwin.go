package main

import "golang.org/x/sys/unix"

// renameExclusive переименовывает path в target, если это имя свободно, иначе возвращает
// fs.ErrExist. Проверка и переименование неделимы, os.Rename мог бы заменить файл или ссылку.
func renameExclusive(path, target string) error {
	return unix.RenamexNp(path, target, unix.RENAME_EXCL) //nolint:wrapcheck // путь добавляет togglePlugin
}

package main

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// renameScript переименовывает первый аргумент во второй с правами администратора.
// Пароль спрашивает macOS, приложение его не видит. Пути передаются только аргументами
// и экранируются через quoted form: вписанное в скрипт имя файла выполнилось бы от root.
// Имя проверяется ещё раз: в существующий каталог mv положил бы плагин внутрь.
const renameScript = `on run argv
	set src to quoted form of item 1 of argv
	set dst to quoted form of item 2 of argv
	do shell script "/bin/test ! -e " & dst & " && /bin/test ! -L " & dst & " && /bin/mv " & src & " " & dst ` +
	`with prompt "Plugin Manager переименует плагин в общей папке." with administrator privileges
end run`

// errCanceled означает, что пользователь закрыл окно ввода пароля.
var errCanceled = errors.New("ввод пароля отменён")

// osascript запускает AppleScript и возвращает весь его вывод. Тесты её подменяют.
var osascript = func(script string, args ...string) (string, error) {
	//nolint:gosec // G204: скрипт — константа, пути передаются отдельными аргументами
	out, err := exec.CommandContext(context.Background(), "/usr/bin/osascript",
		append([]string{"-e", script}, args...)...).CombinedOutput()

	return strings.TrimSpace(string(out)), err
}

// togglePath возвращает путь AU после переключения: включённому добавляет
// disabledSuffix, у выключенного убирает.
func togglePath(path string) string {
	if enabled, disabled := cutDisabled(path, "AU"); disabled {
		return enabled
	}

	return path + disabledSuffix
}

// togglePlugin выключает включённый AU и включает выключенный, меняя имя файла.
// При ошибке плагин сохраняет прежнее имя, а то, что лежит под новым, не меняется.
// Ждёт, пока открыто окно ввода пароля, поэтому вызывать не из потока Fyne.
func togglePlugin(path string) error {
	target := togglePath(path)

	// Lstat, а не Stat: переименовывается сама ссылка, и занять имя может ссылка в никуда.
	if _, err := os.Lstat(path); err != nil {
		return fmt.Errorf("не удалось переименовать плагин: %w", err)
	}

	if _, err := os.Lstat(target); err == nil {
		return errTaken(path, target)
	} else if !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("не удалось переименовать плагин: %w", err)
	}

	err := renameExclusive(path, target)

	switch {
	case err == nil:
		return nil
	case errors.Is(err, fs.ErrPermission):
		return renameAsAdmin(path, target)
	case errors.Is(err, fs.ErrExist):
		return errTaken(path, target) // имя заняли после проверки
	}

	return fmt.Errorf("не удалось переименовать %s: %w", path, err)
}

func errTaken(path, target string) error {
	return fmt.Errorf("не удалось переименовать %s: имя %s занято", path, filepath.Base(target))
}

func renameAsAdmin(path, target string) error {
	out, err := osascript(renameScript, path, target)

	switch {
	case err == nil:
		return nil
	case strings.HasSuffix(out, "(-128)"): // текст отмены зависит от языка macOS, код — нет
		return errCanceled
	}

	if _, statErr := os.Lstat(target); statErr == nil {
		return errTaken(path, target) // имя заняли, пока было открыто окно пароля
	}

	return fmt.Errorf("не удалось переименовать %s с правами администратора: %w: %s", path, err, out)
}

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

// renameScript получает пары аргументов «путь, новый путь» и переименовывает первые во вторые
// с правами администратора. Пароль спрашивает macOS, приложение его не видит. Команда одна
// на все пары, чтобы пароль понадобился один раз; неудача с одной парой не мешает остальным.
// Пути передаются только аргументами и экранируются через quoted form: вписанное в скрипт
// имя файла выполнилось бы от root. Имя проверяется ещё раз: в существующий каталог mv
// положил бы плагин внутрь.
const renameScript = `on run argv
	set cmd to "failed=0"
	repeat with i from 1 to count of argv by 2
		set src to quoted form of item i of argv
		set dst to quoted form of item (i + 1) of argv
		set cmd to cmd & "; { /bin/test ! -e " & dst & " && /bin/test ! -L " & dst & ` +
	`" && /bin/mv " & src & " " & dst & "; } || failed=1"
	end repeat
	do shell script cmd & "; exit $failed" ` +
	`with prompt "Plugin Manager переименует плагины в общей папке." with administrator privileges
end run`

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

// togglePlugins выключает включённые AU и включает выключенные, меняя имена файлов.
// Неудача с одним плагином не мешает остальным: он сохраняет прежнее имя, а то, что лежит
// под новым, не меняется. Если пользователь отказался вводить пароль, плагины, которым он
// нужен, тоже сохраняют имена, но ошибкой это не считается.
// Ждёт, пока открыто окно ввода пароля, поэтому вызывать не из потока Fyne.
func togglePlugins(paths []string) error {
	var (
		errs   []error
		locked []string // без прав администратора не переименовать
	)

	for _, path := range paths {
		needsAdmin, err := togglePlugin(path)
		if needsAdmin {
			locked = append(locked, path)
		} else if err != nil {
			errs = append(errs, err)
		}
	}

	if len(locked) > 0 {
		errs = append(errs, toggleAsAdmin(locked))
	}

	return errors.Join(errs...)
}

// togglePlugin переименовывает один плагин. Если для этого нужны права администратора,
// ничего не меняет и возвращает true.
func togglePlugin(path string) (needsAdmin bool, err error) {
	target := togglePath(path)

	if err = checkRename(path, target); err != nil {
		return false, err
	}

	err = renameExclusive(path, target)

	switch {
	case err == nil:
		return false, nil
	case errors.Is(err, fs.ErrPermission):
		return true, nil
	case errors.Is(err, fs.ErrExist):
		return false, errTaken(path, target) // имя заняли после проверки
	}

	return false, fmt.Errorf("не удалось переименовать %s: %w", path, err)
}

// checkRename проверяет, что плагин на месте, а новое имя свободно.
func checkRename(path, target string) error {
	// Lstat, а не Stat: переименовывается сама ссылка, и занять имя может ссылка в никуда.
	if _, err := os.Lstat(path); err != nil {
		return fmt.Errorf("не удалось переименовать плагин: %w", err)
	}

	if _, err := os.Lstat(target); err == nil {
		return errTaken(path, target)
	} else if !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("не удалось переименовать плагин: %w", err)
	}

	return nil
}

func errTaken(path, target string) error {
	return fmt.Errorf("не удалось переименовать %s: имя %s занято", path, filepath.Base(target))
}

// toggleAsAdmin переименовывает плагины одним вызовом osascript, поэтому пароль нужен один раз.
func toggleAsAdmin(paths []string) error {
	args := make([]string, 0, 2*len(paths))
	for _, path := range paths {
		args = append(args, path, togglePath(path))
	}

	out, err := osascript(renameScript, args...)
	if err == nil || strings.HasSuffix(out, "(-128)") { // отказ: его текст зависит от языка macOS, код — нет
		return nil
	}

	// Какие плагины переименованы, видно только по диску.
	var (
		errs   []error
		failed []string // причину знает только osascript
	)

	for _, path := range paths {
		target := togglePath(path)
		_, pathErr := os.Lstat(path)
		_, targetErr := os.Lstat(target)

		if errors.Is(pathErr, fs.ErrNotExist) && targetErr == nil {
			continue // переименован
		}

		if checkErr := checkRename(path, target); checkErr != nil {
			errs = append(errs, checkErr) // имя заняли или плагин исчез, пока было открыто окно пароля
		} else {
			failed = append(failed, path)
		}
	}

	if len(failed) > 0 {
		errs = append(errs, fmt.Errorf("не удалось переименовать %s с правами администратора: %w: %s",
			strings.Join(failed, ", "), err, out))
	}

	return errors.Join(errs...)
}

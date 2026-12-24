package main

import (
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// oddName — имя, которое сломало бы команду без экранирования.
const oddName = `It's "My" $(touch pwned) \ Synth;.component`

// stubOsascript подменяет osascript, чтобы тесты не спрашивали пароль,
// и возвращает аргументы всех вызовов.
func stubOsascript(t *testing.T, out string, err error) *[][]string {
	t.Helper()
	calls := [][]string{}
	original := osascript
	t.Cleanup(func() { osascript = original })
	osascript = func(script string, args ...string) (string, error) {
		calls = append(calls, append([]string{script}, args...))
		return out, err
	}
	return &calls
}

// snapshot возвращает всё, что лежит в папке: содержимое файлов, цели ссылок и каталоги.
func snapshot(t *testing.T, dir string) map[string]string {
	t.Helper()
	found := map[string]string{}
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		name := strings.TrimPrefix(path, dir)
		switch {
		case d.IsDir():
			found[name] = "каталог"
		case d.Type()&fs.ModeSymlink != 0:
			target, err := os.Readlink(path)
			found[name] = "ссылка " + target
			return err
		default:
			data, err := os.ReadFile(path)
			found[name] = "файл " + string(data)
			return err
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return found
}

func TestTogglePlugin(t *testing.T) {
	calls := stubOsascript(t, "", nil)
	dir := t.TempDir()
	enabled := filepath.Join(dir, "Vendor", "My Synth.component")
	disabled := enabled + ".disabled"
	makeBundle(t, enabled, []byte("info"))
	before := snapshot(t, dir)

	if err := togglePlugin(enabled); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{}
	for name, content := range before {
		want[strings.Replace(name, ".component", ".component.disabled", 1)] = content
	}
	if got := snapshot(t, dir); !maps.Equal(got, want) {
		t.Errorf("после выключения %v\nwant %v", got, want)
	}

	if err := togglePlugin(disabled); err != nil {
		t.Fatal(err)
	}
	if got := snapshot(t, dir); !maps.Equal(got, before) {
		t.Errorf("после включения %v\nwant %v", got, before)
	}
	if len(*calls) != 0 {
		t.Errorf("права запрошены без необходимости: %q", *calls)
	}
}

// Суффикс в другом регистре scan тоже считает выключенным плагином.
func TestTogglePluginUpperCase(t *testing.T) {
	dir := t.TempDir()
	makeBundle(t, filepath.Join(dir, "Synth.component.DISABLED"), nil)

	if err := togglePlugin(filepath.Join(dir, "Synth.component.DISABLED")); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"": "каталог", "/Synth.component": "каталог", "/Synth.component/Contents": "каталог"}
	if got := snapshot(t, dir); !maps.Equal(got, want) {
		t.Errorf("got %v\nwant %v", got, want)
	}
}

// Переименовывается сама ссылка, а не каталог, на который она указывает.
func TestTogglePluginSymlink(t *testing.T) {
	dir, outside := t.TempDir(), t.TempDir()
	bundle := filepath.Join(outside, "Real.component")
	makeBundle(t, bundle, []byte("info"))
	link := filepath.Join(dir, "Link.component")
	if err := os.Symlink(bundle, link); err != nil {
		t.Fatal(err)
	}
	before := snapshot(t, outside)

	if err := togglePlugin(link); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"": "каталог", "/Link.component.disabled": "ссылка " + bundle}
	if got := snapshot(t, dir); !maps.Equal(got, want) {
		t.Errorf("got %v\nwant %v", got, want)
	}
	if got := snapshot(t, outside); !maps.Equal(got, before) {
		t.Errorf("каталог за ссылкой изменился: %v\nwant %v", got, before)
	}
}

// После любой ошибки все файлы остаются на своих местах.
func TestTogglePluginErrors(t *testing.T) {
	calls := stubOsascript(t, "", nil)
	dir := t.TempDir()
	makeBundle(t, filepath.Join(dir, "Copy.component"), []byte("новая"))
	makeBundle(t, filepath.Join(dir, "Copy.component.disabled"), []byte("старая"))
	makeBundle(t, filepath.Join(dir, "Synth.component"), nil)
	// Ссылка в никуда тоже занимает имя.
	if err := os.Symlink("nowhere", filepath.Join(dir, "Synth.component.disabled")); err != nil {
		t.Fatal(err)
	}
	before := snapshot(t, dir)

	for _, tt := range []struct{ name, file, reason string }{
		{"выключение, имя занято", "Copy.component", "занято"},
		{"включение, имя занято", "Copy.component.disabled", "занято"},
		{"имя занято ссылкой в никуда", "Synth.component", "занято"},
		{"плагин исчез", "Gone.component", "no such file or directory"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(dir, tt.file)
			err := togglePlugin(path)
			if err == nil {
				t.Fatal("ошибки нет")
			}
			if got := err.Error(); !strings.Contains(got, path) || !strings.Contains(got, tt.reason) {
				t.Errorf("ошибка %q, want путь %s и причину «%s»", got, path, tt.reason)
			}
			if got := snapshot(t, dir); !maps.Equal(got, before) {
				t.Errorf("файлы изменились: %v\nwant %v", got, before)
			}
		})
	}
	if len(*calls) != 0 {
		t.Errorf("права запрошены без необходимости: %q", *calls)
	}
}

// Без права записи в папку плагин переименовывает osascript.
func TestTogglePluginAsAdmin(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, oddName)
	makeBundle(t, path, nil)
	if err := os.Chmod(dir, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o755) }) // иначе папку не удалить
	if err := os.WriteFile(filepath.Join(dir, "probe"), nil, 0o644); err == nil {
		t.Skip("права процесса позволяют писать в папку с режимом 555")
	}

	failed := errors.New("exit status 1")
	for _, tt := range []struct {
		name, out string
		err       error
		check     func(error) bool
	}{
		{"успех", "", nil, func(err error) bool { return err == nil }},
		{"отмена", "33:214: execution error: Пользователь отменил операцию. (-128)", failed,
			func(err error) bool { return errors.Is(err, errCanceled) }},
		{"ошибка", "33:214: execution error: mv: нет места (1)", failed, func(err error) bool {
			return errors.Is(err, failed) && !errors.Is(err, errCanceled) &&
				strings.Contains(err.Error(), path) && strings.Contains(err.Error(), "нет места")
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			calls := stubOsascript(t, tt.out, tt.err)
			if err := togglePlugin(path); !tt.check(err) {
				t.Errorf("неожиданный результат: %v", err)
			}
			want := []string{renameScript, path, path + ".disabled"}
			if len(*calls) != 1 || !slices.Equal((*calls)[0], want) {
				t.Errorf("вызовы %q\nwant один %q", *calls, want)
			}
		})
	}
}

// Имя заняли, пока было открыто окно пароля: причина та же, что и без пароля.
func TestRenameAsAdminNameTaken(t *testing.T) {
	stubOsascript(t, "33:214: execution error: The command exited with a non-zero status. (1)", errors.New("exit status 1"))
	path := filepath.Join(t.TempDir(), "Synth.component")
	makeBundle(t, path+".disabled", nil)

	err := renameAsAdmin(path, path+".disabled")
	if err == nil || !strings.Contains(err.Error(), "имя Synth.component.disabled занято") {
		t.Errorf("ошибка %v, want причину «имя занято»", err)
	}
}

// Настоящий osascript выполняет тот же скрипт, но без прав администратора и пароля.
func TestRenameScript(t *testing.T) {
	if _, err := os.Stat("/usr/bin/osascript"); err != nil {
		t.Skip("osascript есть только в macOS")
	}
	script := strings.Replace(renameScript, " with administrator privileges", "", 1)
	if script == renameScript {
		t.Fatal("скрипт не запрашивает права администратора")
	}
	dir := t.TempDir()
	path := filepath.Join(dir, oddName)
	makeBundle(t, path, nil)

	if out, err := osascript(script, path, path+".disabled"); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	renamed := "/" + oddName + ".disabled"
	want := map[string]string{"": "каталог", renamed: "каталог", renamed + "/Contents": "каталог"}
	if got := snapshot(t, dir); !maps.Equal(got, want) {
		t.Errorf("got %v\nwant %v", got, want)
	}

	// Занятое имя: плагин не попадает внутрь существующего каталога.
	makeBundle(t, path, nil)
	before := snapshot(t, dir)
	if _, err := osascript(script, path, path+".disabled"); err == nil {
		t.Error("ошибки нет, хотя имя занято")
	}
	if got := snapshot(t, dir); !maps.Equal(got, before) {
		t.Errorf("файлы изменились: %v\nwant %v", got, before)
	}
}

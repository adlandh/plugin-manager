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

func TestTogglePlugins(t *testing.T) {
	calls := stubOsascript(t, "", nil)
	dir := t.TempDir()
	enabled := filepath.Join(dir, "Vendor", "My Synth.component")
	disabled := enabled + ".disabled"
	makeBundle(t, enabled, []byte("info"))
	before := snapshot(t, dir)

	if err := togglePlugins([]string{enabled}); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{}
	for name, content := range before {
		want[strings.Replace(name, ".component", ".component.disabled", 1)] = content
	}
	if got := snapshot(t, dir); !maps.Equal(got, want) {
		t.Errorf("после выключения %v\nwant %v", got, want)
	}

	if err := togglePlugins([]string{disabled}); err != nil {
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

	if err := togglePlugins([]string{filepath.Join(dir, "Synth.component.DISABLED")}); err != nil {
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

	if err := togglePlugins([]string{link}); err != nil {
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
			err := togglePlugins([]string{path})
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
	readOnly(t, dir)

	failed := errors.New("exit status 1")
	for _, tt := range []struct {
		name, out string
		err       error
		check     func(error) bool
	}{
		{"успех", "", nil, func(err error) bool { return err == nil }},
		{"отмена", "33:214: execution error: Пользователь отменил операцию. (-128)", failed,
			func(err error) bool { return err == nil }},
		{"ошибка", "33:214: execution error: mv: нет места (1)", failed, func(err error) bool {
			return errors.Is(err, failed) &&
				strings.Contains(err.Error(), path) && strings.Contains(err.Error(), "нет места")
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			calls := stubOsascript(t, tt.out, tt.err)
			if err := togglePlugins([]string{path}); !tt.check(err) {
				t.Errorf("неожиданный результат: %v", err)
			}
			want := []string{renameScript, path, path + ".disabled"}
			if len(*calls) != 1 || !slices.Equal((*calls)[0], want) {
				t.Errorf("вызовы %q\nwant один %q", *calls, want)
			}
		})
	}
}

// Группа из общей и своей папки: пароль нужен один раз, неудачи и отказ не мешают остальным.
func TestTogglePluginsGroup(t *testing.T) {
	const problem = "Taken.component: имя Taken.component.disabled занято"
	for _, tt := range []struct {
		name, out string
		err       error
	}{
		{"успех", "", nil},
		{"отмена", "execution error: Отменено. (-128)", errors.New("exit status 1")},
	} {
		t.Run(tt.name, func(t *testing.T) {
			calls := stubOsascript(t, tt.out, tt.err)
			own, shared := t.TempDir(), t.TempDir()
			var paths []string
			for _, path := range []string{
				filepath.Join(shared, "One.component"), filepath.Join(own, "Taken.component"),
				filepath.Join(own, "Mine.component"), filepath.Join(shared, "Two.component.disabled"),
			} {
				makeBundle(t, path, nil)
				paths = append(paths, path)
			}
			makeBundle(t, filepath.Join(own, "Taken.component.disabled"), nil)
			readOnly(t, shared)

			err := togglePlugins(paths)
			if err == nil {
				t.Fatal("нет ошибки о занятом имени")
			}
			if lines := strings.Split(err.Error(), "\n"); len(lines) != 1 || !strings.Contains(lines[0], problem) {
				t.Errorf("ошибка %q, want только %q", err, problem)
			}
			if _, err := os.Lstat(filepath.Join(own, "Mine.component.disabled")); err != nil {
				t.Errorf("плагин после ошибки не переключён: %v", err)
			}
			want := []string{renameScript, paths[0], paths[0] + ".disabled", paths[3], filepath.Join(shared, "Two.component")}
			if len(*calls) != 1 || !slices.Equal((*calls)[0], want) {
				t.Errorf("вызовы %q\nwant один %q", *calls, want)
			}
		})
	}
}

// readOnly запрещает запись в папку до конца теста.
func readOnly(t *testing.T, dir string) {
	t.Helper()
	if err := os.Chmod(dir, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o755) }) // иначе папку не удалить
	if err := os.WriteFile(filepath.Join(dir, "probe"), nil, 0o644); err == nil {
		t.Skip("права процесса позволяют писать в папку с режимом 555")
	}
}

// Скрипт сообщает только об ошибке, а какие плагины переименованы, видно по диску.
func TestToggleAsAdminErrors(t *testing.T) {
	stubOsascript(t, "33:214: execution error: mv: нет места (1)", errors.New("exit status 1"))
	dir := t.TempDir()
	path := func(name string) string { return filepath.Join(dir, name+".component") }
	makeBundle(t, path("Done")+".disabled", nil) // уже переименован
	makeBundle(t, path("Taken"), nil)
	makeBundle(t, path("Taken")+".disabled", nil)
	makeBundle(t, path("Full"), nil)

	err := toggleAsAdmin([]string{path("Done"), path("Taken"), path("Gone"), path("Full")})
	if err == nil {
		t.Fatal("ошибки нет")
	}
	want := []string{
		path("Taken") + ": имя Taken.component.disabled занято", path("Gone") + ": no such file", path("Full") + " с правами",
	}
	lines := strings.Split(err.Error(), "\n")
	if len(lines) != len(want) {
		t.Fatalf("ошибки %q, want %d", lines, len(want))
	}
	for i, line := range lines {
		if !strings.Contains(line, want[i]) {
			t.Errorf("ошибка %q, want %q", line, want[i])
		}
	}
	if !strings.Contains(lines[2], "нет места") {
		t.Errorf("в ошибке %q нет причины", lines[2])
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
	odd, last := filepath.Join(dir, oddName), filepath.Join(dir, "Last.component.disabled")
	pairs := func(paths ...string) (args []string) {
		for _, path := range paths {
			args = append(args, path, togglePath(path))
		}
		return args
	}
	makeBundle(t, odd, nil)
	makeBundle(t, last, nil)

	if out, err := osascript(script, pairs(odd, last)...); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	renamed := "/" + oddName + ".disabled"
	want := map[string]string{
		"": "каталог", renamed: "каталог", renamed + "/Contents": "каталог",
		"/Last.component": "каталог", "/Last.component/Contents": "каталог",
	}
	if got := snapshot(t, dir); !maps.Equal(got, want) {
		t.Errorf("got %v\nwant %v", got, want)
	}

	// Занятое имя и пропавший файл не мешают последнему плагину,
	// а плагин с занятым именем не попадает внутрь существующего каталога.
	makeBundle(t, odd, nil)
	want["/"+oddName], want["/"+oddName+"/Contents"] = "каталог", "каталог"
	delete(want, "/Last.component")
	delete(want, "/Last.component/Contents")
	want["/Last.component.disabled"], want["/Last.component.disabled/Contents"] = "каталог", "каталог"
	if _, err := osascript(script, pairs(odd, filepath.Join(dir, "Gone.component"), togglePath(last))...); err == nil {
		t.Error("ошибки нет, хотя имя занято")
	}
	if got := snapshot(t, dir); !maps.Equal(got, want) {
		t.Errorf("файлы %v\nwant %v", got, want)
	}
}

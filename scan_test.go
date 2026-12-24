package main

import (
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"howett.net/plist"
)

// makeBundle создаёт плагин; info == nil означает отсутствие Info.plist.
func makeBundle(t *testing.T, path string, info []byte) {
	t.Helper()
	contents := filepath.Join(path, "Contents")
	if err := os.MkdirAll(contents, 0o755); err != nil {
		t.Fatal(err)
	}
	if info != nil {
		if err := os.WriteFile(filepath.Join(contents, "Info.plist"), info, 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func encode(t *testing.T, format int, info map[string]any) []byte {
	t.Helper()
	data, err := plist.Marshal(info, format)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestReadBundle(t *testing.T) {
	au := func(names ...string) map[string]any {
		var components []any
		for _, n := range names {
			components = append(components, map[string]any{"name": n})
		}
		return map[string]any{
			"AudioComponents":            components,
			"CFBundleIdentifier":         "com.ikmultimedia.AmpliTube5",
			"CFBundleShortVersionString": "5.12.0",
		}
	}
	vst3 := map[string]any{
		"CFBundleName": "PAINSTAGER", "CFBundleIdentifier": "com.oraclesound.painstager", "CFBundleVersion": "3.0.0",
	}

	tests := []struct {
		name, format string
		info         []byte
		want         []Plugin // Format и Path подставляются ниже
	}{
		{"AU", "AU", encode(t, plist.XMLFormat, au("IK Multimedia: AmpliTube 5")),
			[]Plugin{{Name: "AmpliTube 5", Vendor: "IK Multimedia", Version: "5.12.0"}}},
		{"несколько AU", "AU", encode(t, plist.XMLFormat, au("V: One", "V: Two")),
			[]Plugin{{Name: "One", Vendor: "V", Version: "5.12.0"}, {Name: "Two", Vendor: "V", Version: "5.12.0"}}},
		{"AU без производителя в имени", "AU", encode(t, plist.XMLFormat, au("AmpliTube 5")),
			[]Plugin{{Name: "AmpliTube 5", Vendor: "ikmultimedia", Version: "5.12.0"}}},
		{"VST3, бинарный plist", "VST3", encode(t, plist.BinaryFormat, vst3),
			[]Plugin{{Name: "PAINSTAGER", Vendor: "oraclesound", Version: "3.0.0"}}},
		{"короткий идентификатор", "VST3", encode(t, plist.XMLFormat, map[string]any{"CFBundleIdentifier": "Guitar Rig 7.vst3"}),
			[]Plugin{{Name: "File"}}},
		{"некорректный элемент AudioComponents", "AU", encode(t, plist.XMLFormat, map[string]any{
			"AudioComponents": []any{"мусор", map[string]any{}, map[string]any{"name": "V: One"}}}),
			[]Plugin{{Name: "One", Vendor: "V"}}},
		{"только некорректные AudioComponents", "AU", encode(t, plist.XMLFormat, map[string]any{
			"AudioComponents": []any{"мусор", map[string]any{}}}),
			[]Plugin{{Name: "File"}}},
		{"повреждённый plist", "VST3", []byte("<plist><dict><key>"), []Plugin{{Name: "File"}}},
		{"нет plist", "AU", nil, []Plugin{{Name: "File"}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "File.plug")
			makeBundle(t, path, tt.info)
			for i := range tt.want {
				tt.want[i].Format, tt.want[i].Path = tt.format, path
			}
			if got := readBundle(path, tt.format); !slices.Equal(got, tt.want) {
				t.Errorf("got %+v\nwant %+v", got, tt.want)
			}
		})
	}
}

func TestScan(t *testing.T) {
	system, user, outside := t.TempDir(), t.TempDir(), t.TempDir()
	makeBundle(t, filepath.Join(system, "beta.vst3"), nil)
	makeBundle(t, filepath.Join(system, "beta.vst3", "Contents", "Inner.vst3"), nil)
	makeBundle(t, filepath.Join(system, "Vendor", "Alpha.VST3"), nil)
	makeBundle(t, filepath.Join(system, "Other.component"), nil)
	makeBundle(t, filepath.Join(user, "Gamma.vst3"), nil)
	if err := os.WriteFile(filepath.Join(system, "readme.txt"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	makeBundle(t, filepath.Join(outside, "Real.vst3"), nil)
	// Имя ссылки идёт раньше beta: проверяем, что соседи после неё не теряются.
	if err := os.Symlink(filepath.Join(outside, "Real.vst3"), filepath.Join(system, "Aaa.vst3")); err != nil {
		t.Fatal(err)
	}
	// Ссылки в никуда и на обычный файл плагинами не считаются.
	for link, target := range map[string]string{"Dangling.vst3": "nowhere", "File.vst3": "readme.txt"} {
		if err := os.Symlink(filepath.Join(system, target), filepath.Join(system, link)); err != nil {
			t.Fatal(err)
		}
	}
	linkedRoot := filepath.Join(outside, "root")
	if err := os.Symlink(user, linkedRoot); err != nil {
		t.Fatal(err)
	}

	var roots []Root
	for _, dir := range []string{filepath.Join(outside, "missing"), system, linkedRoot} {
		roots = append(roots, Root{dir, "VST3", ".vst3"})
	}
	plugins, errs := scan(roots)

	var names []string
	for _, p := range plugins {
		names = append(names, p.Name)
	}
	if want := []string{"Aaa", "Alpha", "beta", "Gamma"}; !slices.Equal(names, want) {
		t.Errorf("names = %q, want %q", names, want)
	}
	if len(errs) != 0 {
		t.Errorf("errs = %v, want пусто", errs)
	}
}

// Выключенный AU остаётся в списке с прежними сведениями и настоящим путём.
func TestScanDisabled(t *testing.T) {
	au, vst3, outside := t.TempDir(), t.TempDir(), t.TempDir()
	info := encode(t, plist.XMLFormat, map[string]any{
		"AudioComponents":            []any{map[string]any{"name": "V: One"}, map[string]any{"name": "V: Two"}},
		"CFBundleShortVersionString": "1.2"})
	makeBundle(t, filepath.Join(au, "Multi.component.disabled"), info)
	makeBundle(t, filepath.Join(au, "Copy.component"), nil)
	makeBundle(t, filepath.Join(au, "Copy.component.disabled"), nil)
	makeBundle(t, filepath.Join(au, "Vendor", "Upper.Component.DISABLED"), nil)
	makeBundle(t, filepath.Join(outside, "Real.component"), nil)
	if err := os.Symlink(filepath.Join(outside, "Real.component"), filepath.Join(au, "Link.component.disabled")); err != nil {
		t.Fatal(err)
	}
	// Суффикс без расширения плагина и суффикс у другого формата плагином не считаются.
	makeBundle(t, filepath.Join(au, "Folder.disabled"), nil)
	makeBundle(t, filepath.Join(vst3, "Synth.vst3.disabled"), nil)
	makeBundle(t, filepath.Join(vst3, "Synth.vst3"), nil)

	// Временная папка на macOS сама лежит за ссылкой, а scan возвращает раскрытые пути.
	auDir, err := filepath.EvalSymlinks(au)
	if err != nil {
		t.Fatal(err)
	}
	vst3Dir, err := filepath.EvalSymlinks(vst3)
	if err != nil {
		t.Fatal(err)
	}

	got, errs := scan([]Root{{au, "AU", ".component"}, {vst3, "VST3", ".vst3"}})
	if len(errs) != 0 {
		t.Errorf("errs = %v, want пусто", errs)
	}

	size := strconv.Itoa(len(info))
	multi := filepath.Join(auDir, "Multi.component.disabled")
	want := []Plugin{
		{Name: "Copy", Format: "AU", Path: filepath.Join(auDir, "Copy.component"), Size: "0"},
		{Name: "Copy", Format: "AU", Path: filepath.Join(auDir, "Copy.component.disabled"), Size: "0", Disabled: true},
		{Name: "Link", Format: "AU", Path: filepath.Join(auDir, "Link.component.disabled"), Size: "0", Disabled: true},
		{Name: "One", Vendor: "V", Format: "AU", Version: "1.2", Path: multi, Size: size, Disabled: true},
		{Name: "Synth", Format: "VST3", Path: filepath.Join(vst3Dir, "Synth.vst3"), Size: "0"},
		{Name: "Two", Vendor: "V", Format: "AU", Version: "1.2", Path: multi, Size: size, Disabled: true},
		{Name: "Upper", Format: "AU", Path: filepath.Join(auDir, "Vendor", "Upper.Component.DISABLED"), Size: "0", Disabled: true},
	}
	if !slices.Equal(got, want) {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}
}

// Недоступные папки, в том числе за ссылкой на плагин, дают ошибку,
// но не мешают найти остальные плагины.
func TestScanUnreadable(t *testing.T) {
	dir := t.TempDir()
	locked, open := filepath.Join(dir, "locked"), filepath.Join(dir, "open")
	if err := os.Mkdir(locked, 0); err != nil {
		t.Fatal(err)
	}
	if _, err := os.ReadDir(locked); err == nil {
		t.Skip("права процесса позволяют читать папку с режимом 000")
	}
	makeBundle(t, filepath.Join(open, "Synth.vst3"), nil)
	if err := os.Symlink(filepath.Join(locked, "Real.vst3"), filepath.Join(open, "Link.vst3")); err != nil {
		t.Fatal(err)
	}

	plugins, errs := scan([]Root{{locked, "VST3", ".vst3"}, {open, "VST3", ".vst3"}})
	if len(plugins) != 1 || plugins[0].Name != "Synth" {
		t.Errorf("plugins = %+v, want только Synth", plugins)
	}
	if len(errs) != 2 || !strings.Contains(errs[0].Error(), "locked") || !strings.Contains(errs[1].Error(), "Link.vst3") {
		t.Errorf("errs = %v, want ошибки про locked и Link.vst3", errs)
	}
}

func TestScanSize(t *testing.T) {
	dir, outside := t.TempDir(), t.TempDir()
	write := func(size int, path ...string) {
		t.Helper()
		file := filepath.Join(path...)
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, make([]byte, size), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	link := func(target, path string) {
		t.Helper()
		if err := os.Symlink(target, path); err != nil {
			t.Fatal(err)
		}
	}
	check := func(want map[string]string) {
		t.Helper()
		plugins, errs := scan([]Root{{dir, "AU", ".component"}})
		if len(errs) != 0 {
			t.Errorf("errs = %v, want пусто", errs)
		}
		got := map[string]string{}
		for _, p := range plugins {
			got[p.Name] = p.Size
		}
		if !maps.Equal(got, want) {
			t.Errorf("размеры %v, want %v", got, want)
		}
	}

	write(1000, dir, "Deep.component", "top")
	write(500, dir, "Deep.component", "Contents", "MacOS", "bin")
	write(70, dir, "Near.component", "file")
	makeBundle(t, filepath.Join(dir, "Empty.component"), nil)
	// Ссылки внутри плагина на файл и каталог в размер не входят.
	write(9000, outside, "library", "samples")
	link(filepath.Join(outside, "library"), filepath.Join(dir, "Near.component", "library"))
	link(filepath.Join(outside, "library", "samples"), filepath.Join(dir, "Near.component", "samples"))
	// Плагин, который сам является ссылкой.
	write(300, outside, "Real.component", "file")
	link(filepath.Join(outside, "Real.component"), filepath.Join(dir, "Linked.component"))

	info := encode(t, plist.XMLFormat, map[string]any{
		"AudioComponents": []any{map[string]any{"name": "V: One"}, map[string]any{"name": "V: Two"}}})
	makeBundle(t, filepath.Join(dir, "Multi.component"), info)
	multi := strconv.Itoa(len(info))

	want := map[string]string{
		"Deep": "1500", "Near": "70", "Empty": "0", "Linked": "300", "One": multi, "Two": multi,
	}
	check(want)

	// Повторное сканирование видит новый размер.
	write(80, dir, "Near.component", "file")
	want["Near"] = "80"
	check(want)
}

// Размер плагина, который прочитан не полностью, неизвестен.
func TestScanSizeUnreadable(t *testing.T) {
	dir := t.TempDir()
	makeBundle(t, filepath.Join(dir, "Good.vst3"), []byte("12345"))
	makeBundle(t, filepath.Join(dir, "Bad.vst3"), []byte("12345"))
	locked := filepath.Join(dir, "Bad.vst3", "Contents", "locked")
	if err := os.Mkdir(locked, 0); err != nil {
		t.Fatal(err)
	}
	if _, err := os.ReadDir(locked); err == nil {
		t.Skip("права процесса позволяют читать папку с режимом 000")
	}

	plugins, errs := scan([]Root{{dir, "VST3", ".vst3"}})
	if names(plugins) != "Bad Good" || plugins[0].Size != "" || plugins[1].Size != "5" {
		t.Errorf("plugins = %+v, want Bad без размера и Good с размером 5", plugins)
	}
	if len(errs) != 1 || !strings.Contains(errs[0].Error(), locked) {
		t.Errorf("errs = %v, want одну ошибку про %s", errs, locked)
	}
}

func TestFormatSize(t *testing.T) {
	for size, want := range map[string]string{
		"0": "0 Б", "999": "999 Б", "1000": "1,0 КБ", "999949": "999,9 КБ", "999950": "1,0 МБ", "999999": "1,0 МБ",
		"7480000": "7,5 МБ", "999999999": "1,0 ГБ", "1200000000": "1,2 ГБ", "1234500000000": "1234,5 ГБ",
	} {
		if got := formatSize(size); got != want {
			t.Errorf("formatSize(%s) = %q, want %q", size, got, want)
		}
	}
}

func TestFormatCount(t *testing.T) {
	for n, want := range map[int]string{
		0: "0 плагинов", 1: "1 плагин", 3: "3 плагина", 5: "5 плагинов", 11: "11 плагинов", 14: "14 плагинов",
		21: "21 плагин", 112: "112 плагинов", 133: "133 плагина",
	} {
		if got := formatCount(n); got != want {
			t.Errorf("formatCount(%d) = %q, want %q", n, got, want)
		}
	}
}

func TestFilter(t *testing.T) {
	plugins := []Plugin{
		{Name: "AmpliTube 5", Vendor: "IK Multimedia", Format: "AU"},
		{Name: "Синтезатор", Vendor: "Завод", Format: "VST3"},
		{Name: "Ampli Old", Format: "VST"},
		{Name: "Clap", Format: "CLAP"},
	}
	for _, tt := range []struct{ query, format, want string }{
		{"", "", "AmpliTube 5 Синтезатор Ampli Old Clap"},
		{"  ", "", "AmpliTube 5 Синтезатор Ampli Old Clap"},
		{"ampli", "", "AmpliTube 5 Ampli Old"},
		{"MULTIMEDIA", "", "AmpliTube 5"},
		{"vst3", "", "Синтезатор"},
		{"СИНТ", "", "Синтезатор"},
		{"завод", "", "Синтезатор"},
		{"нет такого", "", ""},
		{"", "AU", "AmpliTube 5"},
		{"", "VST3", "Синтезатор"},
		{"", "VST", "Ampli Old"},
		{"", "CLAP", "Clap"},
		{"", "AAX", ""},
		{"ampli", "VST", "Ampli Old"},
		{"завод", "AU", ""},
	} {
		if got := names(filter(plugins, tt.query, tt.format)); got != tt.want {
			t.Errorf("filter(%q, %q) = %q, want %q", tt.query, tt.format, got, tt.want)
		}
	}
}

func TestSortBy(t *testing.T) {
	// Исходный порядок — по названию, как после scan.
	plugins := []Plugin{
		{Name: "Alpha", Vendor: "beta", Format: "VST3", Version: "10.0"},
		{Name: "Beta", Vendor: "Alpha", Format: "VST3", Version: "9.10"},
		{Name: "Delta", Vendor: "", Format: "AU", Version: ""},
		{Name: "Gamma", Vendor: "ALPHA", Format: "AU", Version: "9.0"},
	}
	vendor := func(p Plugin) string { return p.Vendor }
	format := func(p Plugin) string { return p.Format }
	version := func(p Plugin) string { return p.Version }

	for _, tt := range []struct {
		name    string
		value   func(Plugin) string
		compare func(a, b string) int
		desc    bool
		want    string
	}{
		{"производитель ↑", vendor, compareText, false, "Beta Gamma Alpha Delta"},
		{"производитель ↓", vendor, compareText, true, "Alpha Beta Gamma Delta"},
		{"формат ↑", format, compareText, false, "Delta Gamma Alpha Beta"},
		{"формат ↓", format, compareText, true, "Alpha Beta Delta Gamma"},
		{"версия ↑", version, compareVersion, false, "Gamma Beta Alpha Delta"},
		{"версия ↓", version, compareVersion, true, "Alpha Beta Gamma Delta"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			sorted := slices.Clone(plugins)
			sortBy(sorted, tt.value, tt.compare, tt.desc)
			if got := names(sorted); got != tt.want {
				t.Errorf("порядок %q, want %q", got, tt.want)
			}
		})
	}
}

func names(plugins []Plugin) string {
	var list []string
	for _, p := range plugins {
		list = append(list, p.Name)
	}
	return strings.Join(list, " ")
}

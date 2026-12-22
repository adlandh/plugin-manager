package main

import (
	"os"
	"path/filepath"
	"slices"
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

func TestFilter(t *testing.T) {
	plugins := []Plugin{
		{Name: "AmpliTube 5", Vendor: "IK Multimedia", Format: "AU"},
		{Name: "Синтезатор", Vendor: "Завод", Format: "VST3"},
	}
	for query, want := range map[string]int{
		"": 2, "  ": 2, "ampli": 1, "MULTIMEDIA": 1, "vst3": 1, "СИНТ": 1, "завод": 1, "нет такого": 0,
	} {
		if got := len(filter(plugins, query)); got != want {
			t.Errorf("filter(%q) = %d, want %d", query, got, want)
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

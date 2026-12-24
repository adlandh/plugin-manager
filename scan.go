package main

import (
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/text/collate"
	"golang.org/x/text/language"
	"howett.net/plist"
)

// Plugin — одна строка списка. Пустые Vendor, Version и Size означают «неизвестно».
type Plugin struct {
	Name, Vendor, Format, Version, Path string

	Size string // число байтов

	Disabled bool // выключен суффиксом disabledSuffix
}

// disabledSuffix в конце имени файла AU скрывает его от macOS, а значит, и от GarageBand.
const disabledSuffix = ".disabled"

// Root — папка, в которой ищутся плагины одного формата.
type Root struct {
	Dir, Format, Ext string
}

func defaultRoots() []Root {
	bases := []string{"/Library/Audio/Plug-Ins"}

	if home, err := os.UserHomeDir(); err != nil {
		log.Printf("пользовательские папки пропущены: %v", err)
	} else {
		bases = append(bases, filepath.Join(home, "Library/Audio/Plug-Ins"))
	}

	var roots []Root
	for _, base := range bases {
		roots = append(roots,
			Root{filepath.Join(base, "Components"), "AU", ".component"},
			Root{filepath.Join(base, "VST"), "VST", ".vst"},
			Root{filepath.Join(base, "VST3"), "VST3", ".vst3"},
			Root{filepath.Join(base, "CLAP"), "CLAP", ".clap"},
		)
	}

	return append(roots, Root{"/Library/Application Support/Avid/Audio/Plug-Ins", "AAX", ".aaxplugin"})
}

// scan возвращает плагины, упорядоченные по названию, и ошибки доступа к папкам.
// Ошибка в одной папке не мешает обойти остальные.
func scan(roots []Root) ([]Plugin, []error) {
	var (
		plugins []Plugin
		errs    []error
	)

	for _, root := range roots {
		found, rootErrs := scanRoot(root)
		plugins = append(plugins, found...)
		errs = append(errs, rootErrs...)
	}

	slices.SortFunc(plugins, func(a, b Plugin) int {
		return cmp.Or(
			cmp.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)),
			cmp.Compare(a.Format, b.Format),
			cmp.Compare(a.Path, b.Path),
		)
	})

	return plugins, errs
}

// scanRoot обходит одну папку. Отсутствие папки не ошибка.
func scanRoot(root Root) ([]Plugin, []error) {
	// WalkDir не раскрывает ссылку, если корень сам является ссылкой.
	dir, err := filepath.EvalSymlinks(root.Dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}

	if err != nil {
		return nil, []error{fmt.Errorf("нет доступа к %s: %w", root.Dir, err)}
	}

	var (
		plugins []Plugin
		errs    []error
	)

	// Колбэк сам собирает ошибки и никогда не прерывает обход.
	_ = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			errs = append(errs, fmt.Errorf("нет доступа к %s: %w", path, err))
			return nil
		}

		ok, err := isBundle(path, d, root)
		if err != nil {
			errs = append(errs, err)
		}

		if !ok {
			return nil
		}

		size, err := bundleSize(path)
		if err != nil {
			errs = append(errs, err)
		}

		for _, p := range readBundle(path, root.Format) {
			p.Size = size
			plugins = append(plugins, p)
		}

		if !d.IsDir() {
			return nil // SkipDir для ссылки пропустил бы соседние плагины
		}

		return fs.SkipDir
	})

	return plugins, errs
}

// cutDisabled отрезает от пути AU суффикс выключенного плагина и сообщает, был ли он.
// Плагины других форматов приложение не выключает, их пути не меняются.
func cutDisabled(path, format string) (string, bool) {
	if ext := filepath.Ext(path); format == "AU" && strings.EqualFold(ext, disabledSuffix) {
		return strings.TrimSuffix(path, ext), true
	}

	return path, false
}

// isBundle сообщает, является ли запись плагином: каталогом с расширением root.Ext,
// в том числе выключенным, или ссылкой на существующий каталог.
func isBundle(path string, d fs.DirEntry, root Root) (bool, error) {
	if enabled, _ := cutDisabled(path, root.Format); !strings.EqualFold(filepath.Ext(enabled), root.Ext) {
		return false, nil
	}

	if d.Type()&fs.ModeSymlink == 0 {
		return d.IsDir(), nil
	}

	target, err := os.Stat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}

	if err != nil {
		return false, fmt.Errorf("нет доступа к %s: %w", path, err)
	}

	return target.IsDir(), nil
}

// bundleSize складывает размеры файлов внутри плагина, ссылки в нём не раскрывает.
// Если прочитать удалось не всё, размер пустой: частичная сумма выглядела бы как настоящая.
func bundleSize(path string) (string, error) {
	// WalkDir не раскрывает ссылку, если корень сам является ссылкой.
	dir, err := filepath.EvalSymlinks(path)
	if err != nil {
		return "", fmt.Errorf("нет доступа к %s: %w", path, err)
	}

	var total int64

	err = filepath.WalkDir(dir, func(_ string, d fs.DirEntry, err error) error {
		if err != nil || !d.Type().IsRegular() {
			return err
		}

		info, err := d.Info()
		if err != nil {
			return fmt.Errorf("размер файла: %w", err)
		}

		total += info.Size()

		return nil
	})
	if err != nil {
		return "", fmt.Errorf("нет доступа к %s: %w", path, err) // err называет сам файл
	}

	return strconv.FormatInt(total, 10), nil
}

// readBundle читает Info.plist плагина. Файл AU может объявлять несколько
// плагинов, остальные форматы всегда дают ровно один.
func readBundle(path, format string) []Plugin {
	var info map[string]any
	//nolint:gosec // G304: путь получен обходом папок с плагинами
	if data, err := os.ReadFile(filepath.Join(path, "Contents", "Info.plist")); err == nil {
		if _, err := plist.Unmarshal(data, &info); err != nil {
			info = nil
		}
	}

	enabled, disabled := cutDisabled(path, format)

	base := Plugin{
		Name:     cmp.Or(str(info, "CFBundleName"), strings.TrimSuffix(filepath.Base(enabled), filepath.Ext(enabled))),
		Format:   format,
		Version:  cmp.Or(str(info, "CFBundleShortVersionString"), str(info, "CFBundleVersion")),
		Path:     path,
		Disabled: disabled,
	}
	if parts := strings.Split(str(info, "CFBundleIdentifier"), "."); len(parts) >= 3 {
		base.Vendor = parts[1]
	}

	var plugins []Plugin

	if format == "AU" {
		components, _ := info["AudioComponents"].([]any)
		for _, c := range components {
			component, _ := c.(map[string]any)

			name := str(component, "name")
			if name == "" {
				continue // повреждённая запись
			}

			p := base
			if vendor, title, ok := strings.Cut(name, ": "); ok {
				p.Vendor = cmp.Or(strings.TrimSpace(vendor), p.Vendor)
				name = strings.TrimSpace(title)
			}

			p.Name = cmp.Or(name, p.Name)
			plugins = append(plugins, p)
		}
	}

	if len(plugins) == 0 {
		return []Plugin{base}
	}

	return plugins
}

func str(m map[string]any, key string) string {
	s, _ := m[key].(string)
	return strings.TrimSpace(s)
}

// formatSize переводит число байтов в десятичные единицы: 7480000 → «7,5 МБ».
func formatSize(size string) string {
	n, err := strconv.ParseFloat(size, 64)
	if err != nil || n < 1000 {
		return size + " Б"
	}

	n /= 1000
	unit := "КБ"

	for _, next := range []string{"МБ", "ГБ"} {
		if n < 999.95 { // от 999,95 округление дало бы 1000,0
			break
		}

		n /= 1000
		unit = next
	}

	return strings.Replace(fmt.Sprintf("%.1f %s", n, unit), ".", ",", 1)
}

// formatCount пишет число плагинов со словом в нужной форме: 133 → «133 плагина».
func formatCount(n int) string {
	word := "плагинов"

	if tens := n % 100; tens < 11 || tens > 14 {
		switch n % 10 {
		case 1:
			word = "плагин"
		case 2, 3, 4:
			word = "плагина"
		}
	}

	return fmt.Sprintf("%d %s", n, word)
}

// filter оставляет плагины, у которых название, производитель или формат
// содержит query без учёта регистра. Непустой format должен совпасть целиком:
// «VST» не означает «VST3».
func filter(plugins []Plugin, query, format string) []Plugin {
	query = strings.ToLower(strings.TrimSpace(query))

	var found []Plugin

	for _, p := range plugins {
		if format != "" && p.Format != format {
			continue
		}

		if slices.ContainsFunc([]string{p.Name, p.Vendor, p.Format}, func(s string) bool {
			return strings.Contains(strings.ToLower(s), query)
		}) {
			found = append(found, p)
		}
	}

	return found
}

// sortBy упорядочивает plugins по одному полю, пустые значения всегда в конце.
// Сортировка стабильная: при равных значениях остаётся порядок по названию,
// который задал scan.
func sortBy(plugins []Plugin, value func(Plugin) string, compare func(a, b string) int, desc bool) {
	slices.SortStableFunc(plugins, func(a, b Plugin) int {
		x, y := value(a), value(b)
		switch {
		case x == "" && y == "":
			return 0
		case x == "":
			return 1
		case y == "":
			return -1
		case desc:
			return compare(y, x)
		}

		return compare(x, y)
	})
}

func compareText(a, b string) int {
	return cmp.Compare(strings.ToLower(a), strings.ToLower(b))
}

// compareVersion сравнивает числа внутри строк как числа: 9.0 < 10.0.
// Подходит и для размеров.
// Collator хранит буферы, поэтому вызывать только из потока Fyne.
var compareVersion = collate.New(language.Und, collate.Numeric, collate.IgnoreCase).CompareString

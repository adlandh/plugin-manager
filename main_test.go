package main

import (
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

func TestUpdateMessages(t *testing.T) {
	test.NewTempApp(t)
	u := newUI(nil)
	u.errs = []error{errors.New("нет доступа к /locked")}

	check := func(message, status string, rows int) {
		t.Helper()
		if u.message.Text != message || !strings.HasPrefix(u.status.Text, status) || len(u.shown) != rows {
			t.Errorf("message = %q, status = %q, строк %d; want %q, %q, %d",
				u.message.Text, u.status.Text, len(u.shown), message, status, rows)
		}
	}

	u.update()
	check("Плагины не найдены", "Плагинов: 0\nнет доступа к /locked", 0)

	u.all = []Plugin{{Name: "Alpha"}, {Name: "Beta"}}
	u.search.SetText("нет такого")
	check("Ничего не найдено", "Плагинов: 0", 0)
	u.search.SetText("alp")
	check("", "Плагинов: 1", 1)
	u.search.SetText("")
	check("", "Плагинов: 2", 2)
}

// Поиск во время сканирования меняет сообщение, но не строку состояния.
func TestSearchDuringScan(t *testing.T) {
	test.NewTempApp(t)
	u := newUI(nil)
	u.refresh.Disable()
	u.status.SetText("Сканирование…")

	u.search.SetText("a")
	if u.message.Text != "" {
		t.Errorf("до первого результата message = %q, want пусто", u.message.Text)
	}

	u.all = []Plugin{{Name: "Alpha"}}
	u.search.SetText("нет такого")
	if u.message.Text != "Ничего не найдено" {
		t.Errorf("message = %q, want «Ничего не найдено»", u.message.Text)
	}
	u.search.SetText("")
	if u.message.Text != "" || len(u.shown) != 1 {
		t.Errorf("message = %q, строк %d; want пусто и 1", u.message.Text, len(u.shown))
	}
	if u.status.Text != "Сканирование…" {
		t.Errorf("status = %q", u.status.Text)
	}
}

func TestSelectedPath(t *testing.T) {
	test.NewTempApp(t)
	u := newUI(nil)
	u.all = []Plugin{{Name: "Alpha", Path: "/a.vst3"}, {Name: "Beta", Path: "/b.vst3"}}
	u.update()

	u.table.Select(widget.TableCellID{Row: 1})
	if u.path.Text != "/b.vst3" {
		t.Errorf("path = %q, want /b.vst3", u.path.Text)
	}
	u.search.SetText("alp")
	if u.path.Text != pathHint {
		t.Errorf("после поиска path = %q, want подсказку", u.path.Text)
	}
	u.table.Select(widget.TableCellID{Row: 0})
	if u.path.Text != "/a.vst3" {
		t.Errorf("path = %q, want /a.vst3", u.path.Text)
	}
}

func TestSortByHeader(t *testing.T) {
	test.NewTempApp(t)
	u := newUI(nil)
	w := test.NewTempWindow(t, u.table)
	w.SetPadded(false)
	w.Resize(fyne.NewSize(1400, 400))

	// Порядок по названию, как после scan.
	u.all = []Plugin{
		{Name: "Alpha", Vendor: "V2", Format: "VST3", Version: "10.0", Path: "/3"},
		{Name: "Beta", Vendor: "V1", Format: "VST3", Version: "9.0", Path: "/1"},
		{Name: "Gamma", Vendor: "V3", Format: "AU", Version: "", Path: "/2"},
	}
	u.update()

	headers := func() map[string]*header {
		found := map[string]*header{}
		for _, o := range test.LaidOutObjects(u.table) {
			if h, ok := o.(*header); ok && h.Visible() {
				found[h.Text] = h
			}
		}
		return found
	}
	check := func(title string, desc bool, want string) {
		t.Helper()
		if got := names(u.shown); got != want {
			t.Errorf("%s, desc = %v: порядок %q, want %q", title, desc, got, want)
		}
		all := headers()
		if len(all) != len(columns) {
			t.Fatalf("заголовков %d, want %d", len(all), len(columns))
		}
		icon := theme.MenuDropUpIcon()
		if desc {
			icon = theme.MenuDropDownIcon()
		}
		for name, h := range all {
			if name != title && h.Icon != nil {
				t.Errorf("лишний индикатор у «%s»", name)
			}
			if name == title && (h.Icon == nil || h.Icon.Name() != icon.Name()) {
				t.Errorf("неверный индикатор у «%s»", name)
			}
			if h.MinSize().Width > h.Size().Width {
				t.Errorf("заголовок «%s» не помещается: %v > %v", name, h.MinSize().Width, h.Size().Width)
			}
		}
	}
	tap := func(title string) {
		t.Helper()
		// Таблица начинается в углу окна и не прокручена.
		test.TapCanvas(w.Canvas(), headers()[title].Position().AddXY(10, 10))
	}

	check("Название", false, "Alpha Beta Gamma")
	tap("Название")
	check("Название", true, "Gamma Beta Alpha")
	for _, tt := range []struct{ title, asc, desc string }{
		{"Производитель", "Beta Alpha Gamma", "Gamma Alpha Beta"},
		{"Формат", "Gamma Alpha Beta", "Alpha Beta Gamma"},
		{"Путь", "Beta Gamma Alpha", "Alpha Gamma Beta"},
		{"Версия", "Beta Alpha Gamma", "Alpha Beta Gamma"},
	} {
		tap(tt.title)
		check(tt.title, false, tt.asc)
		tap(tt.title)
		check(tt.title, true, tt.desc)
	}

	// Поиск и новое сканирование не сбрасывают сортировку.
	u.search.SetText("vst3")
	check("Версия", true, "Alpha Beta")
	u.all = append(u.all, Plugin{Name: "Omega", Format: "VST3", Version: "11.0"})
	u.update()
	check("Версия", true, "Omega Alpha Beta")
}

// Сортировка возвращает к первой строке и не меняет горизонтальную прокрутку.
func TestSortScrollsToTop(t *testing.T) {
	test.NewTempApp(t)
	u := newUI(nil)
	w := test.NewTempWindow(t, u.table)
	w.Resize(fyne.NewSize(700, 400))
	for i := range 50 {
		u.all = append(u.all, Plugin{Name: fmt.Sprintf("Plugin %02d", i), Format: "AU"})
	}
	u.sort(2)
	scroll := func(dx, dy float32) { test.Scroll(w.Canvas(), fyne.NewPos(100, 200), dx, dy) }
	scroll(-90, 0)
	want := w.Canvas().Capture()

	scroll(0, -50)
	if reflect.DeepEqual(want, w.Canvas().Capture()) {
		t.Fatal("таблица не прокрутилась")
	}
	u.update()
	if !reflect.DeepEqual(want, w.Canvas().Capture()) {
		t.Error("после сортировки положение таблицы неверное")
	}
}

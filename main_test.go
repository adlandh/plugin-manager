package main

import (
	"errors"
	"fmt"
	"net/url"
	"reflect"
	"strings"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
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

func TestSizeCell(t *testing.T) {
	test.NewTempApp(t)
	u := newUI(nil)
	u.all = []Plugin{{Name: "Alpha", Size: "7480000"}, {Name: "Beta"}, {Name: "Gamma", Size: "0"}}
	u.update()

	col := -1
	for i, c := range columns {
		if c.title == "Размер" {
			col = i
		}
	}
	for row, want := range []string{"7,5 МБ", "—", "0 Б"} {
		cell := widget.NewLabel("")
		u.table.UpdateCell(widget.TableCellID{Row: row, Col: col}, cell)
		if cell.Text != want {
			t.Errorf("строка %d: %q, want %q", row, cell.Text, want)
		}
	}
}

// urlApp подменяет открытие адресов, чтобы тесты не запускали Finder.
type urlApp struct {
	fyne.App

	err    error
	opened string
}

func (a *urlApp) OpenURL(u *url.URL) error {
	a.opened = u.String()
	return a.err
}

func TestContextMenu(t *testing.T) {
	a := &urlApp{App: test.NewTempApp(t)}
	fyne.SetCurrentApp(a)
	u := newUI(nil)
	w := test.NewTempWindow(t, u.table)
	w.SetPadded(false)
	w.Resize(fyne.NewSize(1400, 400))
	u.all = []Plugin{
		{Name: "Alpha", Path: "/VST3/My Vendor/a.vst3"},
		{Name: "Beta", Path: "/VST3/Папка #1 100%/b.vst3"},
	}
	u.update()

	overlays := w.Canvas().Overlays()
	// Координаты строк при высоте по умолчанию, таблица начинается в углу окна.
	rowY := func(row int) float32 {
		height := widget.NewLabel("").MinSize().Height + theme.Padding()
		return newHeader().MinSize().Height + theme.Padding() + height*float32(row) + 10
	}
	rightClick := func(x, y float32) {
		if top := overlays.Top(); top != nil {
			overlays.Remove(top)
		}
		test.TapSecondaryAt(u.table, fyne.NewPos(x, y))
	}
	choose := func(label string) {
		t.Helper()
		var item fyne.Tappable
		for _, o := range test.LaidOutObjects(overlays.Top()) {
			if tappable, ok := o.(fyne.Tappable); ok {
				item = tappable // текст пункта идёт сразу после самого пункта
			}
			if text, ok := o.(*canvas.Text); ok && text.Text == label {
				test.Tap(item)
				return
			}
		}
		t.Fatalf("в меню нет пункта «%s»", label)
	}
	check := func(row int) {
		t.Helper()
		if u.selected != row || u.path.Text != u.shown[row].Path || overlays.Top() == nil {
			t.Errorf("selected = %d, path = %q, меню открыто = %v; want строка %d и меню",
				u.selected, u.path.Text, overlays.Top() != nil, row)
		}
	}

	rightClick(20, rowY(0))
	check(0)
	rightClick(20, rowY(0)) // уже выделенная ячейка
	check(0)
	rightClick(700, rowY(1)) // другая строка и другая колонка
	check(1)

	for name, y := range map[string]float32{"заголовок": 5, "пустое место": rowY(2)} {
		rightClick(20, y)
		if overlays.Top() != nil || u.selected != -1 || u.path.Text != pathHint {
			t.Errorf("%s: меню открыто = %v, selected = %d, path = %q",
				name, overlays.Top() != nil, u.selected, u.path.Text)
		}
	}

	rightClick(20, rowY(0))
	choose("Скопировать путь к папке")
	if got := a.Clipboard().Content(); got != "/VST3/My Vendor" {
		t.Errorf("в буфере %q, want /VST3/My Vendor", got)
	}

	// Сканирование при открытом меню не меняет папку.
	rightClick(20, rowY(1))
	u.all = []Plugin{{Name: "Omega", Path: "/other/o.vst3"}}
	u.update()
	choose("Открыть в Finder")
	opened, err := url.Parse(a.opened)
	if err != nil || opened.Scheme != "file" || opened.Path != "/VST3/Папка #1 100%" {
		t.Errorf("открыт адрес %q (%v), want папку /VST3/Папка #1 100%%", a.opened, err)
	}
	if u.status.Text != "Плагинов: 1" {
		t.Errorf("status = %q, want без ошибки", u.status.Text)
	}

	a.err = errors.New("exit status 1")
	rightClick(20, rowY(0))
	choose("Открыть в Finder")
	if want := "Плагинов: 1\nНе удалось открыть папку /other: exit status 1"; u.status.Text != want {
		t.Errorf("status = %q, want %q", u.status.Text, want)
	}

	// Успешное открытие убирает прошлую ошибку.
	a.err = nil
	rightClick(20, rowY(0))
	choose("Открыть в Finder")
	if u.status.Text != "Плагинов: 1" {
		t.Errorf("после успешного открытия status = %q", u.status.Text)
	}

	// То же во время сканирования.
	u.refresh.Disable()
	a.err = errors.New("exit status 1")
	rightClick(20, rowY(0))
	choose("Открыть в Finder")
	a.err = nil
	rightClick(20, rowY(0))
	choose("Открыть в Finder")
	if u.status.Text != "Сканирование…" {
		t.Errorf("во время сканирования status = %q", u.status.Text)
	}
}

// themeApp подменяет оформление macOS.
type themeApp struct {
	fyne.App

	settings *systemSettings
}

type systemSettings struct {
	fyne.Settings

	variant fyne.ThemeVariant
}

func (a *themeApp) Settings() fyne.Settings {
	return a.settings
}

func (s *systemSettings) ThemeVariant() fyne.ThemeVariant {
	return s.variant
}

func newThemeApp(t *testing.T) *themeApp {
	t.Helper()
	a := test.NewTempApp(t)
	system := &themeApp{App: a, settings: &systemSettings{Settings: a.Settings(), variant: theme.VariantDark}}
	fyne.SetCurrentApp(system)
	return system
}

// checkTheme проверяет видимую тему, сохранённый режим и выделение кнопки «Автотема».
func checkTheme(t *testing.T, u *ui, step string, visible fyne.ThemeVariant, mode string) {
	t.Helper()
	want := theme.DefaultTheme().Color(theme.ColorNameBackground, visible)
	if got := theme.Color(theme.ColorNameBackground); got != want {
		t.Errorf("%s: цвет фона %v, want %v", step, got, want)
	}
	if got := fyne.CurrentApp().Preferences().String(themeKey); got != mode {
		t.Errorf("%s: сохранён режим %q, want %q", step, got, mode)
	}
	if got := u.autoTheme.Importance == widget.HighImportance; got != (mode == themeAuto) {
		t.Errorf("%s: «Автотема» выделена = %v", step, got)
	}
}

// Режим, сохранённый прошлым запуском.
func TestSetTheme(t *testing.T) {
	a := newThemeApp(t)
	u := newUI(nil)

	for _, system := range []fyne.ThemeVariant{theme.VariantLight, theme.VariantDark} {
		a.settings.variant = system
		for _, tt := range []struct {
			saved, mode string
			visible     fyne.ThemeVariant
		}{
			{themeLight, themeLight, theme.VariantLight},
			{themeDark, themeDark, theme.VariantDark},
			{themeAuto, themeAuto, system},
			{"неизвестно", themeAuto, system},
		} {
			u.setTheme(tt.saved)
			checkTheme(t, u, fmt.Sprintf("система %d, сохранено %q", system, tt.saved), tt.visible, tt.mode)
		}
	}
}

func TestThemeButtons(t *testing.T) {
	a := newThemeApp(t)
	u := newUI(nil)
	u.setTheme(themeAuto)
	checkTheme(t, u, "запуск", theme.VariantDark, themeAuto)

	test.Tap(u.switchTheme)
	checkTheme(t, u, "смена в автоматическом режиме", theme.VariantLight, themeLight)
	test.Tap(u.switchTheme)
	checkTheme(t, u, "возврат", theme.VariantDark, themeDark)

	a.settings.variant = theme.VariantLight
	checkTheme(t, u, "система изменилась при ручной теме", theme.VariantDark, themeDark)
	test.Tap(u.autoTheme)
	checkTheme(t, u, "автоматический режим", theme.VariantLight, themeAuto)
	test.Tap(u.autoTheme)
	checkTheme(t, u, "повторное нажатие", theme.VariantLight, themeAuto)

	a.settings.variant = theme.VariantDark
	checkTheme(t, u, "система изменилась в автоматическом режиме", theme.VariantDark, themeAuto)
}

func TestThemeKeepsList(t *testing.T) {
	newThemeApp(t)
	u := newUI(nil)
	w := test.NewTempWindow(t, u.content())
	w.Resize(fyne.NewSize(1100, 400))
	u.all = []Plugin{{Name: "Alpha", Path: "/a.vst3"}, {Name: "Alpine", Path: "/b.vst3"}, {Name: "Beta", Path: "/c.vst3"}}
	u.search.SetText("alp")
	u.sort(0) // по убыванию
	u.table.Select(widget.TableCellID{Row: 1})

	check := func(status string) {
		t.Helper()
		if u.search.Text != "alp" || names(u.shown) != "Alpine Alpha" || u.selected != 1 ||
			u.path.Text != "/a.vst3" || u.status.Text != status {
			t.Errorf("запрос %q, строки %q, selected = %d, path = %q, status = %q",
				u.search.Text, names(u.shown), u.selected, u.path.Text, u.status.Text)
		}
	}

	test.Tap(u.switchTheme)
	check("Плагинов: 2")
	test.Tap(u.autoTheme)
	check("Плагинов: 2")

	u.refresh.Disable()
	u.updateStatus()
	test.Tap(u.switchTheme)
	checkTheme(t, u, "во время сканирования", theme.VariantLight, themeLight)
	check("Сканирование…")
}

func TestSortByHeader(t *testing.T) {
	test.NewTempApp(t)
	u := newUI(nil)
	w := test.NewTempWindow(t, u.table)
	w.SetPadded(false)
	w.Resize(fyne.NewSize(1400, 400))

	// Порядок по названию, как после scan.
	u.all = []Plugin{
		{Name: "Alpha", Vendor: "V2", Format: "VST3", Version: "10.0", Size: "1200000000", Path: "/3"},
		{Name: "Beta", Vendor: "V1", Format: "VST3", Version: "9.0", Size: "900000", Path: "/1"},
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
		{"Размер", "Beta Alpha Gamma", "Alpha Beta Gamma"},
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

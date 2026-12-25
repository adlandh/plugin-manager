package main

import (
	"errors"
	"fmt"
	"image/color"
	"net/url"
	"reflect"
	"slices"
	"strings"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

// newTestApp создаёт тестовое приложение с палитрой: в теме Fyne для тестов нет её цветов.
func newTestApp(t *testing.T) fyne.App {
	t.Helper()
	a := test.NewTempApp(t)
	a.Settings().SetTheme(newTheme(themeLight))
	return a
}

func TestUpdateMessages(t *testing.T) {
	newTestApp(t)
	u := newUI(nil)
	u.errs = []error{errors.New("нет доступа к /locked")}

	check := func(message, status string, rows int) {
		t.Helper()
		if u.problems.Hidden || u.problems.Text != "нет доступа к /locked" {
			t.Errorf("ошибки: %q, скрыты = %v", u.problems.Text, u.problems.Hidden)
		}
		if u.message.Text != message || u.status.Text != status || len(u.shown) != rows {
			t.Errorf("message = %q, status = %q, строк %d; want %q, %q, %d",
				u.message.Text, u.status.Text, len(u.shown), message, status, rows)
		}
	}

	u.update()
	check("Плагины не найдены", "0 плагинов", 0)

	u.all = []Plugin{{Name: "Alpha"}, {Name: "Beta"}}
	u.search.SetText("нет такого")
	check("Ничего не найдено", "0 плагинов", 0)
	u.search.SetText("alp")
	check("", "1 плагин", 1)
	u.search.SetText("")
	check("", "2 плагина", 2)
}

// Поиск во время сканирования меняет сообщение, но не строку состояния.
func TestSearchDuringScan(t *testing.T) {
	newTestApp(t)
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

// Нижняя панель: сведения о выбранном плагине и копирование пути.
func TestFooter(t *testing.T) {
	a := newTestApp(t)
	u := newUI(nil)
	w := test.NewTempWindow(t, u.content(func() {}))
	w.Resize(fyne.NewSize(1180, 400))
	long := "/" + strings.Repeat("очень длинная папка/", 15) + "b.vst3"
	u.all = []Plugin{{Name: "Alpha", Path: "/My Vendor/a.vst3"}, {Name: "Beta", Path: long}}
	u.update()

	empty := func(step string) {
		t.Helper()
		if u.path.Text != pathHint || u.name.Visible() || u.nameLine.Visible() || u.copyPath.Visible() {
			t.Errorf("%s: path = %q, название видно = %v, кнопка видна = %v",
				step, u.path.Text, u.name.Visible(), u.copyPath.Visible())
		}
	}
	selected := func(name, path string) {
		t.Helper()
		if u.path.Text != path || u.name.Text != name || !u.name.Visible() || !u.copyPath.Visible() {
			t.Errorf("название %q, path = %q; want %q, %q", u.name.Text, u.path.Text, name, path)
		}
		a.Clipboard().SetContent("")
		test.Tap(u.copyPath)
		if got := a.Clipboard().Content(); got != path {
			t.Errorf("в буфере %q, want %q", got, path)
		}
		// Кнопка стоит за путём и не заходит на число плагинов.
		if x := u.copyPath.Position().X; x < u.path.Size().Width || x+u.copyPath.Size().Width > u.pathRow.Size().Width {
			t.Errorf("кнопка копирования в %v, путь шириной %v, строка %v", x, u.path.Size().Width, u.pathRow.Size().Width)
		}
	}

	empty("запуск")
	u.table.Select(widget.TableCellID{Row: 0})
	selected("Alpha", "/My Vendor/a.vst3")
	height := u.path.MinSize().Height
	u.table.Select(widget.TableCellID{Row: 1})
	selected("Beta", long)
	if got := u.path.MinSize().Height; got <= height {
		t.Errorf("длинный путь не перенесён: высота %v, у короткого %v", got, height)
	}
	u.search.SetText("alp")
	empty("после поиска")
}

func TestSizeCell(t *testing.T) {
	newTestApp(t)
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
		c := &cell{label: widget.NewLabel("")}
		u.table.UpdateCell(widget.TableCellID{Row: row, Col: col}, c)
		if c.label.Text != want {
			t.Errorf("строка %d: %q, want %q", row, c.label.Text, want)
		}
	}
}

func TestStateColumn(t *testing.T) {
	newTestApp(t)
	u := newUI(nil)
	w := test.NewTempWindow(t, u.content(func() {}))
	w.SetPadded(false)
	w.Resize(fyne.NewSize(1230, 700)) // размер окна при запуске
	u.all = []Plugin{{Name: "Alpha", Format: "AU", Disabled: true}, {Name: "Beta", Format: "VST3"}}
	u.update()

	col := -1
	total := -theme.Padding()
	for i, c := range columns {
		if c.title == "Состояние" {
			col = i
		}
		total += u.table.widths[i] + theme.Padding()
	}
	for row, want := range []string{"Выключен", "Включён"} {
		c := &cell{label: widget.NewLabel("")}
		u.table.UpdateCell(widget.TableCellID{Row: row, Col: col}, c)
		if c.label.Text != want {
			t.Errorf("строка %d: %q, want %q", row, c.label.Text, want)
		}
		if text := c.label.MinSize().Width + cellInset; text > columns[col].width {
			t.Errorf("«%s» не помещается: %v > %v", want, text, columns[col].width)
		}
	}
	if got := u.table.Size().Width; total > got {
		t.Errorf("колонки шире таблицы: %v > %v, нужна горизонтальная прокрутка", total, got)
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

// rowY возвращает середину строки при высоте по умолчанию, если таблица начинается в углу окна.
func rowY(row int) float32 {
	height := widget.NewLabel("").MinSize().Height + theme.Padding()
	return newHeader().MinSize().Height + theme.Padding() + height*float32(row) + 10
}

// overlayItem находит в открытом меню или вопросе пункт или кнопку с текстом label, без них — nil.
func overlayItem(w fyne.Window, label string) fyne.Tappable {
	top := w.Canvas().Overlays().Top()
	if top == nil {
		return nil
	}
	var item fyne.Tappable
	for _, o := range test.LaidOutObjects(top) {
		if tappable, ok := o.(fyne.Tappable); ok {
			item = tappable // текст идёт сразу после самого пункта
		}
		if text, ok := o.(*canvas.Text); ok && text.Text == label {
			return item
		}
	}
	return nil
}

func TestContextMenu(t *testing.T) {
	a := &urlApp{App: newTestApp(t)}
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
	rightClick := func(x, y float32) {
		if top := overlays.Top(); top != nil {
			overlays.Remove(top)
		}
		test.TapSecondaryAt(u.table, fyne.NewPos(x, y))
	}
	choose := func(label string) {
		t.Helper()
		item := overlayItem(w, label)
		if item == nil {
			t.Fatalf("в меню нет пункта «%s»", label)
		}
		test.Tap(item)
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
	if u.status.Text != "1 плагин" || u.problems.Visible() {
		t.Errorf("status = %q, ошибка %q, want без ошибки", u.status.Text, u.problems.Text)
	}

	a.err = errors.New("exit status 1")
	rightClick(20, rowY(0))
	choose("Открыть в Finder")
	if want := "не удалось открыть папку /other: exit status 1"; u.problems.Text != want || u.problems.Hidden {
		t.Errorf("ошибка %q, want %q", u.problems.Text, want)
	}
	if u.status.Text != "1 плагин" {
		t.Errorf("при ошибке status = %q", u.status.Text)
	}

	// Успешное открытие убирает прошлую ошибку.
	a.err = nil
	rightClick(20, rowY(0))
	choose("Открыть в Finder")
	if u.status.Text != "1 плагин" || u.problems.Visible() {
		t.Errorf("после успешного открытия status = %q, ошибка %q", u.status.Text, u.problems.Text)
	}

	// То же во время сканирования.
	u.refresh.Disable()
	a.err = errors.New("exit status 1")
	rightClick(20, rowY(0))
	choose("Открыть в Finder")
	a.err = nil
	rightClick(20, rowY(0))
	choose("Открыть в Finder")
	if u.status.Text != "Сканирование…" || u.problems.Visible() {
		t.Errorf("во время сканирования status = %q, ошибка %q", u.status.Text, u.problems.Text)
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
	a := newTestApp(t)
	system := &themeApp{App: a, settings: &systemSettings{Settings: a.Settings(), variant: theme.VariantDark}}
	fyne.SetCurrentApp(system)
	return system
}

// chosen возвращает номера выделенных кнопок переключателя.
func chosen(buttons []*button) []int {
	var list []int
	for i, b := range buttons {
		if b.Importance == widget.HighImportance {
			list = append(list, i)
		}
	}
	return list
}

// checkTheme проверяет видимую тему, сохранённый режим и выделенную кнопку.
func checkTheme(t *testing.T, u *ui, step string, visible fyne.ThemeVariant, mode string) {
	t.Helper()
	want := appTheme{Theme: theme.DefaultTheme()}.Color(theme.ColorNameBackground, visible)
	if got := theme.Color(theme.ColorNameBackground); got != want {
		t.Errorf("%s: цвет фона %v, want %v", step, got, want)
	}
	if got := fyne.CurrentApp().Preferences().String(themeKey); got != mode {
		t.Errorf("%s: сохранён режим %q, want %q", step, got, mode)
	}
	if got := chosen(u.themes); !slices.Equal(got, []int{slices.Index(themeModes, mode)}) {
		t.Errorf("%s: выделены кнопки %v", step, got)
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
	light, dark, auto := u.themes[0], u.themes[1], u.themes[2]

	test.Tap(light)
	checkTheme(t, u, "светлая в автоматическом режиме", theme.VariantLight, themeLight)
	test.Tap(dark)
	checkTheme(t, u, "тёмная", theme.VariantDark, themeDark)

	a.settings.variant = theme.VariantLight
	checkTheme(t, u, "система изменилась при ручной теме", theme.VariantDark, themeDark)
	test.Tap(auto)
	checkTheme(t, u, "автоматический режим", theme.VariantLight, themeAuto)
	test.Tap(auto)
	checkTheme(t, u, "повторное нажатие", theme.VariantLight, themeAuto)

	a.settings.variant = theme.VariantDark
	checkTheme(t, u, "система изменилась в автоматическом режиме", theme.VariantDark, themeAuto)
	test.Tap(dark)
	checkTheme(t, u, "выбор уже видимой темы", theme.VariantDark, themeDark)
}

func TestButtonNames(t *testing.T) {
	newTestApp(t)
	u := newUI(nil)
	var got []string
	u.all = []Plugin{{Name: "Alpha", Format: "AU"}}
	u.update()
	all, _ := newHeader().(*header)
	u.table.UpdateHeader(widget.TableCellID{Row: -1, Col: colCheck}, all)
	for _, b := range append(slices.Clone(u.themes), u.copyPath, all.button) {
		got = append(got, b.AccessibilityLabel())
	}
	want := []string{"Светлая тема", "Тёмная тема", "Тема как в macOS", "Скопировать путь", "Отметить все показанные AU"}
	if !slices.Equal(got, want) {
		t.Errorf("названия кнопок %q, want %q", got, want)
	}
}

func TestThemeKeepsList(t *testing.T) {
	newThemeApp(t)
	u := newUI(nil)
	w := test.NewTempWindow(t, u.content(func() {}))
	w.Resize(fyne.NewSize(1100, 400))
	u.all = []Plugin{
		{Name: "Alpha", Format: "AU", Path: "/a.vst3"}, {Name: "Alpha 3", Format: "VST3", Path: "/a3.vst3"},
		{Name: "Alpine", Format: "AU", Path: "/b.vst3"}, {Name: "Beta", Format: "AU", Path: "/c.vst3"},
	}
	u.search.SetText("alp")
	u.setFormat("AU")
	u.sort(colName) // по убыванию
	u.table.Select(widget.TableCellID{Row: 1})

	check := func(status string) {
		t.Helper()
		if u.search.Text != "alp" || names(u.shown) != "Alpine Alpha" || u.selected != 1 ||
			u.path.Text != "/a.vst3" || u.status.Text != status || !slices.Equal(chosen(u.formats), []int{1}) {
			t.Errorf("запрос %q, строки %q, selected = %d, path = %q, status = %q, форматы %v",
				u.search.Text, names(u.shown), u.selected, u.path.Text, u.status.Text, chosen(u.formats))
		}
	}

	test.Tap(u.themes[0])
	check("2 плагина")
	test.Tap(u.themes[2])
	check("2 плагина")

	u.refresh.Disable()
	u.updateStatus()
	test.Tap(u.themes[0])
	checkTheme(t, u, "во время сканирования", theme.VariantLight, themeLight)
	check("Сканирование…")
}

func TestFormatButtons(t *testing.T) {
	newTestApp(t)
	u := newUI(nil)
	u.all = []Plugin{
		{Name: "Alpha", Format: "AU"}, {Name: "Alpine", Format: "VST3"},
		{Name: "Beta", Format: "VST"}, {Name: "Gamma", Format: "VST3"},
	}
	u.update()

	check := func(step string, button int, rows, status, message string) {
		t.Helper()
		if names(u.shown) != rows || u.status.Text != status || u.message.Text != message ||
			!slices.Equal(chosen(u.formats), []int{button}) {
			t.Errorf("%s: строки %q, status = %q, message = %q, выделены %v",
				step, names(u.shown), u.status.Text, u.message.Text, chosen(u.formats))
		}
	}

	check("запуск", 0, "Alpha Alpine Beta Gamma", "4 плагина", "")
	test.Tap(u.formats[3])
	check("VST", 3, "Beta", "1 плагин", "")
	test.Tap(u.formats[5])
	check("AAX", 5, "", "0 плагинов", "Ничего не найдено")
	test.Tap(u.formats[2])
	check("VST3", 2, "Alpine Gamma", "2 плагина", "")
	u.search.SetText("alp")
	check("VST3 и запрос", 2, "Alpine", "1 плагин", "")
	u.search.SetText("")
	u.sort(colName)
	check("сортировка", 2, "Gamma Alpine", "2 плагина", "")
	u.all = append(u.all, Plugin{Name: "Omega", Format: "VST3"}, Plugin{Name: "Zeta", Format: "AU"})
	u.update()
	check("новое сканирование", 2, "Omega Gamma Alpine", "3 плагина", "")
	test.Tap(u.formats[0])
	check("все форматы", 0, "Zeta Omega Gamma Beta Alpine Alpha", "6 плагинов", "")
}

// rowColors возвращает фон строк таблицы, цвет общий для всех ячеек строки.
func rowColors(t *testing.T, cells map[widget.TableCellID]*cell, rows int) []color.Color {
	t.Helper()
	var colors []color.Color
	for row := range rows {
		for col := range columns {
			c := cells[widget.TableCellID{Row: row, Col: col}]
			if c == nil {
				t.Fatalf("ячейка %d, %d не показана", row, col)
			}
			if col == 0 {
				colors = append(colors, c.bg.FillColor)
			} else if c.bg.FillColor != colors[row] {
				t.Errorf("строка %d закрашена не целиком", row)
			}
			if c.bg.Size().Width != c.Size().Width+theme.Padding() {
				t.Errorf("фон не закрывает промежуток: %v при ячейке %v", c.bg.Size(), c.Size())
			}
		}
	}
	return colors
}

func TestRowHighlight(t *testing.T) {
	newTestApp(t)
	u := newUI(nil)
	cells := map[widget.TableCellID]*cell{} // какая ячейка сейчас показывает строку и колонку
	u.table.UpdateCell = func(id widget.TableCellID, o fyne.CanvasObject) {
		u.updateCell(id, o)
		cells[id], _ = o.(*cell)
	}
	w := test.NewTempWindow(t, u.table)
	w.SetPadded(false)
	w.Resize(fyne.NewSize(1400, 400))
	u.all = []Plugin{{Name: "Alpha"}, {Name: "Beta"}, {Name: "Gamma"}}
	u.update()

	plain, hover, selected := theme.Color(theme.ColorNameBackground), theme.Color(colorRowHover), theme.Color(colorRowSelected)
	check := func(step string, want ...color.Color) {
		t.Helper()
		if got := rowColors(t, cells, len(u.shown)); !slices.Equal(got, want) {
			t.Errorf("%s: фон строк %v, want %v", step, got, want)
		}
	}
	move := func(y float32) {
		u.table.MouseMoved(&desktop.MouseEvent{PointEvent: fyne.PointEvent{Position: fyne.NewPos(300, y)}})
	}

	check("запуск", plain, plain, plain)
	move(60)
	check("указатель на первой строке", hover, plain, plain)
	move(5)
	check("указатель на заголовке", plain, plain, plain)
	move(100)
	check("указатель на второй строке", plain, hover, plain)
	move(300)
	check("указатель под строками", plain, plain, plain)
	move(60)
	u.table.MouseOut()
	check("указатель ушёл", plain, plain, plain)

	test.TapAt(u.table, fyne.NewPos(700, 60))
	check("нажатие", selected, plain, plain)
	u.table.TypedKey(&fyne.KeyEvent{Name: fyne.KeyDown})
	check("стрелка", selected, hover, plain)
	u.table.TypedKey(&fyne.KeyEvent{Name: fyne.KeySpace})
	check("пробел", plain, selected, plain)
	u.table.TypedKey(&fyne.KeyEvent{Name: fyne.KeyDown})
	u.table.FocusLost()
	check("фокус ушёл", plain, selected, plain)
}

// Колонка пути занимает остаток ширины, ширину от мыши сохраняет до смены размера окна.
func TestPathColumnWidth(t *testing.T) {
	newTestApp(t)
	u := newUI(nil)
	w := test.NewTempWindow(t, u.table)
	w.SetPadded(false)
	u.all = []Plugin{{Name: "Alpha"}}
	last := len(columns) - 1
	u.update()

	width := func() float32 {
		t.Helper()
		for _, o := range test.LaidOutObjects(u.table) {
			if h, ok := o.(*header); ok && h.button.Text == columns[last].title {
				return h.Size().Width
			}
		}
		t.Fatal("колонка пути не видна")
		return 0
	}
	var rest float32
	for _, c := range columns[:last] {
		rest += c.width + theme.Padding()
	}

	w.Resize(fyne.NewSize(1600, 400))
	if got := width(); got != 1600-rest {
		t.Errorf("при ширине 1600 колонка %v, want %v", got, 1600-rest)
	}
	u.table.SetColumnWidth(last, 500)
	u.update()
	if got := width(); got != 500 {
		t.Errorf("update изменил ширину: %v, want 500", got)
	}
	w.Resize(fyne.NewSize(1000, 400))
	if got := width(); got != columns[last].width {
		t.Errorf("при ширине 1000 колонка %v, want %v", got, columns[last].width)
	}

	// Остаток считается от ширин, которые другим колонкам задали мышью.
	for i, delta := range []float32{100, -100} {
		u.table.SetColumnWidth(colName, columns[colName].width+delta)
		window := float32(1600 + i*100)
		w.Resize(fyne.NewSize(window, 400))
		if got, want := width(), window-rest-delta; got != want {
			t.Errorf("колонка названия изменена на %v: колонка пути %v, want %v", delta, got, want)
		}
	}
}

func TestTitleBar(t *testing.T) {
	newTestApp(t)
	u := newUI(nil)
	presses := 0
	content := u.content(func() { presses++ })
	w := test.NewTempWindow(t, content)
	w.SetPadded(false)
	w.Resize(fyne.NewSize(1180, 400))

	var bar *titleBar
	for _, o := range test.LaidOutObjects(content) {
		if b, ok := o.(*titleBar); ok {
			bar = b
		}
	}
	if bar == nil {
		t.Fatal("в окне нет шапки")
	}
	bar.MouseDown(&desktop.MouseEvent{Button: desktop.MouseButtonPrimary})
	bar.MouseDown(&desktop.MouseEvent{Button: desktop.MouseButtonSecondary})
	if presses != 1 {
		t.Errorf("нажатий %d, want 1: окно тянут только левой кнопкой", presses)
	}
}

func TestSortByHeader(t *testing.T) {
	newTestApp(t)
	u := newUI(nil)
	w := test.NewTempWindow(t, u.table)
	w.SetPadded(false)
	w.Resize(fyne.NewSize(1400, 400))

	// Порядок по названию, как после scan.
	u.all = []Plugin{
		{Name: "Alpha", Vendor: "V2", Format: "VST3", Version: "10.0", Size: "1200000000", Path: "/3"},
		{Name: "Beta", Vendor: "V1", Format: "VST3", Version: "9.0", Size: "900000", Path: "/1", Disabled: true},
		{Name: "Gamma", Vendor: "V3", Format: "AU", Version: "", Path: "/2"},
	}
	u.update()

	headers := func() map[string]*header {
		found := map[string]*header{}
		for _, o := range test.LaidOutObjects(u.table) {
			if h, ok := o.(*header); ok && h.Visible() {
				found[h.button.Text] = h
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
			if name == "" {
				continue // галочка в заголовке
			}
			if name != title && h.button.Icon != nil {
				t.Errorf("лишний индикатор у «%s»", name)
			}
			if name == title && (h.button.Icon == nil || h.button.Icon.Name() != icon.Name()) {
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
		{"Состояние", "Alpha Gamma Beta", "Beta Alpha Gamma"},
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
	newTestApp(t)
	u := newUI(nil)
	w := test.NewTempWindow(t, u.table)
	w.Resize(fyne.NewSize(700, 400))
	for i := range 50 {
		u.all = append(u.all, Plugin{Name: fmt.Sprintf("Plugin %02d", i), Format: "AU"})
	}
	u.sort(3)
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

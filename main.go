// Plugin Manager показывает музыкальные плагины, установленные на macOS.
package main

import (
	"errors"
	"fmt"
	"image/color"
	"net/url"
	"path/filepath"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

var columns = []struct {
	value   func(Plugin) string
	compare func(a, b string) int
	show    func(string) string // вид известного значения в ячейке, nil — без изменений
	title   string
	width   float32
}{
	{title: "Название", width: 260, value: func(p Plugin) string { return p.Name }, compare: compareText},
	{title: "Производитель", width: 190, value: func(p Plugin) string { return p.Vendor }, compare: compareText},
	{title: "Формат", width: 100, value: func(p Plugin) string { return p.Format }, compare: compareText},
	{title: "Версия", width: 110, value: func(p Plugin) string { return p.Version }, compare: compareVersion},
	{
		title: "Размер", width: 100, value: func(p Plugin) string { return p.Size }, compare: compareVersion,
		show: formatSize,
	},
	{title: "Путь", width: 620, value: func(p Plugin) string { return p.Path }, compare: compareText},
}

const pathHint = "Выберите строку, чтобы увидеть полный путь"

// Режимы темы. Любое другое значение означает автоматический режим: тему задаёт macOS.
const (
	themeAuto  = ""
	themeLight = "light"
	themeDark  = "dark"

	themeKey = "theme" // ключ в настройках приложения
)

// variantTheme — тема, которая не зависит от оформления macOS.
type variantTheme struct {
	fyne.Theme

	variant fyne.ThemeVariant
}

// Color реализует fyne.Theme.
func (t variantTheme) Color(name fyne.ThemeColorName, _ fyne.ThemeVariant) color.Color {
	return t.Theme.Color(name, t.variant)
}

// header — заголовок колонки, по нажатию сортирует таблицу.
type header struct {
	widget.Button
}

func newHeader() fyne.CanvasObject {
	h := &header{}
	h.Alignment = widget.ButtonAlignLeading
	h.Importance = widget.LowImportance
	h.ExtendBaseWidget(h)

	return h
}

// Cursor убирает курсор изменения ширины: таблица не узнаёт, что указатель
// перешёл с границы колонки на кнопку.
func (h *header) Cursor() desktop.Cursor {
	return desktop.DefaultCursor
}

// pluginTable — таблица, которая сообщает о правом клике. Ячейкам этот метод
// добавлять нельзя: они перехватят и левый клик, и строки перестанут выделяться.
type pluginTable struct {
	onSecondary func(*fyne.PointEvent)

	widget.Table
}

// TappedSecondary реализует fyne.SecondaryTappable.
func (t *pluginTable) TappedSecondary(e *fyne.PointEvent) {
	t.onSecondary(e)
}

// ui хранит состояние окна. Поля меняются только в потоке Fyne.
type ui struct {
	search      *widget.Entry
	switchTheme *widget.Button
	autoTheme   *widget.Button // выделена в автоматическом режиме
	refresh     *widget.Button
	table       *pluginTable
	message     *widget.Label
	path        *widget.Label // полный путь выбранной строки, его можно выделить
	status      *widget.Label

	themeMode string // themeAuto, themeLight или themeDark

	roots []Root

	all, shown []Plugin
	errs       []error

	selected int // индекс в shown, -1 — ничего не выделено
	sortCol  int // индекс в columns
	sortDesc bool
}

func newUI(roots []Root) *ui {
	u := &ui{
		roots:   roots,
		search:  widget.NewEntry(),
		message: widget.NewLabel(""),
		path:    widget.NewLabel(pathHint),
		status:  widget.NewLabel(""),

		selected: -1,
	}
	u.search.SetPlaceHolder("Поиск по названию, производителю или формату")
	u.search.OnChanged = func(string) { u.update() }
	u.switchTheme = widget.NewButtonWithIcon("Сменить тему", theme.ColorPaletteIcon(), u.toggleTheme)
	u.autoTheme = widget.NewButtonWithIcon("Автотема", theme.ComputerIcon(), func() { u.setTheme(themeAuto) })
	u.refresh = widget.NewButtonWithIcon("Обновить", theme.ViewRefreshIcon(), u.rescan)
	u.path.Selectable = true
	u.path.Wrapping = fyne.TextWrapBreak
	u.status.Wrapping = fyne.TextWrapWord

	u.table = &pluginTable{
		onSecondary: u.showMenu,
		Length:      func() (int, int) { return len(u.shown), len(columns) },
		CreateCell: func() fyne.CanvasObject {
			label := widget.NewLabel("")
			label.Truncation = fyne.TextTruncateEllipsis

			return label
		},
		UpdateCell: u.updateCell,
	}
	u.table.ExtendBaseWidget(u.table)
	u.table.OnSelected = func(id widget.TableCellID) {
		if id.Row >= 0 && id.Row < len(u.shown) {
			u.selected = id.Row
			u.path.SetText(u.shown[id.Row].Path)
		}
	}
	u.table.OnUnselected = func(widget.TableCellID) {
		u.selected = -1
		u.path.SetText(pathHint)
	}
	u.table.ShowHeaderRow = true
	u.table.CreateHeader = newHeader
	u.table.UpdateHeader = u.updateHeader

	for i, c := range columns {
		u.table.SetColumnWidth(i, c.width)
	}

	return u
}

// updateCell показывает значение колонки, неизвестное — прочерком.
func (u *ui) updateCell(id widget.TableCellID, cell fyne.CanvasObject) {
	c := columns[id.Col]

	text := c.value(u.shown[id.Row])
	if text == "" {
		text = "—"
	} else if c.show != nil {
		text = c.show(text)
	}

	if label, ok := cell.(*widget.Label); ok {
		label.SetText(text)
	}
}

// updateHeader показывает название колонки и направление сортировки.
func (u *ui) updateHeader(id widget.TableCellID, cell fyne.CanvasObject) {
	h, ok := cell.(*header)
	if !ok {
		return
	}

	h.Text = columns[id.Col].title

	h.Icon = nil
	if id.Col == u.sortCol {
		h.Icon = theme.MenuDropUpIcon()
		if u.sortDesc {
			h.Icon = theme.MenuDropDownIcon()
		}
	}

	h.OnTapped = func() { u.sort(id.Col) }
	h.Refresh()
}

func (u *ui) content() fyne.CanvasObject {
	return container.NewBorder(
		container.NewBorder(nil, nil, nil, container.NewHBox(u.switchTheme, u.autoTheme, u.refresh), u.search),
		container.NewVBox(u.path, u.status), nil, nil,
		container.NewStack(u.table, container.NewCenter(u.message)),
	)
}

// setTheme применяет и сохраняет режим темы.
func (u *ui) setTheme(mode string) {
	t := theme.DefaultTheme() // следует за оформлением macOS
	u.autoTheme.Importance = widget.MediumImportance

	switch mode {
	case themeLight:
		t = variantTheme{Theme: t, variant: theme.VariantLight}
	case themeDark:
		t = variantTheme{Theme: t, variant: theme.VariantDark}
	default:
		mode = themeAuto
		u.autoTheme.Importance = widget.HighImportance
	}

	u.themeMode = mode
	fyne.CurrentApp().Preferences().SetString(themeKey, mode)
	fyne.CurrentApp().Settings().SetTheme(t)
	u.autoTheme.Refresh()
}

// toggleTheme заменяет видимую тему на противоположную.
func (u *ui) toggleTheme() {
	light := u.themeMode == themeLight
	if u.themeMode == themeAuto {
		light = fyne.CurrentApp().Settings().ThemeVariant() == theme.VariantLight
	}

	if light {
		u.setTheme(themeDark)
	} else {
		u.setTheme(themeLight)
	}
}

// showMenu выделяет строку под указателем и открывает её контекстное меню.
func (u *ui) showMenu(e *fyne.PointEvent) {
	// Строку по координатам умеет находить только сама таблица. Выделение снимается
	// заранее: на уже выделенную ячейку она не откликается.
	u.table.UnselectAll()
	u.table.Tapped(e)

	if u.selected < 0 {
		return // заголовок, промежуток или пустое место
	}

	// Папка запоминается сразу: пока меню открыто, сканирование может заменить строки.
	dir := filepath.Dir(u.shown[u.selected].Path)
	menu := fyne.NewMenu("",
		fyne.NewMenuItem("Открыть в Finder", func() { u.openDir(dir) }),
		fyne.NewMenuItem("Скопировать путь к папке", func() { fyne.CurrentApp().Clipboard().SetContent(dir) }),
	)
	widget.ShowPopUpMenuAtPosition(menu, fyne.CurrentApp().Driver().CanvasForObject(u.table), e.AbsolutePosition)
}

func (u *ui) openDir(dir string) {
	err := fyne.CurrentApp().OpenURL(&url.URL{Scheme: "file", Path: dir})

	u.updateStatus() // убирает ошибку прошлого открытия

	if err != nil {
		u.status.SetText(fmt.Sprintf("%s\nНе удалось открыть папку %s: %v", u.status.Text, dir, err))
	}
}

// rescan сканирует папки в фоне. Вызывать из потока Fyne.
func (u *ui) rescan() {
	u.refresh.Disable()
	u.updateStatus()

	go func() {
		plugins, errs := scan(u.roots)

		fyne.Do(func() {
			u.all, u.errs = plugins, errs
			u.refresh.Enable()
			u.update()
		})
	}()
}

// sort сортирует по колонке col, повторный вызов меняет направление.
func (u *ui) sort(col int) {
	u.sortDesc = col == u.sortCol && !u.sortDesc
	u.sortCol = col
	u.update()
}

// update применяет поисковый запрос и сортировку к последнему результату сканирования.
func (u *ui) update() {
	u.shown = filter(u.all, u.search.Text)
	c := columns[u.sortCol]
	sortBy(u.shown, c.value, c.compare, u.sortDesc)
	u.table.UnselectAll()
	u.table.Refresh()
	u.table.ScrollToTop()
	// Fyne 2.8.5: ScrollToTop меняет смещение, но не сдвигает строки до смены размера.
	size := u.table.Size()
	u.table.Resize(size.AddWidthHeight(0, 1))
	u.table.Resize(size)

	switch {
	case len(u.all) == 0 && u.refresh.Disabled():
		u.message.SetText("") // результата ещё нет
	case len(u.all) == 0:
		u.message.SetText("Плагины не найдены")
	case len(u.shown) == 0:
		u.message.SetText("Ничего не найдено")
	default:
		u.message.SetText("")
	}

	u.updateStatus()
}

// updateStatus показывает ход сканирования либо его итог: число плагинов и ошибки.
func (u *ui) updateStatus() {
	if u.refresh.Disabled() {
		u.status.SetText("Сканирование…")
		return
	}

	status := fmt.Sprintf("Плагинов: %d", len(u.shown))
	if err := errors.Join(u.errs...); err != nil {
		status += "\n" + err.Error()
	}

	u.status.SetText(status)
}

func main() {
	a := app.NewWithID("local.plugin-manager")
	w := a.NewWindow("Музыкальные плагины")
	u := newUI(defaultRoots())
	u.setTheme(a.Preferences().String(themeKey))
	w.SetContent(u.content())
	w.Resize(fyne.NewSize(1100, 700))
	w.Canvas().Focus(u.search)
	u.rescan()
	w.ShowAndRun()
}

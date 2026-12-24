// Plugin Manager показывает музыкальные плагины, установленные на macOS.
package main

import (
	"cmp"
	"errors"
	"fmt"
	"net/url"
	"path/filepath"
	"slices"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

// columns описывает таблицу. Последняя колонка занимает всю оставшуюся ширину,
// width для неё — минимум.
var columns = []struct {
	value   func(Plugin) string
	compare func(a, b string) int
	show    func(string) string // вид известного значения в ячейке, nil — без изменений
	title   string
	width   float32
	tag     bool // показать значение плашкой
	mono    bool // моноширинный шрифт
}{
	{title: "Название", width: 225, value: func(p Plugin) string { return p.Name }, compare: compareText},
	{title: "Производитель", width: 180, value: func(p Plugin) string { return p.Vendor }, compare: compareText},
	{title: "Формат", width: 110, value: func(p Plugin) string { return p.Format }, compare: compareText, tag: true},
	{title: "Состояние", width: 130, value: state, compare: compareText},
	{title: "Версия", width: 105, value: func(p Plugin) string { return p.Version }, compare: compareVersion},
	{
		title: "Размер", width: 105, value: func(p Plugin) string { return p.Size }, compare: compareVersion,
		show: formatSize,
	},
	{title: "Путь", width: 300, value: func(p Plugin) string { return p.Path }, compare: compareText, mono: true},
}

// state возвращает состояние плагина для таблицы.
func state(p Plugin) string {
	if p.Disabled {
		return "Выключен"
	}

	return "Включён"
}

const (
	appName  = "Plugin Manager"
	pathHint = "Выберите строку, чтобы увидеть полный путь"

	windowButtonsWidth = 92 // место в шапке под кнопками окна macOS
)

// Режимы темы. Любое другое значение означает автоматический режим: тему задаёт macOS.
const (
	themeAuto  = ""
	themeLight = "light"
	themeDark  = "dark"

	themeKey = "theme" // ключ в настройках приложения
)

// themeModes — режимы в порядке кнопок переключателя.
var themeModes = []string{themeLight, themeDark, themeAuto}

// formats — фильтры в порядке кнопок, пустой показывает все форматы.
var formats = []string{"", "AU", "VST3", "VST", "CLAP", "AAX"}

// ui хранит состояние окна. Поля меняются только в потоке Fyne.
type ui struct {
	window  fyne.Window // над ним открывается вопрос о выключении
	search  *widget.Entry
	themes  []*button // в порядке themeModes
	formats []*button // в порядке formats
	refresh *widget.Button
	table   *pluginTable
	message *widget.Label

	name     *widget.Label // название выбранного плагина
	nameLine *widget.Separator
	path     *widget.Label // полный путь выбранной строки, его можно выделить
	copyPath *button
	pathRow  *fyne.Container // path и copyPath
	status   *widget.Label   // число плагинов или ход сканирования
	problems *widget.Label   // ошибки, скрыта без них

	format   string // действующий фильтр из formats
	progress string // что делается, пока refresh выключена; пусто — сканирование

	roots []Root

	all, shown []Plugin
	errs       []error

	selected int // индекс в shown, -1 — ничего не выделено
	hovered  int // строка под указателем или курсором клавиатуры, -1 — нет
	sortCol  int // индекс в columns
	sortDesc bool
}

func newUI(roots []Root) *ui {
	u := &ui{
		roots:    roots,
		search:   widget.NewEntry(),
		message:  widget.NewLabel(""),
		name:     widget.NewLabelWithStyle("", fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
		nameLine: widget.NewSeparator(),
		path:     widget.NewLabel(""),
		status:   widget.NewLabel(""),
		problems: widget.NewLabel(""),

		selected: -1,
		hovered:  -1,
	}
	u.search.SetPlaceHolder("Поиск плагинов")
	u.search.Icon = theme.SearchIcon()
	u.search.OnChanged = func(string) { u.update() }
	u.refresh = widget.NewButtonWithIcon("Обновить", theme.ViewRefreshIcon(), u.rescan)
	u.copyPath = newButton("Скопировать путь", "", theme.ContentCopyIcon(), func() {
		fyne.CurrentApp().Clipboard().SetContent(u.path.Text)
	})
	u.copyPath.Importance = widget.LowImportance
	u.path.Selectable = true
	u.path.Wrapping = fyne.TextWrapBreak
	u.pathRow = container.New(pathLayout{}, u.path, u.copyPath)
	u.problems.Wrapping = fyne.TextWrapWord
	u.problems.Hide()

	u.newSwitches()
	u.newTable()
	u.showSelected()

	return u
}

// newSwitches создаёт кнопки темы и форматов.
func (u *ui) newSwitches() {
	for i, b := range []struct {
		icon fyne.Resource
		name string
	}{
		{iconSun, "Светлая тема"},
		{iconMoon, "Тёмная тема"},
		{theme.ComputerIcon(), "Тема как в macOS"},
	} {
		u.themes = append(u.themes, newButton(b.name, "", b.icon, func() { u.setTheme(themeModes[i]) }))
	}

	for _, format := range formats {
		title := cmp.Or(format, "Все форматы")
		u.formats = append(u.formats, newButton(title, title, nil, func() { u.setFormat(format) }))
	}

	choose(u.formats, 0)
}

func (u *ui) newTable() {
	u.table = &pluginTable{
		onSecondary: u.showMenu,
		onHover:     u.hover,
		widths:      make([]float32, len(columns)),

		Length:        func() (int, int) { return len(u.shown), len(columns) },
		CreateCell:    newCell,
		UpdateCell:    u.updateCell,
		ShowHeaderRow: true,
		CreateHeader:  newHeader,
		UpdateHeader:  u.updateHeader,
		// Вместе с линиями таблица скрывает и своё выделение одной ячейки.
		HideSeparators: true,
		OnHighlighted:  func(id widget.TableCellID) { u.hover(id.Row) },
	}
	u.table.ExtendBaseWidget(u.table)
	u.table.OnSelected = func(id widget.TableCellID) {
		if id.Row >= 0 && id.Row < len(u.shown) {
			u.selected, u.hovered = id.Row, id.Row
			u.showSelected()
		}
	}
	u.table.OnUnselected = func(widget.TableCellID) {
		u.selected = -1
		u.showSelected()
	}

	for i, c := range columns {
		u.table.widths[i] = c.width
		u.table.SetColumnWidth(i, c.width)
	}
}

// showSelected показывает выделенную строку в таблице и сведения о ней под таблицей.
func (u *ui) showSelected() {
	u.path.TextStyle.Monospace = u.selected >= 0

	if u.selected >= 0 {
		u.name.SetText(u.shown[u.selected].Name)
		u.path.SetText(u.shown[u.selected].Path)
		u.name.Show()
		u.nameLine.Show()
		u.copyPath.Show()
	} else {
		u.path.SetText(pathHint)
		u.name.Hide()
		u.nameLine.Hide()
		u.copyPath.Hide()
	}

	u.pathRow.Refresh() // ширина пути и место кнопки зависят от текста
	u.table.Refresh()
}

// hover подсвечивает строку, -1 убирает подсветку.
func (u *ui) hover(row int) {
	if row != u.hovered {
		u.hovered = row
		u.table.Refresh()
	}
}

// updateCell показывает значение колонки, неизвестное — прочерком.
func (u *ui) updateCell(id widget.TableCellID, object fyne.CanvasObject) {
	c, ok := object.(*cell)
	if !ok {
		return
	}

	col := columns[id.Col]

	text := col.value(u.shown[id.Row])
	if text == "" {
		text = "—"
	} else if col.show != nil {
		text = col.show(text)
	}

	c.label.Text = text
	c.label.TextStyle.Monospace = col.mono
	c.tag = col.tag
	c.selected = id.Row == u.selected
	c.hover = id.Row == u.hovered
	c.Refresh()
}

// updateHeader показывает название колонки и направление сортировки.
func (u *ui) updateHeader(id widget.TableCellID, object fyne.CanvasObject) {
	h, ok := object.(*header)
	if !ok {
		return
	}

	// Размер заголовка таблица задаёт до этого вызова, в том числе когда колонку тянут мышью.
	u.table.widths[id.Col] = h.Size().Width
	h.button.Text = columns[id.Col].title

	h.button.Icon = nil
	if id.Col == u.sortCol {
		h.button.Icon = theme.MenuDropUpIcon()
		if u.sortDesc {
			h.button.Icon = theme.MenuDropDownIcon()
		}
	}

	h.button.OnTapped = func() { u.sort(id.Col) }
	h.Refresh()
}

// content собирает окно. onPress вызывается при нажатии на шапку.
func (u *ui) content(onPress func()) fyne.CanvasObject {
	title := widget.NewLabelWithStyle(appName, fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	title.SizeName = theme.SizeNameSubHeadingText
	logo := widget.NewIcon(theme.NewColoredResource(iconPlug, colorLogo))
	bar := newTitleBar(container.New(layout.NewCustomPaddedLayout(0, 0, windowButtonsWidth, 12), container.NewHBox(
		container.NewCenter(container.NewGridWrap(fyne.NewSquareSize(26), logo)), title,
		layout.NewSpacer(), container.New(layout.NewCustomPaddedLayout(3, 3, 0, 0), newSwitch(u.themes)),
	)), onPress)

	tools := container.New(layout.NewCustomPaddedLayout(10, 10, 16, 16), container.NewBorder(nil, nil, nil,
		container.New(layout.NewCustomPaddedHBoxLayout(12),
			widget.NewSeparator(), newSwitch(u.formats), widget.NewSeparator(), u.refresh),
		u.search,
	))

	footer := container.New(layout.NewCustomPaddedLayout(6, 6, 8, 8), container.NewVBox(
		container.NewBorder(nil, nil, container.NewHBox(u.name, u.nameLine), u.status, u.pathRow),
		u.problems,
	))

	return container.NewBorder(
		container.NewVBox(bar, tools), container.NewVBox(widget.NewSeparator(), footer), nil, nil,
		container.NewStack(u.table, container.NewCenter(u.message)),
	)
}

// setTheme применяет и сохраняет режим темы.
func (u *ui) setTheme(mode string) {
	if !slices.Contains(themeModes, mode) {
		mode = themeAuto
	}

	fyne.CurrentApp().Preferences().SetString(themeKey, mode)
	fyne.CurrentApp().Settings().SetTheme(newTheme(mode))
	choose(u.themes, slices.Index(themeModes, mode))
}

// setFormat оставляет в таблице плагины одного формата, пустой — всех.
func (u *ui) setFormat(format string) {
	u.format = format
	choose(u.formats, slices.Index(formats, format))
	u.update()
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

	// Плагин запоминается сразу: пока меню открыто, сканирование может заменить строки.
	p := u.shown[u.selected]
	dir := filepath.Dir(p.Path)
	menu := fyne.NewMenu("",
		fyne.NewMenuItem("Открыть в Finder", func() { u.openDir(dir) }),
		fyne.NewMenuItem("Скопировать путь к папке", func() { fyne.CurrentApp().Clipboard().SetContent(dir) }),
	)

	if p.Format == "AU" {
		item := fyne.NewMenuItem("Выключить", func() { u.confirmDisable(p) })
		if p.Disabled {
			item = fyne.NewMenuItem("Включить", func() { u.toggle(p) })
		}

		item.Disabled = u.refresh.Disabled()
		menu.Items = append(menu.Items, item)
	}

	widget.ShowPopUpMenuAtPosition(menu, fyne.CurrentApp().Driver().CanvasForObject(u.table), e.AbsolutePosition)
}

// confirmDisable спрашивает, выключить ли плагин, и называет все Audio Units из его файла.
func (u *ui) confirmDisable(p Plugin) {
	var names []string // одинаковые имена остаются: в таблице это тоже разные строки

	for _, other := range u.all {
		if other.Path == p.Path {
			names = append(names, "«"+other.Name+"»")
		}
	}

	text := "«" + p.Name + "» исчезнет из GarageBand и всех других программ с Audio Units, " +
		"а проекты с ним откроются без него."
	if len(names) > 1 {
		text = "В одном файле лежит несколько плагинов: " + strings.Join(names, ", ") + ". " +
			"Все они исчезнут из GarageBand и всех других программ с Audio Units, " +
			"а проекты с ними откроются без них."
	}

	question := dialog.NewConfirm("Выключить плагин?", text+" Перед выключением закройте эти программы.",
		func(yes bool) {
			if yes {
				u.toggle(p)
			}
		}, u.window)
	question.SetConfirmText("Выключить")
	question.SetDismissText("Отмена")
	question.Show()
}

// toggle выключает или включает плагин в фоне и обновляет список.
func (u *ui) toggle(p Plugin) {
	if u.refresh.Disabled() {
		return // пока меню или вопрос были открыты, началась другая работа
	}

	u.run("Переключение плагина…", func() error { return togglePlugin(p.Path) })
}

func (u *ui) openDir(dir string) {
	err := fyne.CurrentApp().OpenURL(&url.URL{Scheme: "file", Path: dir})

	u.updateStatus() // убирает ошибку прошлого открытия

	if err != nil {
		u.showProblems(append(slices.Clone(u.errs), fmt.Errorf("не удалось открыть папку %s: %w", dir, err)))
	}
}

// rescan сканирует папки в фоне. Вызывать из потока Fyne.
func (u *ui) rescan() {
	u.run("", nil)
}

// run в фоне выполняет action, если она есть, и сканирует папки. Ошибка action видна
// вместе с ошибками сканирования до следующего запуска. Вызывать из потока Fyne.
func (u *ui) run(progress string, action func() error) {
	u.progress = progress
	u.refresh.Disable()
	u.updateStatus()

	go func() {
		var err error
		if action != nil {
			err = action()
		}

		plugins, errs := scan(u.roots)
		if err != nil && !errors.Is(err, errCanceled) {
			errs = append(errs, err)
		}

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

// update применяет поисковый запрос, формат и сортировку к последнему результату сканирования.
func (u *ui) update() {
	u.shown = filter(u.all, u.search.Text, u.format)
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

// updateStatus показывает ход работы либо её итог: число плагинов и ошибки.
func (u *ui) updateStatus() {
	if u.refresh.Disabled() {
		u.status.SetText(cmp.Or(u.progress, "Сканирование…"))
		u.showProblems(nil)

		return
	}

	u.status.SetText(formatCount(len(u.shown)))
	u.showProblems(u.errs)
}

func (u *ui) showProblems(errs []error) {
	err := errors.Join(errs...)
	if err == nil {
		u.problems.SetText("")
		u.problems.Hide()

		return
	}

	u.problems.SetText(err.Error())
	u.problems.Show()
}

func main() {
	a := app.NewWithID("local.plugin-manager")
	w := a.NewWindow(appName)
	mode := a.Preferences().String(themeKey)
	// До создания виджетов: пока окно не показано, смена темы их не перекрашивает.
	a.Settings().SetTheme(newTheme(mode))

	u := newUI(defaultRoots())
	u.window = w
	u.setTheme(mode)
	w.SetPadded(false)
	w.SetContent(u.content(func() { dragWindow(w) }))
	w.Resize(fyne.NewSize(1180, 700))
	w.Canvas().Focus(u.search)
	a.Lifecycle().SetOnStarted(func() { unifyTitleBar(w) })
	u.rescan()
	w.ShowAndRun()
}

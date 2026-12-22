// Plugin Manager показывает музыкальные плагины, установленные на macOS.
package main

import (
	"errors"
	"fmt"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

var columns = []struct {
	title string
	width float32
	value func(Plugin) string
}{
	{"Название", 260, func(p Plugin) string { return p.Name }},
	{"Производитель", 190, func(p Plugin) string { return p.Vendor }},
	{"Формат", 80, func(p Plugin) string { return p.Format }},
	{"Версия", 110, func(p Plugin) string { return p.Version }},
	{"Путь", 620, func(p Plugin) string { return p.Path }},
}

const pathHint = "Выберите строку, чтобы увидеть полный путь"

// ui хранит состояние окна. Поля меняются только в потоке Fyne.
type ui struct {
	roots []Root

	all, shown []Plugin
	errs       []error

	search  *widget.Entry
	refresh *widget.Button
	table   *widget.Table
	message *widget.Label
	path    *widget.Label // полный путь выбранной строки, его можно выделить
	status  *widget.Label
}

func newUI(roots []Root) *ui {
	u := &ui{
		roots:   roots,
		search:  widget.NewEntry(),
		message: widget.NewLabel(""),
		path:    widget.NewLabel(pathHint),
		status:  widget.NewLabel(""),
	}
	u.search.SetPlaceHolder("Поиск по названию, производителю или формату")
	u.search.OnChanged = func(string) { u.update() }
	u.refresh = widget.NewButtonWithIcon("Обновить", theme.ViewRefreshIcon(), u.rescan)
	u.path.Selectable = true
	u.path.Wrapping = fyne.TextWrapBreak
	u.status.Wrapping = fyne.TextWrapWord

	newCell := func() fyne.CanvasObject {
		label := widget.NewLabel("")
		label.Truncation = fyne.TextTruncateEllipsis
		return label
	}
	u.table = widget.NewTable(
		func() (int, int) { return len(u.shown), len(columns) },
		newCell,
		func(id widget.TableCellID, cell fyne.CanvasObject) {
			text := columns[id.Col].value(u.shown[id.Row])
			if text == "" {
				text = "—"
			}
			cell.(*widget.Label).SetText(text)
		},
	)
	u.table.OnSelected = func(id widget.TableCellID) {
		if id.Row >= 0 && id.Row < len(u.shown) {
			u.path.SetText(u.shown[id.Row].Path)
		}
	}
	u.table.ShowHeaderRow = true
	u.table.CreateHeader = newCell
	u.table.UpdateHeader = func(id widget.TableCellID, cell fyne.CanvasObject) {
		label := cell.(*widget.Label)
		label.TextStyle.Bold = true
		label.SetText(columns[id.Col].title)
	}
	for i, c := range columns {
		u.table.SetColumnWidth(i, c.width)
	}
	return u
}

func (u *ui) content() fyne.CanvasObject {
	return container.NewBorder(
		container.NewBorder(nil, nil, nil, u.refresh, u.search),
		container.NewVBox(u.path, u.status), nil, nil,
		container.NewStack(u.table, container.NewCenter(u.message)),
	)
}

// rescan сканирует папки в фоне. Вызывать из потока Fyne.
func (u *ui) rescan() {
	u.refresh.Disable()
	u.status.SetText("Сканирование…")
	go func() {
		plugins, errs := scan(u.roots)
		fyne.Do(func() {
			u.all, u.errs = plugins, errs
			u.refresh.Enable()
			u.update()
		})
	}()
}

// update применяет поисковый запрос к последнему результату сканирования.
func (u *ui) update() {
	u.shown = filter(u.all, u.search.Text)
	u.table.UnselectAll()
	u.path.SetText(pathHint)
	u.table.Refresh()
	u.table.ScrollToTop()

	scanning := u.refresh.Disabled()
	switch {
	case len(u.all) == 0 && scanning:
		u.message.SetText("") // результата ещё нет
	case len(u.all) == 0:
		u.message.SetText("Плагины не найдены")
	case len(u.shown) == 0:
		u.message.SetText("Ничего не найдено")
	default:
		u.message.SetText("")
	}

	if scanning {
		return // строку состояния обновит завершившееся сканирование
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
	w.SetContent(u.content())
	w.Resize(fyne.NewSize(1100, 700))
	w.Canvas().Focus(u.search)
	u.rescan()
	w.ShowAndRun()
}

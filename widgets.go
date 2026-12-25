package main

import (
	"image/color"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

const (
	cellInset  = 8  // отступ слева в ячейках и заголовках, кроме отступа самой надписи
	badgeWidth = 54 // помещается самое длинное название формата
)

// button — кнопка с названием для программ экранного доступа.
type button struct {
	name string

	widget.Button
}

func newButton(name, text string, icon fyne.Resource, tapped func()) *button {
	b := &button{name: name, Text: text, Icon: icon, OnTapped: tapped}
	b.ExtendBaseWidget(b)

	return b
}

// AccessibilityLabel заменяет имя файла значка, которое Fyne сообщает для кнопок без текста.
func (b *button) AccessibilityLabel() string {
	return b.name
}

// newSwitch ставит кнопки вплотную: выбрана всегда одна из них.
func newSwitch(buttons []*button) fyne.CanvasObject {
	row := container.New(layout.NewCustomPaddedHBoxLayout(1))
	for _, b := range buttons {
		row.Add(b)
	}

	return row
}

// choose выделяет в переключателе только кнопку selected.
func choose(buttons []*button, selected int) {
	for i, b := range buttons {
		b.Importance = widget.MediumImportance
		if i == selected {
			b.Importance = widget.HighImportance
		}

		b.Refresh()
	}
}

// titleBar — шапка окна. За неё окно можно перетащить.
type titleBar struct {
	content fyne.CanvasObject
	onPress func()

	widget.BaseWidget
}

func newTitleBar(content fyne.CanvasObject, onPress func()) *titleBar {
	b := &titleBar{content: content, onPress: onPress}
	b.ExtendBaseWidget(b)

	return b
}

// MouseDown реализует desktop.Mouseable.
func (b *titleBar) MouseDown(e *desktop.MouseEvent) {
	if e.Button == desktop.MouseButtonPrimary {
		b.onPress()
	}
}

// MouseUp реализует desktop.Mouseable.
func (b *titleBar) MouseUp(*desktop.MouseEvent) {}

// CreateRenderer реализует fyne.Widget.
func (b *titleBar) CreateRenderer() fyne.WidgetRenderer {
	bg := canvas.NewRectangle(theme.Color(colorTitleBar))
	box := container.NewStack(bg, b.content)

	return &renderer{
		objects: []fyne.CanvasObject{box},
		min:     box.MinSize,
		layout:  box.Resize,
		refresh: func() { paint(bg, colorTitleBar) },
	}
}

// renderer собирает отрисовку небольшого виджета из функций.
type renderer struct {
	min     func() fyne.Size
	layout  func(fyne.Size)
	refresh func()
	objects []fyne.CanvasObject
}

func (r *renderer) Destroy()                     {}
func (r *renderer) Layout(size fyne.Size)        { r.layout(size) }
func (r *renderer) MinSize() fyne.Size           { return r.min() }
func (r *renderer) Objects() []fyne.CanvasObject { return r.objects }
func (r *renderer) Refresh()                     { r.refresh() }

func paint(r *canvas.Rectangle, name fyne.ThemeColorName) {
	r.FillColor = theme.Color(name)
	r.Refresh()
}

func newRect() *canvas.Rectangle {
	return canvas.NewRectangle(color.Transparent)
}

// cell — ячейка таблицы. Выделение рисуют сами ячейки: таблица умеет выделять
// только одну. Методов нажатия здесь быть не должно, см. pluginTable.
type cell struct {
	label           *widget.Label
	badgeText       *canvas.Text
	bg, line, badge *canvas.Rectangle
	mark            *widget.Icon
	check           fyne.Resource // галочка, nil — в ячейке её нет

	widget.BaseWidget

	selected, hover, tag bool // tag — показать значение плашкой
}

func newCell() fyne.CanvasObject {
	c := &cell{
		label: widget.NewLabel(""), badgeText: canvas.NewText("", color.Transparent),
		bg: newRect(), line: newRect(), badge: newRect(), mark: widget.NewIcon(nil),
	}
	c.label.Truncation = fyne.TextTruncateEllipsis
	c.badgeText.Alignment = fyne.TextAlignCenter
	c.badge.CornerRadius = 5
	c.ExtendBaseWidget(c)

	return c
}

// CreateRenderer реализует fyne.Widget.
func (c *cell) CreateRenderer() fyne.WidgetRenderer {
	r := &renderer{
		objects: []fyne.CanvasObject{c.bg, c.line, c.badge, c.badgeText, c.label, c.mark},
		min:     c.label.MinSize, layout: c.arrange, refresh: c.repaint,
	}
	c.repaint()

	return r
}

func (c *cell) arrange(size fyne.Size) {
	// Фон и линия закрывают промежуток до соседних ячеек. Сам промежуток нужен:
	// по нему таблица узнаёт границу колонки, за которую меняют ширину.
	gap := theme.Padding()
	c.bg.Resize(size.AddWidthHeight(gap, gap))
	c.line.Move(fyne.NewPos(0, size.Height+gap-1))
	c.line.Resize(fyne.NewSize(size.Width+gap, 1))

	c.label.Move(fyne.NewPos(cellInset, 0))
	c.label.Resize(size.SubtractWidthHeight(cellInset, 0))

	badge := fyne.NewSize(badgeWidth, size.Height-10)
	c.badge.Move(fyne.NewPos(cellInset, 6))
	c.badge.Resize(badge)
	c.badgeText.Move(c.badge.Position())
	c.badgeText.Resize(badge)

	// Там же, где значок кнопки в заголовке.
	icon := theme.IconInlineSize()
	c.mark.Move(fyne.NewPos(cellInset+theme.InnerPadding(), (size.Height-icon)/2))
	c.mark.Resize(fyne.NewSquareSize(icon))
}

func (c *cell) repaint() {
	bg, badge := theme.ColorNameBackground, colorBadge

	switch {
	case c.selected:
		bg, badge = colorRowSelected, colorBadgeSelected
	case c.hover:
		bg = colorRowHover
	}

	paint(c.bg, bg)
	paint(c.line, theme.ColorNameSeparator)
	paint(c.badge, badge)

	c.badge.Hidden, c.badgeText.Hidden, c.label.Hidden = !c.tag, !c.tag, c.tag
	c.badgeText.Text = c.label.Text
	c.badgeText.TextSize = theme.TextSize()
	c.badgeText.Color = theme.Color(colorBadgeText)
	c.badgeText.Refresh()
	c.label.Refresh()
	c.mark.Hidden = c.check == nil
	c.mark.SetResource(c.check)
}

// header — заголовок колонки, по нажатию сортирует таблицу.
type header struct {
	button   *button
	bg, line *canvas.Rectangle

	widget.BaseWidget
}

func newHeader() fyne.CanvasObject {
	h := &header{button: newButton("", "", nil, nil), bg: newRect(), line: newRect()}
	h.button.Alignment = widget.ButtonAlignLeading
	h.button.IconPlacement = widget.ButtonIconTrailingText
	h.button.Importance = widget.LowImportance
	h.ExtendBaseWidget(h)

	return h
}

// Cursor убирает курсор изменения ширины: таблица не узнаёт, что указатель
// перешёл с границы колонки на кнопку.
func (h *header) Cursor() desktop.Cursor {
	return desktop.DefaultCursor
}

// Tapped принимает нажатия на отступ слева от кнопки.
func (h *header) Tapped(*fyne.PointEvent) {
	h.button.OnTapped()
}

// CreateRenderer реализует fyne.Widget.
func (h *header) CreateRenderer() fyne.WidgetRenderer {
	r := &renderer{
		objects: []fyne.CanvasObject{h.bg, h.line, h.button},
		min:     func() fyne.Size { return h.button.MinSize().AddWidthHeight(cellInset, 0) },
		layout: func(size fyne.Size) {
			gap := theme.Padding()
			h.bg.Resize(size.AddWidthHeight(gap, 0))
			h.line.Move(fyne.NewPos(size.Width+gap/2, 0))
			h.line.Resize(fyne.NewSize(1, size.Height))
			h.button.Move(fyne.NewPos(cellInset, 0))
			h.button.Resize(size.SubtractWidthHeight(cellInset, 0))
		},
		refresh: func() {
			paint(h.bg, theme.ColorNameHeaderBackground)
			paint(h.line, theme.ColorNameSeparator)
			h.button.Refresh()
		},
	}
	r.refresh()

	return r
}

// pluginTable — таблица, которая сообщает о нажатиях, пробеле и строке под указателем.
// Ячейкам методы нажатия добавлять нельзя: они перехватят и левый клик, и строки
// перестанут выделяться.
type pluginTable struct {
	onTapped    func(*fyne.PointEvent)
	onSpace     func()
	onSecondary func(*fyne.PointEvent)
	onHover     func(row int) // -1 — указатель вне строк
	widths      []float32     // текущие ширины колонок: сама таблица их не сообщает

	widget.Table
}

// Tapped реализует fyne.Tappable.
func (t *pluginTable) Tapped(e *fyne.PointEvent) {
	t.onTapped(e)
}

// TypedKey реализует fyne.Focusable. Пробел сначала выделяет текущую строку.
func (t *pluginTable) TypedKey(e *fyne.KeyEvent) {
	t.Table.TypedKey(e)

	if e.Name == fyne.KeySpace {
		t.onSpace()
	}
}

// TappedSecondary реализует fyne.SecondaryTappable.
func (t *pluginTable) TappedSecondary(e *fyne.PointEvent) {
	t.onSecondary(e)
}

// MouseMoved реализует desktop.Hoverable. Об уходе со строк на заголовок
// или пустое место таблица сама не сообщает.
func (t *pluginTable) MouseMoved(e *desktop.MouseEvent) {
	t.Table.MouseMoved(e)

	head := newHeader().MinSize().Height
	row := max(head, newCell().MinSize().Height) + theme.Padding()
	rows, _ := t.Length()

	// Пустое место под строками бывает, только пока таблица не прокручивается.
	if y := e.Position.Y; y < head || y >= head+row*float32(rows) {
		t.onHover(-1)
	}
}

// MouseOut реализует desktop.Hoverable.
func (t *pluginTable) MouseOut() {
	t.Table.MouseOut()
	t.onHover(-1)
}

// FocusLost реализует fyne.Focusable.
func (t *pluginTable) FocusLost() {
	t.Table.FocusLost()
	t.onHover(-1)
}

// Resize отдаёт последней колонке ширину, оставшуюся после других. При прежней
// ширине таблицы колонка не меняется: её могли изменить мышью.
func (t *pluginTable) Resize(size fyne.Size) {
	if size.Width != t.Size().Width {
		last := len(columns) - 1

		rest := size.Width
		for _, width := range t.widths[:last] {
			rest -= width + theme.Padding()
		}

		t.SetColumnWidth(last, max(columns[last].width, rest))
	}

	t.Table.Resize(size)
}

// pathLayout ставит кнопку копирования сразу за путём, а длинный путь переносит.
// Объекты: путь, кнопка.
type pathLayout struct{}

// MinSize реализует fyne.Layout.
func (pathLayout) MinSize(objects []fyne.CanvasObject) fyne.Size {
	path, button := objects[0].MinSize(), objects[1].MinSize()

	return fyne.NewSize(path.Width+button.Width, max(path.Height, button.Height))
}

// Layout реализует fyne.Layout.
func (pathLayout) Layout(objects []fyne.CanvasObject, size fyne.Size) {
	width := size.Width - objects[1].MinSize().Width

	if label, ok := objects[0].(*widget.Label); ok {
		text := fyne.MeasureText(label.Text, theme.TextSize(), label.TextStyle)
		width = min(width, text.Width+2*theme.InnerPadding()+1) // +1 — запас на округление
	}

	objects[0].Resize(fyne.NewSize(width, size.Height))
	objects[1].Move(fyne.NewPos(width, 0))
	objects[1].Resize(objects[1].MinSize())
}

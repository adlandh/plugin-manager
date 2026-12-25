package main

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/synctest"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
	"howett.net/plist"
)

// checkX — середина галочки в строке и в заголовке таблицы, которая начинается в углу окна.
const checkX = 26

// newMarksWindow показывает таблицу в углу окна.
func newMarksWindow(t *testing.T, u *ui) fyne.Window {
	t.Helper()
	w := test.NewTempWindow(t, u.table)
	w.SetPadded(false)
	w.Resize(fyne.NewSize(1400, 500))
	u.window = w
	return w
}

// marks возвращает названия отмеченных строк, видимых в таблице.
func marks(u *ui) string {
	var list []string
	for row, p := range u.shown {
		c := &cell{label: widget.NewLabel("")}
		u.table.UpdateCell(widget.TableCellID{Row: row, Col: colCheck}, c)
		if c.check == iconChecked {
			list = append(list, p.Name)
		}
	}
	return strings.Join(list, " ")
}

func press(u *ui, key fyne.KeyName) {
	u.table.TypedKey(&fyne.KeyEvent{Name: key})
}

func TestMark(t *testing.T) {
	newTestApp(t)
	u := newUI(nil)
	w := newMarksWindow(t, u)
	u.all = []Plugin{
		{Name: "Alpha", Format: "AU", Path: "/a.component"}, {Name: "Beta", Format: "VST3", Path: "/b.vst3"},
		{Name: "Gamma", Format: "AU", Path: "/g.component"}, {Name: "Omega", Format: "AU", Path: "/g.component"},
	}
	u.update()

	check := func(step, want string, selected int) {
		t.Helper()
		if got := marks(u); got != want || u.selected != selected {
			t.Errorf("%s: отмечены %q, выделена строка %d; want %q, %d", step, got, u.selected, want, selected)
		}
	}
	tap := func(x float32, row int) { test.TapCanvas(w.Canvas(), fyne.NewPos(x, rowY(row))) }

	for row, want := range []bool{true, false, true, true} {
		c := &cell{label: widget.NewLabel("")}
		u.table.UpdateCell(widget.TableCellID{Row: row, Col: colCheck}, c)
		if (c.check != nil) != want || c.label.Text != "" {
			t.Errorf("строка %d: галочка есть = %v, текст %q; want %v", row, c.check != nil, c.label.Text, want)
		}
	}

	tap(checkX, 0)
	check("нажатие на галочку", "Alpha", 0)
	tap(checkX, 0)
	check("второе нажатие", "", 0)
	tap(checkX, 0)
	check("третье нажатие", "Alpha", 0)
	tap(checkX, 1)
	check("первая ячейка VST3", "Alpha", 1)
	tap(200, 2)
	check("нажатие на название", "Alpha", 2)
	tap(columns[colCheck].width+theme.Padding()/2, 0)
	check("промежуток между ячейками", "Alpha", 2)
	tap(checkX, 3)
	check("два плагина в одном файле", "Alpha Gamma Omega", 3)

	// Правый клик не меняет отметку и не мешает следующему нажатию.
	test.TapSecondaryAt(u.table, fyne.NewPos(checkX, rowY(0)))
	top := w.Canvas().Overlays().Top()
	if top == nil {
		t.Fatal("меню не открыто")
	}
	w.Canvas().Overlays().Remove(top)
	check("правый клик", "Alpha Gamma Omega", 0)
	tap(checkX, 0)
	check("нажатие после правого клика", "Gamma Omega", 0)

	press(u, fyne.KeySpace)
	check("пробел", "Alpha Gamma Omega", 0)
	press(u, fyne.KeySpace)
	check("второй пробел", "Gamma Omega", 0)
	press(u, fyne.KeyDown)
	press(u, fyne.KeySpace)
	check("пробел на VST3", "Gamma Omega", 1)
}

func TestMarkAll(t *testing.T) {
	newTestApp(t)
	u := newUI(nil)
	w := newMarksWindow(t, u)
	u.all = []Plugin{
		{Name: "Alpha", Format: "AU", Path: "/a"}, {Name: "Alpine", Format: "AU", Path: "/i", Size: "5"},
		{Name: "Alpine", Format: "VST3", Path: "/v"}, {Name: "Beta", Format: "AU", Path: "/b"},
	}
	u.sort(6) // по размеру
	order := names(u.shown)

	check := func(step string, icon fyne.Resource, want string) {
		t.Helper()
		h, _ := newHeader().(*header)
		u.table.UpdateHeader(widget.TableCellID{Row: -1, Col: colCheck}, h)
		if h.button.Hidden != (icon == nil) || icon != nil && h.button.Icon != icon {
			t.Errorf("%s: галочка в заголовке скрыта = %v, значок %v", step, h.button.Hidden, h.button.Icon)
		}
		if got := slices.Sorted(maps.Keys(u.checked)); strings.Join(got, " ") != want {
			t.Errorf("%s: отмечены %q, want %q", step, got, want)
		}
	}
	tapAll := func() { test.TapCanvas(w.Canvas(), fyne.NewPos(checkX, 15)) }

	check("запуск", iconUnchecked, "")
	tapAll()
	check("отмечены все", iconChecked, "/a /b /i")
	if names(u.shown) != order || u.sortCol != 6 || u.sortDesc {
		t.Errorf("порядок изменился: %q, колонка %d", names(u.shown), u.sortCol)
	}
	u.search.SetText("alp")
	tapAll()
	check("сняты показанные", iconUnchecked, "/b")
	u.search.SetText("")
	check("отмечена часть", iconPartial, "/b")
	tapAll()
	check("отмечены остальные", iconChecked, "/a /b /i")
	u.setFormat("VST3")
	check("нет ни одного AU", nil, "/a /b /i")
	tapAll()
	check("нажатие без галочки", nil, "/a /b /i")

	// Второй плагин файла скрыт поиском, но отмечается вместе с показанным.
	u.checked = map[string]bool{}
	u.all = []Plugin{{Name: "FX", Format: "AU", Path: "/g"}, {Name: "MFX", Format: "AU", Path: "/g"}}
	u.setFormat("")
	u.search.SetText("mfx")
	tapAll()
	check("файл показан частично", iconChecked, "/g")
	if got := len(u.markedPlugins(false)); got != 2 {
		t.Errorf("отмечено плагинов: %d, want 2", got)
	}
}

// Поиск, фильтр и сортировка отметок не меняют, сканирование убирает только исчезнувшие.
func TestMarksKept(t *testing.T) {
	newTestApp(t)
	dir, err := filepath.EvalSymlinks(t.TempDir()) // scan тоже раскрывает ссылки
	if err != nil {
		t.Fatal(err)
	}
	path := func(name string) string { return filepath.Join(dir, name) }
	for _, name := range []string{"Alpha", "Beta", "Gamma", "Taken"} {
		makeBundle(t, path(name+".component"), nil)
	}
	makeBundle(t, path("Taken.component.disabled"), nil)
	u := newUI([]Root{{dir, "AU", ".component"}})

	check := func(step string, want ...string) {
		t.Helper()
		for i := range want {
			want[i] = path(want[i])
		}
		if got := slices.Sorted(maps.Keys(u.checked)); !slices.Equal(got, want) {
			t.Errorf("%s: отмечены %q, want %q", step, got, want)
		}
	}

	synctest.Test(t, func(t *testing.T) {
		u.rescan()
		synctest.Wait()
		for _, query := range []string{"alpha", "beta", "gamma"} {
			u.search.SetText(query)
			u.toggleMark(0)
		}
		u.search.SetText("")
		u.checked[path("Taken.component")] = true
		u.setFormat("VST3")
		u.setFormat("")
		u.sort(colName)
		if got := marks(u); got != "Taken Gamma Beta Alpha" {
			t.Errorf("после поиска, фильтра и сортировки отмечены %q", got)
		}

		if err := os.Rename(path("Beta.component"), path("Beta.component.disabled")); err != nil {
			t.Fatal(err)
		}
		if err := os.RemoveAll(path("Gamma.component")); err != nil {
			t.Fatal(err)
		}
		u.rescan()
		synctest.Wait()
		check("переименован и удалён", "Alpha.component", "Beta.component.disabled", "Taken.component")

		u.toggle([]Plugin{{Path: path("Alpha.component")}, {Path: path("Taken.component")}})
		synctest.Wait()
		check("одно имя занято", "Alpha.component.disabled", "Beta.component.disabled", "Taken.component")

		// Выключенная копия лежала рядом и раньше: это другой файл, отметка на него не переходит.
		if err := os.RemoveAll(path("Taken.component")); err != nil {
			t.Fatal(err)
		}
		u.rescan()
		synctest.Wait()
		check("удалена одна из двух копий", "Alpha.component.disabled", "Beta.component.disabled")
	})
}

// Панель под таблицей: числа, доступность кнопок и снятие выбора.
func TestMarksPanel(t *testing.T) {
	newTestApp(t)
	u := newUI(nil)
	w := test.NewTempWindow(t, u.content(func() {}))
	w.Resize(fyne.NewSize(1230, 500))
	u.all = []Plugin{
		{Name: "Alpha", Format: "AU", Path: "/a"}, {Name: "Alpine", Format: "AU", Path: "/i"},
		{Name: "Beta", Format: "AU", Path: "/b", Disabled: true}, {Name: "Gamma", Format: "AU", Path: "/g"},
	}
	u.update()

	check := func(step, text, disable, enable string) {
		t.Helper()
		if u.marks.Visible() != (text != "") {
			t.Errorf("%s: панель видна = %v", step, u.marks.Visible())
		}
		if text == "" {
			return
		}
		if u.marked.Text != text {
			t.Errorf("%s: %q, want %q", step, u.marked.Text, text)
		}
		for want, b := range map[string]*widget.Button{disable: u.disable, enable: u.enable} {
			if b.Visible() != (want != "") || want != "" && b.Text != want {
				t.Errorf("%s: кнопка %q видна = %v, want %q", step, b.Text, b.Visible(), want)
			}
		}
	}

	check("запуск", "", "", "")
	u.toggleShown()
	check("смешанный набор", "Отмечено: 4", "Выключить 3", "Включить 1")
	u.search.SetText("alp")
	u.table.Select(widget.TableCellID{Row: 1, Col: colName})
	check("часть скрыта", "Отмечено: 4, не видно в списке: 2", "Выключить 3", "Включить 1")
	if u.path.Text != "/i" || !u.path.Visible() {
		t.Errorf("путь выделенной строки %q, виден = %v", u.path.Text, u.path.Visible())
	}

	u.refresh.Disable()
	u.updateStatus()
	if !u.disable.Disabled() || !u.enable.Disabled() {
		t.Error("кнопки доступны во время работы")
	}
	u.refresh.Enable()
	u.updateStatus()
	if u.disable.Disabled() || u.enable.Disabled() {
		t.Error("кнопки недоступны после работы")
	}

	u.toggleShown()
	check("только выключенный и скрытый", "Отмечено: 2, не видно в списке: 2", "Выключить 1", "Включить 1")
	for _, o := range test.LaidOutObjects(u.marks) {
		if b, ok := o.(*widget.Button); ok && b.Text == "Снять выбор" {
			test.Tap(b)
		}
	}
	check("снятие выбора", "", "", "")
	if len(u.checked) != 0 {
		t.Errorf("отмечены %v", u.checked)
	}
}

// Вопрос о большой группе помещается в окно и называет все плагины.
func TestConfirmGroup(t *testing.T) {
	newTestApp(t)
	u := newUI(nil)
	u.window = test.NewTempWindow(t, u.content(func() {}))
	u.window.Resize(fyne.NewSize(1230, 700))
	var plugins []Plugin
	for i := range 100 {
		plugins = append(plugins, Plugin{Name: fmt.Sprintf("Plugin %02d", i), Format: "AU", Path: fmt.Sprint("/", i)})
	}
	u.confirmDisable(plugins)

	top := u.window.Canvas().Overlays().Top()
	if top == nil {
		t.Fatal("вопроса нет")
	}
	if !hasLabel(top, "Выключить 100 плагинов?") {
		t.Error("в вопросе нет числа плагинов")
	}
	if !hasLabel(top, "Plugin 00\n") || !hasLabel(top, "\nPlugin 99") {
		t.Error("в вопросе названы не все плагины")
	}
	for _, o := range test.LaidOutObjects(top) {
		switch o := o.(type) {
		case *widget.PopUp:
			if size := o.Content.Size(); size.Height > 600 || size.Width > 1000 {
				t.Errorf("вопрос не помещается в окно: %v", size)
			}
		case *container.Scroll:
			if o.Size().Height < 200 || o.Content.Size().Height <= o.Size().Height {
				t.Errorf("список высотой %v не прокручивается: %v", o.Content.Size(), o.Size())
			}
		}
	}
}

func hasLabel(top fyne.CanvasObject, text string) bool {
	return slices.ContainsFunc(test.LaidOutObjects(top), func(o fyne.CanvasObject) bool {
		label, ok := o.(*widget.Label)
		return ok && strings.Contains(label.Text, text)
	})
}

// Весь путь: отметки из двух запросов, выключение и включение группы, меню.
func TestToggleGroup(t *testing.T) {
	newTestApp(t)
	dir := t.TempDir()
	makeBundle(t, filepath.Join(dir, "Multi.component"), encode(t, plist.XMLFormat, map[string]any{
		"AudioComponents": []any{map[string]any{"name": "V: One"}, map[string]any{"name": "V: Two"}}}))
	for _, name := range []string{"Alpha.component", "Beta.component", "Old.component.disabled"} {
		makeBundle(t, filepath.Join(dir, name), nil)
	}
	u := newUI([]Root{{dir, "AU", ".component"}})
	w := newMarksWindow(t, u)
	overlays := w.Canvas().Overlays()

	menu := func(row int, want ...string) {
		t.Helper()
		test.TapSecondaryAt(u.table, fyne.NewPos(200, rowY(row)))
		var got []string
		for _, label := range []string{
			"Открыть в Finder", "Скопировать путь к папке", "Выключить", "Включить",
			"Выключить 3 плагина", "Включить 1 плагин", "Включить 4 плагина",
		} {
			if overlayItem(w, label) != nil {
				got = append(got, label)
			}
		}
		want = append([]string{"Открыть в Finder", "Скопировать путь к папке"}, want...)
		if !slices.Equal(got, want) {
			t.Errorf("меню %q, want %q", got, want)
		}
		if top := overlays.Top(); top != nil {
			overlays.Remove(top)
		}
	}
	tap := func(label string) {
		t.Helper()
		item := overlayItem(w, label)
		if item == nil {
			t.Fatalf("нет пункта или кнопки «%s»", label)
		}
		test.Tap(item)
		synctest.Wait()
	}

	synctest.Test(t, func(t *testing.T) {
		u.rescan()
		synctest.Wait() // строки: Alpha, Beta, Old, One, Two
		before := snapshot(t, dir)

		u.toggleMark(3)
		menu(3, "Выключить") // отмечен один файл
		u.search.SetText("alpha")
		u.toggleMark(0)
		u.search.SetText("old")
		u.toggleMark(0)
		u.search.SetText("")
		menu(1, "Выключить") // строка не отмечена
		menu(0, "Выключить 3 плагина", "Включить 1 плагин")

		u.search.SetText("alpha") // остальные отмеченные скрыты
		test.Tap(u.disable)
		top := overlays.Top()
		if !hasLabel(top, "Alpha\nOne\nTwo") || hasLabel(top, "Old") || hasLabel(top, "Beta") {
			t.Error("в вопросе названы не те плагины")
		}
		tap("Отмена")
		if got := snapshot(t, dir); !maps.Equal(got, before) || len(u.checked) != 3 {
			t.Errorf("после отказа отмечены %v, файлы %v", u.checked, got)
		}

		test.Tap(u.disable)
		tap("Выключить")
		if got := scanStates(u); got != "Alpha Выключен, Beta Включён, Old Выключен, One Выключен, Two Выключен" {
			t.Errorf("после выключения: %s", got)
		}
		if u.search.Text != "alpha" || u.disable.Visible() || u.enable.Text != "Включить 4" {
			t.Errorf("запрос %q, «%s» видна = %v, «%s»", u.search.Text, u.disable.Text, u.disable.Visible(), u.enable.Text)
		}
		if u.progress != "Переключение плагинов…" {
			t.Errorf("progress = %q", u.progress)
		}

		// Старый плагин остаётся выключенным, остальные возвращаются без вопроса.
		u.search.SetText("old")
		u.toggleMark(0)
		test.Tap(u.enable)
		if overlays.Top() != nil {
			t.Error("включение задаёт вопрос")
		}
		synctest.Wait()
		if got := snapshot(t, dir); !maps.Equal(got, before) || len(u.checked) != 2 {
			t.Errorf("после включения отмечены %v, файлы %v\nwant %v", u.checked, got, before)
		}
	})
}

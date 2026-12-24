package main

import (
	"errors"
	"maps"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"
	"howett.net/plist"
)

// Работа в фоне видна под таблицей и не сбрасывает поиск, фильтр и сортировку.
func TestRun(t *testing.T) {
	newTestApp(t)
	dir := t.TempDir()
	for _, name := range []string{"Alpha", "Alpine", "Beta"} {
		makeBundle(t, filepath.Join(dir, name+".vst3"), nil)
	}
	u := newUI([]Root{{dir, "VST3", ".vst3"}})

	check := func(step, status, problem string) {
		t.Helper()
		if u.status.Text != status || u.problems.Text != problem || u.problems.Visible() != (problem != "") {
			t.Errorf("%s: status = %q, ошибка %q; want %q, %q", step, u.status.Text, u.problems.Text, status, problem)
		}
	}

	// Тестовый драйвер выполняет fyne.Do в той же горутине, поэтому окно можно читать,
	// только пока фоновая работа ждёт или закончена.
	synctest.Test(t, func(t *testing.T) {
		u.rescan()
		synctest.Wait()
		check("после сканирования", "3 плагина", "")

		u.search.SetText("alp")
		u.setFormat("VST3")
		u.sort(0)

		result := make(chan error)
		u.run("Переключение плагина…", func() error { return <-result })
		synctest.Wait()
		u.update() // поиск во время работы не меняет строку состояния
		check("переключение", "Переключение плагина…", "")
		if !u.refresh.Disabled() {
			t.Error("«Обновить» доступна во время переключения")
		}

		result <- errors.New("имя занято")
		synctest.Wait()
		check("ошибка", "2 плагина", "имя занято")
		if names(u.shown) != "Alpine Alpha" || u.search.Text != "alp" || u.format != "VST3" || u.refresh.Disabled() {
			t.Errorf("строки %q, запрос %q, формат %q, «Обновить» недоступна = %v",
				names(u.shown), u.search.Text, u.format, u.refresh.Disabled())
		}
		u.update()
		check("поиск после ошибки", "2 плагина", "имя занято")

		u.rescan()
		synctest.Wait()
		check("после нового сканирования", "2 плагина", "")
		if u.progress != "" {
			t.Errorf("при сканировании показан прошлый ход: %q", u.progress)
		}

		u.run("Переключение плагина…", func() error { return errCanceled })
		synctest.Wait()
		check("отмена", "2 плагина", "")
	})
}

func TestToggleFromMenu(t *testing.T) {
	newTestApp(t)
	au, vst3 := t.TempDir(), t.TempDir()
	makeBundle(t, filepath.Join(au, "Multi.component"), encode(t, plist.XMLFormat, map[string]any{
		"AudioComponents": []any{map[string]any{"name": "V: One"}, map[string]any{"name": "V: Two"}}}))
	makeBundle(t, filepath.Join(au, "Solo.component"), nil)
	makeBundle(t, filepath.Join(vst3, "Zeta.vst3"), nil)

	u := newUI([]Root{{au, "AU", ".component"}, {vst3, "VST3", ".vst3"}})
	w := test.NewTempWindow(t, u.table)
	w.SetPadded(false)
	w.Resize(fyne.NewSize(1400, 600))
	u.window = w

	// open открывает меню строки, tap нажимает пункт меню или кнопку вопроса.
	open := func(row int) {
		overlays := w.Canvas().Overlays()
		for top := overlays.Top(); top != nil; top = overlays.Top() {
			overlays.Remove(top)
		}
		test.TapSecondaryAt(u.table, fyne.NewPos(20, rowY(row)))
	}
	items := func(t *testing.T, step string, disable, enable bool) {
		t.Helper()
		if overlayItem(w, "Открыть в Finder") == nil {
			t.Fatalf("%s: меню не открыто", step)
		}
		if got := overlayItem(w, "Выключить") != nil; got != disable {
			t.Errorf("%s: пункт «Выключить» есть = %v, want %v", step, got, disable)
		}
		if got := overlayItem(w, "Включить") != nil; got != enable {
			t.Errorf("%s: пункт «Включить» есть = %v, want %v", step, got, enable)
		}
	}
	tap := func(t *testing.T, label string) {
		t.Helper()
		item := overlayItem(w, label)
		if item == nil {
			t.Fatalf("нет пункта или кнопки «%s»", label)
		}
		test.Tap(item)
	}
	question := func() string {
		if top := w.Canvas().Overlays().Top(); top != nil {
			for _, o := range test.LaidOutObjects(top) {
				if label, ok := o.(*widget.Label); ok && strings.Contains(label.Text, "GarageBand") {
					return label.Text
				}
			}
		}
		return ""
	}
	states := func() string {
		var all []string
		for _, p := range u.shown {
			all = append(all, p.Name+" "+state(p))
		}
		return strings.Join(all, ", ")
	}

	synctest.Test(t, func(t *testing.T) {
		u.rescan()
		synctest.Wait()
		before := snapshot(t, au)
		const enabled = "One Включён, Solo Включён, Two Включён, Zeta Включён"
		const disabled = "One Выключен, Solo Включён, Two Выключен, Zeta Включён"

		open(3)
		items(t, "VST3", false, false)
		open(0)
		items(t, "включённый AU", true, false)

		// Отказ ничего не меняет.
		tap(t, "Выключить")
		if text := question(); !strings.Contains(text, "«One», «Two»") || strings.Contains(text, "Solo") {
			t.Errorf("вопрос %q, want оба плагина файла и только их", text)
		}
		tap(t, "Отмена")
		synctest.Wait()
		if got := snapshot(t, au); !maps.Equal(got, before) || u.refresh.Disabled() || question() != "" {
			t.Errorf("после отказа файлы %v, работа идёт = %v, вопрос %q", got, u.refresh.Disabled(), question())
		}

		open(1)
		tap(t, "Выключить")
		if text := question(); !strings.HasPrefix(text, "«Solo» исчезнет") {
			t.Errorf("вопрос %q, want только Solo", text)
		}
		tap(t, "Отмена")

		// Список обновился, пока меню открыто: пункт относится к прежнему плагину.
		open(0)
		all := u.all
		u.all = []Plugin{{Name: "Omega", Format: "AU", Path: "/other/Omega.component"}}
		u.update()
		tap(t, "Выключить")
		tap(t, "Выключить") // кнопка вопроса
		synctest.Wait()
		if u.progress != "Переключение плагина…" {
			t.Errorf("progress = %q", u.progress)
		}
		if got := states(); got != disabled || len(u.all) != len(all) {
			t.Errorf("после выключения %q, want %q", got, disabled)
		}
		if u.shown[0].Path != filepath.Join(filepath.Dir(all[0].Path), "Multi.component.disabled") {
			t.Errorf("путь %q", u.shown[0].Path)
		}

		// Во время работы пункт недоступен, а уже открытый вопрос ничего не запускает.
		open(1)
		tap(t, "Выключить")
		u.refresh.Disable()
		tap(t, "Выключить")
		open(0)
		items(t, "во время работы", false, true)
		tap(t, "Включить")
		synctest.Wait()
		if got := scanStates(u); got != disabled {
			t.Errorf("во время работы плагин переключён: %q", got)
		}
		u.refresh.Enable()

		// Включение идёт без вопроса.
		open(0)
		items(t, "выключенный AU", false, true)
		tap(t, "Включить")
		if question() != "" {
			t.Error("включение задаёт вопрос")
		}
		synctest.Wait()
		if got := states(); got != enabled {
			t.Errorf("после включения %q, want %q", got, enabled)
		}
		if got := snapshot(t, au); !maps.Equal(got, before) {
			t.Errorf("после включения файлы %v\nwant %v", got, before)
		}
	})
}

// Одноимённые Audio Units из одного файла тоже названы: выключатся все.
func TestConfirmDisableSameNames(t *testing.T) {
	newTestApp(t)
	u := newUI(nil)
	u.window = test.NewTempWindow(t, u.table)

	for _, vendor := range []string{"Vendor A", "Vendor B"} {
		p := Plugin{Name: "Synth", Vendor: "Vendor A", Format: "AU", Path: "/a/Synth.component"}
		other := p
		other.Vendor = vendor
		u.all = []Plugin{p, other, {Name: "Solo", Format: "AU", Path: "/a/Solo.component"}}
		u.confirmDisable(p)

		var text string
		for _, o := range test.LaidOutObjects(u.window.Canvas().Overlays().Top()) {
			if label, ok := o.(*widget.Label); ok {
				text += label.Text
			}
		}
		if !strings.Contains(text, "несколько плагинов: «Synth», «Synth».") {
			t.Errorf("второй производитель %s: вопрос %q, want оба плагина", vendor, text)
		}
	}
}

// scanStates возвращает состояния плагинов на диске.
func scanStates(u *ui) string {
	plugins, _ := scan(u.roots)
	var all []string
	for _, p := range plugins {
		all = append(all, p.Name+" "+state(p))
	}
	return strings.Join(all, ", ")
}

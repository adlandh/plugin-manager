package main

import (
	"errors"
	"strings"
	"testing"

	"fyne.io/fyne/v2/test"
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

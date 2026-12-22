package main

import (
	"errors"
	"strings"
	"testing"

	"fyne.io/fyne/v2/test"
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

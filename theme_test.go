package main

import (
	"image/color"
	"math"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/theme"
)

// Контраст текста по WCAG не ниже 4,5:1 на любом фоне, на котором он бывает.
func TestContrast(t *testing.T) {
	luminance := func(c color.Color) float64 {
		channel := func(v uint32) float64 {
			x := float64(v) / 0xffff
			if x <= 0.04045 {
				return x / 12.92
			}
			return math.Pow((x+0.055)/1.055, 2.4)
		}
		r, g, b, _ := c.RGBA()
		return 0.2126*channel(r) + 0.7152*channel(g) + 0.0722*channel(b)
	}
	backgrounds := map[fyne.ThemeColorName][]fyne.ThemeColorName{
		theme.ColorNameForeground: {
			theme.ColorNameBackground, theme.ColorNameButton, theme.ColorNameInputBackground,
			theme.ColorNameHeaderBackground, colorTitleBar, colorRowSelected, colorRowHover,
		},
		theme.ColorNameForegroundOnPrimary: {theme.ColorNamePrimary},
		theme.ColorNamePlaceHolder:         {theme.ColorNameInputBackground},
		colorBadgeText:                     {colorBadge, colorBadgeSelected},
	}

	// Для значков достаточно 3:1.
	marks := map[fyne.ThemeColorName][]fyne.ThemeColorName{}
	for _, mark := range []fyne.ThemeColorName{theme.ColorNamePlaceHolder, colorLogo} {
		marks[mark] = []fyne.ThemeColorName{
			theme.ColorNameBackground, theme.ColorNameHeaderBackground, colorRowSelected, colorRowHover,
		}
	}

	for _, mode := range []string{themeLight, themeDark} {
		th := newTheme(mode)
		check := func(pairs map[fyne.ThemeColorName][]fyne.ThemeColorName, least float64) {
			for fg, list := range pairs {
				for _, bg := range list {
					a, b := luminance(th.Color(fg, 0)), luminance(th.Color(bg, 0))
					if ratio := (max(a, b) + 0.05) / (min(a, b) + 0.05); ratio < least {
						t.Errorf("%s: %s на %s — контраст %.2f, want %.1f", mode, fg, bg, ratio, least)
					}
				}
			}
		}
		check(backgrounds, 4.5)
		check(marks, 3)
	}
}

// Значок, который Fyne не смог перекрасить, получился бы пустым.
func TestIcons(t *testing.T) {
	a := test.NewTempApp(t)
	for _, mode := range []string{themeLight, themeDark} {
		a.Settings().SetTheme(newTheme(mode))
		for _, icon := range []fyne.Resource{iconSun, iconMoon, iconPlug, iconUnchecked} {
			c := test.NewTempWindow(t, canvas.NewImageFromResource(icon))
			c.SetPadded(false)
			c.Resize(fyne.NewSize(48, 48))
			img := c.Canvas().Capture()

			painted := 0
			for y := range img.Bounds().Dy() {
				for x := range img.Bounds().Dx() {
					if img.At(x, y) != img.At(0, 0) {
						painted++
					}
				}
			}
			// Контур занимает часть квадрата: ни пустой, ни залитый целиком не годится.
			if total := img.Bounds().Dx() * img.Bounds().Dy(); painted < total/20 || painted > total/2 {
				t.Errorf("%s, %s: закрашено %d из %d", icon.Name(), mode, painted, total)
			}
		}
	}
}

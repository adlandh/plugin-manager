package main

import (
	"image/color"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/theme"
)

// Цвета, которых нет в стандартной теме.
const (
	colorTitleBar      fyne.ThemeColorName = "titleBar"
	colorLogo          fyne.ThemeColorName = "logo"
	colorRowSelected   fyne.ThemeColorName = "rowSelected"
	colorRowHover      fyne.ThemeColorName = "rowHover"
	colorBadge         fyne.ThemeColorName = "badge"
	colorBadgeSelected fyne.ThemeColorName = "badgeSelected"
	colorBadgeText     fyne.ThemeColorName = "badgeText"
)

// palette — цвета приложения в виде 0xRRGGBBAA. Остальные берутся из стандартной темы.
var palette = map[fyne.ThemeColorName]struct{ light, dark uint32 }{
	theme.ColorNameBackground:          {light: 0xFCFCFDFF, dark: 0x111314FF},
	theme.ColorNameForeground:          {light: 0x16181AFF, dark: 0xECEEEFFF},
	theme.ColorNamePrimary:             {light: 0x0B7A6DFF, dark: 0x266E68FF},
	theme.ColorNameForegroundOnPrimary: {light: 0xFFFFFFFF, dark: 0xFFFFFFFF},
	theme.ColorNameButton:              {light: 0xF1F1F4FF, dark: 0x1D2022FF},
	theme.ColorNameInputBackground:     {light: 0xFFFFFFFF, dark: 0x1A1C1EFF},
	theme.ColorNameInputBorder:         {light: 0xC4C5CBFF, dark: 0x44484BFF},
	theme.ColorNamePlaceHolder:         {light: 0x6C7077FF, dark: 0x9A9FA3FF},
	theme.ColorNameHeaderBackground:    {light: 0xF8F8FAFF, dark: 0x181A1CFF},
	theme.ColorNameSeparator:           {light: 0xDEDFE4FF, dark: 0x2A2D2FFF},
	theme.ColorNameFocus:               {light: 0x0F8A7B2A, dark: 0x5CD6C42A},
	theme.ColorNameSelection:           {light: 0x0F8A7B40, dark: 0x5CD6C440},

	colorTitleBar:      {light: 0xE9E9EDFF, dark: 0x17191BFF},
	colorLogo:          {light: 0x0B7A6DFF, dark: 0x5CD6C4FF},
	colorRowSelected:   {light: 0xCDF3E8FF, dark: 0x0E3634FF},
	colorRowHover:      {light: 0xF0F4F4FF, dark: 0x1A1E1FFF},
	colorBadge:         {light: 0xBFEADFFF, dark: 0x24504CFF},
	colorBadgeSelected: {light: 0xA9E3D4FF, dark: 0x24504CFF},
	colorBadgeText:     {light: 0x0B5F55FF, dark: 0xD8F5F0FF},
}

// appTheme — стандартная тема с цветами из palette.
type appTheme struct {
	fyne.Theme
}

// Color реализует fyne.Theme.
func (t appTheme) Color(name fyne.ThemeColorName, variant fyne.ThemeVariant) color.Color {
	c, ok := palette[name]
	if !ok {
		return t.Theme.Color(name, variant)
	}

	rgba := c.dark
	if variant == theme.VariantLight {
		rgba = c.light
	}

	//nolint:gosec // G115: берутся отдельные байты
	return color.NRGBA{R: uint8(rgba >> 24), G: uint8(rgba >> 16), B: uint8(rgba >> 8), A: uint8(rgba)}
}

// variantTheme — тема, которая не зависит от оформления macOS.
type variantTheme struct {
	fyne.Theme

	variant fyne.ThemeVariant
}

// Color реализует fyne.Theme.
func (t variantTheme) Color(name fyne.ThemeColorName, _ fyne.ThemeVariant) color.Color {
	return t.Theme.Color(name, t.variant)
}

// newTheme возвращает тему режима. В автоматическом она следует за оформлением macOS.
func newTheme(mode string) fyne.Theme {
	t := appTheme{Theme: theme.DefaultTheme()}

	switch mode {
	case themeLight:
		return variantTheme{Theme: t, variant: theme.VariantLight}
	case themeDark:
		return variantTheme{Theme: t, variant: theme.VariantDark}
	}

	return t
}

// Значки состоят из залитых контуров: линии (stroke) Fyne при перекраске теряет.
// Отверстия обходятся в обратную сторону.
var (
	iconSun = newIcon("sun.svg", "M12 7.5a4.5 4.5 0 1 1 0 9a4.5 4.5 0 1 1 0-9zM12 9a3 3 0 1 0 0 6a3 3 0 1 0 0-6z"+
		"M11.25 2.5h1.5v3h-1.5zM11.25 18.5h1.5v3h-1.5zM2.5 11.25h3v1.5h-3zM18.5 11.25h3v1.5h-3z"+
		"M5.81 4.75l2.12 2.12l-1.06 1.06l-2.12-2.12zM18.19 4.75l-2.12 2.12l1.06 1.06l2.12-2.12z"+
		"M5.81 19.25l2.12-2.12l-1.06-1.06l-2.12 2.12zM18.19 19.25l-2.12-2.12l1.06-1.06l2.12 2.12z")
	iconMoon = newIcon("moon.svg", "M9.5 3.35A9 9 0 1 0 20.65 14.5A8 8 0 0 1 9.5 3.35z"+
		"M17.17 17.43A7.5 7.5 0 0 1 6.57 6.83A9.5 9.5 0 0 0 17.17 17.43z")
	iconPlug = newIcon("plug.svg", "M8 2.5h1.5v5.5h-1.5zM14.5 2.5h1.5v5.5h-1.5z"+
		"M5.5 8h13v4.5a6.5 6.5 0 0 1-5.75 6.45v3.05h-1.5v-3.05a6.5 6.5 0 0 1-5.75-6.45z"+
		"M7 9.5v3a5 5 0 0 0 10 0v-3z")
)

// Галочки в таблице. Цвета рамки и заливки из стандартной темы на фоне строк почти не видны.
var (
	iconUnchecked = newCheckIcon(theme.IconNameCheckButton, theme.ColorNamePlaceHolder)
	iconChecked   = newCheckIcon(theme.IconNameCheckButtonChecked, colorLogo)
	iconPartial   = newCheckIcon(theme.IconNameCheckButtonPartial, colorLogo)
)

func newCheckIcon(name fyne.ThemeIconName, color fyne.ThemeColorName) fyne.Resource {
	return theme.NewColoredResource(theme.DefaultTheme().Icon(name), color)
}

func newIcon(name, path string) fyne.Resource {
	return theme.NewThemedResource(fyne.NewStaticResource(name, []byte(
		`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24"><path d="`+path+`"/></svg>`)))
}

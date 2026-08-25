package main

import (
	"image/color"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/theme"
)

// RetroLCDTheme implements fyne.Theme
type RetroLCDTheme struct{}

var _ fyne.Theme = (*RetroLCDTheme)(nil)

// Olive LCD Palette Colors
var (
	ColorLCDGreen     = color.NRGBA{R: 0x9B, G: 0xB0, B: 0x75, A: 0xFF} // LCD background
	ColorLCDDarkGreen = color.NRGBA{R: 0x88, G: 0x9D, B: 0x62, A: 0xFF} // Bezel / subtle borders
	ColorLCDText      = color.NRGBA{R: 0x1A, G: 0x24, B: 0x10, A: 0xFF} // Active LCD pixel segment
	ColorKeyCap       = color.NRGBA{R: 0xE0, G: 0x8D, B: 0x47, A: 0xFF} // Dark plastic key
	ColorKeyText      = color.NRGBA{R: 0xE0, G: 0xE0, B: 0xE0, A: 0xFF} // Key legend text
)

func (m RetroLCDTheme) Color(name fyne.ThemeColorName, variant fyne.ThemeVariant) color.Color {
	switch name {
	case theme.ColorNameBackground, theme.ColorNameDisabled:
		return ColorLCDGreen
	case theme.ColorNameForeground:
		return ColorLCDText
	case theme.ColorNameButton:
		return ColorKeyCap
	case theme.ColorNameInputBackground:
		return ColorLCDDarkGreen
	default:
		return theme.DefaultTheme().Color(name, variant)
	}
}

func (m RetroLCDTheme) Font(style fyne.TextStyle) fyne.Resource {
	// Returns standard monospaced font (or bundle a custom .ttf like VT323/Casio font here)
	return theme.DefaultTheme().Font(fyne.TextStyle{Monospace: true})
}

func (m RetroLCDTheme) Size(name fyne.ThemeSizeName) float32 {
	if name == theme.SizeNameText {
		return 16
	}
	return theme.DefaultTheme().Size(name)
}

func (m RetroLCDTheme) Icon(name fyne.ThemeIconName) fyne.Resource {
	return theme.DefaultTheme().Icon(name)
}

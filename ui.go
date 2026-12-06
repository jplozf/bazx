package main

// *********************************************************************************
// IMPORTS
// *********************************************************************************
import (
	"image/color"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/theme"
)

// *********************************************************************************
// TYPES
// *********************************************************************************
type RetroLCDTheme struct{}

// *********************************************************************************
// INTERFACES
// *********************************************************************************
var _ fyne.Theme = (*RetroLCDTheme)(nil)

// *********************************************************************************
// COLORS
// *********************************************************************************
var (
	ColorLCDGreen      = color.NRGBA{R: 0x9B, G: 0xB0, B: 0x75, A: 0xFF} // LCD background
	ColorLCDDarkGreen  = color.NRGBA{R: 0x88, G: 0x9D, B: 0x62, A: 0xFF} // Bezel / subtle borders
	ColorLCDText       = color.NRGBA{R: 0x1A, G: 0x24, B: 0x10, A: 0xFF} // Active LCD pixel segment
	ColorKeyCapCommon  = color.NRGBA{R: 0xEB, G: 0xCE, B: 0x71, A: 0xFF} // Orange plastic key
	ColorKeyCapSpecial = color.NRGBA{R: 0xBF, G: 0xB9, B: 0xA3, A: 0xFF} // Grey plastic key
	ColorKeyText       = color.NRGBA{R: 0xE0, G: 0xE0, B: 0xE0, A: 0xFF} // Key legend text
	ColorLid           = color.NRGBA{R: 0xC8, G: 0xC8, B: 0xC8, A: 0xFF} // Grey plastic lid
	ColorKeyCapBrown   = color.NRGBA{R: 0xB8, G: 0x9B, B: 0x72, A: 0xFF} // Light brown plastic key
)

// *********************************************************************************
// Color()
// *********************************************************************************
func (m RetroLCDTheme) Color(name fyne.ThemeColorName, variant fyne.ThemeVariant) color.Color {
	switch name {
	case theme.ColorNameDisabled:
		return ColorLCDGreen
	case theme.ColorNameBackground:
		return ColorLid
	case theme.ColorNameForeground:
		return ColorLCDText
	case theme.ColorNameButton:
		return ColorKeyCapSpecial
	case theme.ColorNameInputBackground:
		return ColorLCDDarkGreen
	default:
		return theme.DefaultTheme().Color(name, variant)
	}
}

// *********************************************************************************
// Font()
// *********************************************************************************
func (m RetroLCDTheme) Font(style fyne.TextStyle) fyne.Resource {
	// Returns standard monospaced font (or bundle a custom .ttf like VT323/Casio font here)
	return theme.DefaultTheme().Font(fyne.TextStyle{Monospace: true})
}

// *********************************************************************************
// Size()
// *********************************************************************************
func (m RetroLCDTheme) Size(name fyne.ThemeSizeName) float32 {
	if name == theme.SizeNameText {
		return 16
	}
	return theme.DefaultTheme().Size(name)
}

// *********************************************************************************
// Icon()
// *********************************************************************************
func (m RetroLCDTheme) Icon(name fyne.ThemeIconName) fyne.Resource {
	return theme.DefaultTheme().Icon(name)
}

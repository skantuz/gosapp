// Package theme defines Gosapp's color palettes and typography helpers.
package theme

import (
	"hash/fnv"
	"image/color"

	"gioui.org/font/gofont"
	"gioui.org/text"
	"gioui.org/widget/material"
)

// Palette defines every surface and semantic color used across the UI.
type Palette struct {
	Name        string
	DisplayName string
	Dark        bool

	RailBg       color.NRGBA
	SidebarBg    color.NRGBA
	HeaderBg     color.NRGBA
	CanvasBg     color.NRGBA
	SurfaceBg    color.NRGBA
	SurfaceHover color.NRGBA
	SelectedBg   color.NRGBA
	InputBg      color.NRGBA
	Border       color.NRGBA

	BubbleIn      color.NRGBA
	BubbleOut     color.NRGBA
	QuoteBg       color.NRGBA
	ReactionBg    color.NRGBA
	Accent        color.NRGBA
	AccentText    color.NRGBA
	Danger        color.NRGBA
	ReadTick      color.NRGBA
	UnreadBadge   color.NRGBA
	UnreadBadgeFg color.NRGBA

	Text      color.NRGBA
	TextMuted color.NRGBA
	Link      color.NRGBA
}

// Theme bundles a Palette with a configured Gio Material theme and text shaper.
type Theme struct {
	Palette  Palette
	Material *material.Theme
}

// BuiltinNames returns all built-in palette identifiers in display order.
func BuiltinNames() []string {
	return []string{"dark", "light", "nord", "gruvbox", "rosepine"}
}

// ByName returns a built-in Palette, defaulting to "dark".
func ByName(name string) Palette {
	switch name {
	case "light":
		return Light()
	case "nord":
		return Nord()
	case "gruvbox":
		return Gruvbox()
	case "rosepine":
		return RosePine()
	default:
		return Dark()
	}
}

// New constructs a ready-to-render Theme from a palette name.
func New(name string) *Theme {
	p := ByName(name)
	th := material.NewTheme()
	th.Shaper = text.NewShaper(text.WithCollection(gofont.Collection()))
	th.Palette = material.Palette{
		Bg:         p.CanvasBg,
		Fg:         p.Text,
		ContrastBg: p.Accent,
		ContrastFg: p.AccentText,
	}
	return &Theme{Palette: p, Material: th}
}

// SetPalette switches the active palette in place without reallocating font shapers.
func (t *Theme) SetPalette(name string) {
	p := ByName(name)
	t.Palette = p
	t.Material.Palette = material.Palette{
		Bg:         p.CanvasBg,
		Fg:         p.Text,
		ContrastBg: p.Accent,
		ContrastFg: p.AccentText,
	}
}

func rgb(r, g, b uint8) color.NRGBA {
	return color.NRGBA{R: r, G: g, B: b, A: 255}
}

func rgba(r, g, b, a uint8) color.NRGBA {
	return color.NRGBA{R: r, G: g, B: b, A: a}
}

// Dark is Gosapp's signature WhatsApp-native dark theme.
func Dark() Palette {
	return Palette{
		Name:          "dark",
		DisplayName:   "Oscuro (Gosapp)",
		Dark:          true,
		RailBg:        rgb(0x0b, 0x14, 0x1a),
		SidebarBg:     rgb(0x11, 0x1b, 0x21),
		HeaderBg:      rgb(0x20, 0x2c, 0x33),
		CanvasBg:      rgb(0x0b, 0x14, 0x1a),
		SurfaceBg:     rgb(0x18, 0x22, 0x29),
		SurfaceHover:  rgb(0x20, 0x2c, 0x33),
		SelectedBg:    rgb(0x2a, 0x39, 0x42),
		InputBg:       rgb(0x2a, 0x39, 0x42),
		Border:        rgb(0x22, 0x2e, 0x35),
		BubbleIn:      rgb(0x20, 0x2c, 0x33),
		BubbleOut:     rgb(0x00, 0x5c, 0x4b),
		QuoteBg:       rgba(0x00, 0x00, 0x00, 0x40),
		ReactionBg:    rgb(0x26, 0x35, 0x3e),
		Accent:        rgb(0x00, 0xa8, 0x84),
		AccentText:    rgb(0x0b, 0x14, 0x1a),
		Danger:        rgb(0xf1, 0x5c, 0x6d),
		ReadTick:      rgb(0x53, 0xbd, 0xeb),
		UnreadBadge:   rgb(0x00, 0xa8, 0x84),
		UnreadBadgeFg: rgb(0x0b, 0x14, 0x1a),
		Text:          rgb(0xe9, 0xed, 0xef),
		TextMuted:     rgb(0x86, 0x96, 0xa0),
		Link:          rgb(0x53, 0xbd, 0xeb),
	}
}

// Light is a clean WhatsApp-native light theme.
func Light() Palette {
	return Palette{
		Name:          "light",
		DisplayName:   "Claro",
		Dark:          false,
		RailBg:        rgb(0xf0, 0xf2, 0xf5),
		SidebarBg:     rgb(0xff, 0xff, 0xff),
		HeaderBg:      rgb(0xf0, 0xf2, 0xf5),
		CanvasBg:      rgb(0xef, 0xea, 0xe2),
		SurfaceBg:     rgb(0xff, 0xff, 0xff),
		SurfaceHover:  rgb(0xf5, 0xf6, 0xf6),
		SelectedBg:    rgb(0xeb, 0xed, 0xef),
		InputBg:       rgb(0xff, 0xff, 0xff),
		Border:        rgb(0xe2, 0xe6, 0xea),
		BubbleIn:      rgb(0xff, 0xff, 0xff),
		BubbleOut:     rgb(0xd9, 0xfd, 0xd3),
		QuoteBg:       rgba(0x00, 0x00, 0x00, 0x12),
		ReactionBg:    rgb(0xf0, 0xf2, 0xf5),
		Accent:        rgb(0x00, 0xa8, 0x84),
		AccentText:    rgb(0xff, 0xff, 0xff),
		Danger:        rgb(0xd9, 0x38, 0x48),
		ReadTick:      rgb(0x28, 0x9c, 0xd9),
		UnreadBadge:   rgb(0x25, 0xd3, 0x66),
		UnreadBadgeFg: rgb(0xff, 0xff, 0xff),
		Text:          rgb(0x11, 0x1b, 0x21),
		TextMuted:     rgb(0x66, 0x77, 0x81),
		Link:          rgb(0x02, 0x7e, 0xb5),
	}
}

// Nord is a cool arctic dark theme.
func Nord() Palette {
	return Palette{
		Name:          "nord",
		DisplayName:   "Nord",
		Dark:          true,
		RailBg:        rgb(0x24, 0x29, 0x33),
		SidebarBg:     rgb(0x2e, 0x34, 0x40),
		HeaderBg:      rgb(0x3b, 0x42, 0x52),
		CanvasBg:      rgb(0x24, 0x29, 0x33),
		SurfaceBg:     rgb(0x2e, 0x34, 0x40),
		SurfaceHover:  rgb(0x3b, 0x42, 0x52),
		SelectedBg:    rgb(0x43, 0x4c, 0x5e),
		InputBg:       rgb(0x3b, 0x42, 0x52),
		Border:        rgb(0x43, 0x4c, 0x5e),
		BubbleIn:      rgb(0x3b, 0x42, 0x52),
		BubbleOut:     rgb(0x38, 0x54, 0x61),
		QuoteBg:       rgba(0x00, 0x00, 0x00, 0x38),
		ReactionBg:    rgb(0x43, 0x4c, 0x5e),
		Accent:        rgb(0x88, 0xc0, 0xd0),
		AccentText:    rgb(0x24, 0x29, 0x33),
		Danger:        rgb(0xbf, 0x61, 0x6a),
		ReadTick:      rgb(0x88, 0xc0, 0xd0),
		UnreadBadge:   rgb(0x88, 0xc0, 0xd0),
		UnreadBadgeFg: rgb(0x24, 0x29, 0x33),
		Text:          rgb(0xec, 0xef, 0xf4),
		TextMuted:     rgb(0xa3, 0xb1, 0xc6),
		Link:          rgb(0x81, 0xa1, 0xc1),
	}
}

// Gruvbox is a warm retro dark theme.
func Gruvbox() Palette {
	return Palette{
		Name:          "gruvbox",
		DisplayName:   "Gruvbox",
		Dark:          true,
		RailBg:        rgb(0x1d, 0x20, 0x21),
		SidebarBg:     rgb(0x28, 0x28, 0x28),
		HeaderBg:      rgb(0x3c, 0x38, 0x36),
		CanvasBg:      rgb(0x1d, 0x20, 0x21),
		SurfaceBg:     rgb(0x28, 0x28, 0x28),
		SurfaceHover:  rgb(0x3c, 0x38, 0x36),
		SelectedBg:    rgb(0x50, 0x49, 0x45),
		InputBg:       rgb(0x3c, 0x38, 0x36),
		Border:        rgb(0x50, 0x49, 0x45),
		BubbleIn:      rgb(0x3c, 0x38, 0x36),
		BubbleOut:     rgb(0x42, 0x51, 0x32),
		QuoteBg:       rgba(0x00, 0x00, 0x00, 0x38),
		ReactionBg:    rgb(0x50, 0x49, 0x45),
		Accent:        rgb(0x8e, 0xc0, 0x7c),
		AccentText:    rgb(0x1d, 0x20, 0x21),
		Danger:        rgb(0xfb, 0x49, 0x34),
		ReadTick:      rgb(0x83, 0xa5, 0x98),
		UnreadBadge:   rgb(0x8e, 0xc0, 0x7c),
		UnreadBadgeFg: rgb(0x1d, 0x20, 0x21),
		Text:          rgb(0xeb, 0xdb, 0xb2),
		TextMuted:     rgb(0xa8, 0x99, 0x84),
		Link:          rgb(0x83, 0xa5, 0x98),
	}
}

// RosePine is a muted lavender dark theme.
func RosePine() Palette {
	return Palette{
		Name:          "rosepine",
		DisplayName:   "Rosé Pine",
		Dark:          true,
		RailBg:        rgb(0x19, 0x17, 0x24),
		SidebarBg:     rgb(0x1f, 0x1d, 0x2e),
		HeaderBg:      rgb(0x26, 0x23, 0x3a),
		CanvasBg:      rgb(0x19, 0x17, 0x24),
		SurfaceBg:     rgb(0x1f, 0x1d, 0x2e),
		SurfaceHover:  rgb(0x26, 0x23, 0x3a),
		SelectedBg:    rgb(0x40, 0x3d, 0x52),
		InputBg:       rgb(0x26, 0x23, 0x3a),
		Border:        rgb(0x40, 0x3d, 0x52),
		BubbleIn:      rgb(0x26, 0x23, 0x3a),
		BubbleOut:     rgb(0x2e, 0x44, 0x4f),
		QuoteBg:       rgba(0x00, 0x00, 0x00, 0x38),
		ReactionBg:    rgb(0x40, 0x3d, 0x52),
		Accent:        rgb(0x9c, 0xcf, 0xd8),
		AccentText:    rgb(0x19, 0x17, 0x24),
		Danger:        rgb(0xeb, 0x6f, 0x92),
		ReadTick:      rgb(0x9c, 0xcf, 0xd8),
		UnreadBadge:   rgb(0xeb, 0xbc, 0xba),
		UnreadBadgeFg: rgb(0x19, 0x17, 0x24),
		Text:          rgb(0xe0, 0xde, 0xf4),
		TextMuted:     rgb(0x90, 0x8c, 0xaa),
		Link:          rgb(0xc4, 0xa7, 0xe7),
	}
}

var avatarColors = []color.NRGBA{
	rgb(0x00, 0xa8, 0x84),
	rgb(0x3b, 0x82, 0xf6),
	rgb(0xa8, 0x55, 0xf7),
	rgb(0xec, 0x48, 0x99),
	rgb(0xf9, 0x73, 0x16),
	rgb(0xea, 0xb3, 0x08),
	rgb(0x14, 0xb8, 0xa6),
	rgb(0x63, 0x66, 0xf1),
}

// AvatarColor returns a deterministic accent color for a chat or sender ID.
func AvatarColor(key string) color.NRGBA {
	h := fnv.New32a()
	_, _ = h.Write([]byte(key))
	return avatarColors[int(h.Sum32())%len(avatarColors)]
}

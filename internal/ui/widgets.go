package ui

import (
	"image"
	"image/color"
	"time"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
	"github.com/skantuz/gosapp/internal/theme"
)

func fillRect(gtx layout.Context, size image.Point, col color.NRGBA) {
	defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
	paint.ColorOp{Color: col}.Add(gtx.Ops)
	paint.PaintOp{}.Add(gtx.Ops)
}

func fillRounded(gtx layout.Context, size image.Point, radius unit.Dp, col color.NRGBA) {
	r := gtx.Dp(radius)
	defer clip.UniformRRect(image.Rectangle{Max: size}, r).Push(gtx.Ops).Pop()
	paint.ColorOp{Color: col}.Add(gtx.Ops)
	paint.PaintOp{}.Add(gtx.Ops)
}

func strokeRounded(gtx layout.Context, size image.Point, radius unit.Dp, width float32, col color.NRGBA) {
	r := gtx.Dp(radius)
	rr := clip.UniformRRect(image.Rectangle{Max: size}, r)
	paint.FillShape(gtx.Ops, col, clip.Stroke{
		Path:  rr.Path(gtx.Ops),
		Width: width,
	}.Op())
}

func dividerH(gtx layout.Context, col color.NRGBA) layout.Dimensions {
	size := image.Pt(gtx.Constraints.Max.X, max(1, gtx.Dp(1)))
	fillRect(gtx, size, col)
	return layout.Dimensions{Size: size}
}

func dividerV(gtx layout.Context, col color.NRGBA) layout.Dimensions {
	size := image.Pt(max(1, gtx.Dp(1)), gtx.Constraints.Max.Y)
	fillRect(gtx, size, col)
	return layout.Dimensions{Size: size}
}

// drawBrandBadge renders Gosapp's circular emerald brand emblem with a crisp vector chat icon.
func drawBrandBadge(gtx layout.Context, th *theme.Theme, ic *widget.Icon, sizeDp unit.Dp) layout.Dimensions {
	sz := gtx.Dp(sizeDp)
	dims := image.Pt(sz, sz)
	fillRounded(gtx, dims, sizeDp/3, th.Palette.Accent)
	gtxC := gtx
	gtxC.Constraints = layout.Exact(dims)
	layout.Center.Layout(gtxC, func(gtx layout.Context) layout.Dimensions {
		return drawIcon(gtx, ic, sizeDp*0.56, th.Palette.AccentText)
	})
	return layout.Dimensions{Size: dims}
}

func drawAvatar(gtx layout.Context, th *theme.Theme, sizeDp unit.Dp, initials string, key string, dot bool) layout.Dimensions {
	sz := gtx.Dp(sizeDp)
	dims := image.Pt(sz, sz)
	bg := theme.AvatarColor(key)

	fillRounded(gtx, dims, sizeDp/2, bg)

	// Centered initials
	gtxCenter := gtx
	gtxCenter.Constraints = layout.Exact(dims)
	layout.Center.Layout(gtxCenter, func(gtx layout.Context) layout.Dimensions {
		lbl := material.Label(th.Material, unit.Sp(float32(sizeDp)*0.36), initials)
		lbl.Color = color.NRGBA{R: 255, G: 255, B: 255, A: 255}
		lbl.Font.Weight = font.Bold
		return lbl.Layout(gtx)
	})

	// Optional unread indicator dot (top-right)
	if dot {
		dotSz := gtx.Dp(10)
		offset := op.Offset(image.Pt(sz-dotSz, 0)).Push(gtx.Ops)
		fillRounded(gtx, image.Pt(dotSz, dotSz), 5, th.Palette.UnreadBadge)
		offset.Pop()
	}

	return layout.Dimensions{Size: dims}
}

// iconButton renders a square rounded icon-only button with hover and active states.
func iconButton(gtx layout.Context, th *theme.Theme, btn *widget.Clickable, ic *widget.Icon, boxDp, iconDp unit.Dp, active bool, tint color.NRGBA) layout.Dimensions {
	sz := gtx.Dp(boxDp)
	return btn.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints = layout.Exact(image.Pt(sz, sz))
		bg := color.NRGBA{}
		fg := tint
		if active {
			bg = th.Palette.SelectedBg
			fg = th.Palette.Accent
		} else if btn.Hovered() {
			bg = th.Palette.SurfaceHover
			if fg == th.Palette.TextMuted {
				fg = th.Palette.Text
			}
		}
		if bg.A > 0 {
			fillRounded(gtx, image.Pt(sz, sz), 10, bg)
		}
		return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return drawIcon(gtx, ic, iconDp, fg)
		})
	})
}

func pillButton(gtx layout.Context, th *theme.Theme, btn *widget.Clickable, label string, active bool, bg, fg color.NRGBA) layout.Dimensions {
	return iconPillButton(gtx, th, btn, nil, label, active, bg, fg)
}

func iconPillButton(gtx layout.Context, th *theme.Theme, btn *widget.Clickable, ic *widget.Icon, label string, active bool, bg, fg color.NRGBA) layout.Dimensions {
	if active {
		bg = th.Palette.Accent
		fg = th.Palette.AccentText
	}
	return btn.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Background{}.Layout(gtx,
			func(gtx layout.Context) layout.Dimensions {
				c := bg
				if btn.Hovered() && !active {
					c = th.Palette.SurfaceHover
				}
				fillRounded(gtx, gtx.Constraints.Min, 14, c)
				return layout.Dimensions{Size: gtx.Constraints.Min}
			},
			func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: 5, Bottom: 5, Left: 10, Right: 11}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					var parts []layout.FlexChild
					if ic != nil {
						parts = append(parts, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return drawIcon(gtx, ic, 14, fg)
						}))
						if label != "" {
							parts = append(parts, layout.Rigid(layout.Spacer{Width: 5}.Layout))
						}
					}
					if label != "" {
						parts = append(parts, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							l := material.Body2(th.Material, label)
							l.Color = fg
							l.TextSize = unit.Sp(12)
							if active {
								l.Font.Weight = font.SemiBold
							}
							return l.Layout(gtx)
						}))
					}
					return layout.Flex{Alignment: layout.Middle}.Layout(gtx, parts...)
				})
			},
		)
	})
}

func actionButton(gtx layout.Context, th *theme.Theme, btn *widget.Clickable, label string, primary bool) layout.Dimensions {
	return iconActionButton(gtx, th, btn, nil, label, primary)
}

func iconActionButton(gtx layout.Context, th *theme.Theme, btn *widget.Clickable, ic *widget.Icon, label string, primary bool) layout.Dimensions {
	bg := th.Palette.SurfaceHover
	fg := th.Palette.Text
	if primary {
		bg = th.Palette.Accent
		fg = th.Palette.AccentText
	}
	return btn.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Background{}.Layout(gtx,
			func(gtx layout.Context) layout.Dimensions {
				fillRounded(gtx, gtx.Constraints.Min, 9, bg)
				return layout.Dimensions{Size: gtx.Constraints.Min}
			},
			func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: 8, Bottom: 8, Left: 13, Right: 14}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					var parts []layout.FlexChild
					if ic != nil {
						parts = append(parts, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return drawIcon(gtx, ic, 16, fg)
						}))
						if label != "" {
							parts = append(parts, layout.Rigid(layout.Spacer{Width: 6}.Layout))
						}
					}
					if label != "" {
						parts = append(parts, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							l := material.Body2(th.Material, label)
							l.Color = fg
							l.Font.Weight = font.SemiBold
							return l.Layout(gtx)
						}))
					}
					return layout.Flex{Alignment: layout.Middle}.Layout(gtx, parts...)
				})
			},
		)
	})
}

func formatChatTime(unix int64) string {
	if unix <= 0 {
		return ""
	}
	t := time.Unix(unix, 0).Local()
	now := time.Now().Local()
	if t.Year() == now.Year() && t.YearDay() == now.YearDay() {
		return t.Format("15:04")
	}
	if now.Sub(t) < 48*time.Hour && t.YearDay() == now.Add(-24*time.Hour).YearDay() {
		return "Ayer"
	}
	if now.Sub(t) < 7*24*time.Hour {
		days := [...]string{"Dom", "Lun", "Mar", "Mié", "Jue", "Vie", "Sáb"}
		return days[t.Weekday()]
	}
	return t.Format("02/01/06")
}

func formatMsgTime(unix int64) string {
	if unix <= 0 {
		return ""
	}
	return time.Unix(unix, 0).Local().Format("15:04")
}

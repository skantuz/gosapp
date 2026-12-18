package ui

import (
	"image"
	"image/color"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/widget"
	"gioui.org/widget/material"
	"github.com/skip2/go-qrcode"
	"github.com/skantuz/gosapp/internal/backend"
	"github.com/skantuz/gosapp/internal/model"
)

// layoutLogin renders the WhatsApp companion pairing view (QR code + 8-char phone pairing code).
func (a *App) layoutLogin(gtx layout.Context, acc *accountState) layout.Dimensions {
	fillRect(gtx, gtx.Constraints.Max, a.theme.Palette.CanvasBg)

	if a.pairToggleBtn.Clicked(gtx) {
		a.showPhonePair = !a.showPhonePair
	}
	if a.pairSubmitBtn.Clicked(gtx) {
		phone := a.pairPhoneEditor.Text()
		acc.backend.Send(backend.CmdRequestPairPhone{Phone: phone})
	}
	if a.reconnectBtn.Clicked(gtx) {
		acc.backend.Send(backend.CmdStart{})
	}

	if acc.status.QRCode != "" && acc.status.QRCode != acc.cachedQRPayload {
		if q, err := qrcode.New(acc.status.QRCode, qrcode.Medium); err == nil {
			q.DisableBorder = false
			acc.cachedQRPayload = acc.status.QRCode
			acc.cachedQRImage = paint.NewImageOp(q.Image(260))
		}
	}

	return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		cardW := min(gtx.Dp(520), gtx.Constraints.Max.X-gtx.Dp(32))
		gtx.Constraints.Max.X = cardW
		gtx.Constraints.Min.X = cardW

		return layout.Background{}.Layout(gtx,
			func(gtx layout.Context) layout.Dimensions {
				fillRounded(gtx, gtx.Constraints.Min, 16, a.theme.Palette.SurfaceBg)
				strokeRounded(gtx, gtx.Constraints.Min, 16, 1, a.theme.Palette.Border)
				return layout.Dimensions{Size: gtx.Constraints.Min}
			},
			func(gtx layout.Context) layout.Dimensions {
				return layout.UniformInset(28).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return drawBrandBadge(gtx, a.theme, a.icons.Chats, 52)
						}),
						layout.Rigid(layout.Spacer{Height: 12}.Layout),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							h := material.H5(a.theme.Material, "Gosapp")
							h.Color = a.theme.Palette.Text
							h.Font.Weight = font.Bold
							return h.Layout(gtx)
						}),
						layout.Rigid(layout.Spacer{Height: 4}.Layout),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							sub := material.Body2(a.theme.Material, "Vincula tu teléfono como dispositivo complementario — "+acc.summary.Label)
							sub.Color = a.theme.Palette.TextMuted
							sub.Alignment = text.Middle
							return sub.Layout(gtx)
						}),
						layout.Rigid(layout.Spacer{Height: 20}.Layout),

						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							if a.showPhonePair {
								return a.layoutPhonePairingPanel(gtx, acc)
							}
							return a.layoutQRPanel(gtx, acc)
						}),

						layout.Rigid(layout.Spacer{Height: 18}.Layout),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							lbl := "Vincular con número de teléfono"
							ic := a.icons.Phone
							if a.showPhonePair {
								lbl = "Volver al código QR"
								ic = a.icons.QRCode
							}
							return iconActionButton(gtx, a.theme, &a.pairToggleBtn, ic, lbl, false)
						}),

						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							if acc.status.Phase != model.LinkFailed && acc.status.Phase != model.LinkLoggedOut {
								return layout.Dimensions{}
							}
							return layout.Inset{Top: 14}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
								return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
									layout.Rigid(func(gtx layout.Context) layout.Dimensions {
										errLbl := material.Body2(a.theme.Material, "Estado: "+acc.status.Reason)
										errLbl.Color = a.theme.Palette.Danger
										return errLbl.Layout(gtx)
									}),
									layout.Rigid(layout.Spacer{Height: 8}.Layout),
									layout.Rigid(func(gtx layout.Context) layout.Dimensions {
										return iconActionButton(gtx, a.theme, &a.reconnectBtn, a.icons.Refresh, "Reintentar conexión", true)
									}),
								)
							})
						}),
					)
				})
			},
		)
	})
}

func (a *App) layoutQRPanel(gtx layout.Context, acc *accountState) layout.Dimensions {
	return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if acc.cachedQRPayload == "" {
				box := image.Pt(gtx.Dp(220), gtx.Dp(220))
				fillRounded(gtx, box, 12, a.theme.Palette.InputBg)
				gtxC := gtx
				gtxC.Constraints = layout.Exact(box)
				return layout.Center.Layout(gtxC, func(gtx layout.Context) layout.Dimensions {
					l := material.Body2(a.theme.Material, "Generando código QR...")
					l.Color = a.theme.Palette.TextMuted
					return l.Layout(gtx)
				})
			}
			return layout.Background{}.Layout(gtx,
				func(gtx layout.Context) layout.Dimensions {
					fillRounded(gtx, gtx.Constraints.Min, 12, color.NRGBA{R: 255, G: 255, B: 255, A: 255})
					return layout.Dimensions{Size: gtx.Constraints.Min}
				},
				func(gtx layout.Context) layout.Dimensions {
					return layout.UniformInset(10).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						img := widget.Image{Src: acc.cachedQRImage, Fit: widget.Contain}
						gtx.Constraints.Max = image.Pt(gtx.Dp(220), gtx.Dp(220))
						return img.Layout(gtx)
					})
				},
			)
		}),
		layout.Rigid(layout.Spacer{Height: 16}.Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			steps := material.Body2(a.theme.Material, "1. Abre WhatsApp en tu teléfono\n2. Ve a Dispositivos vinculados → Vincular dispositivo\n3. Escanea este código QR")
			steps.Color = a.theme.Palette.TextMuted
			steps.Alignment = text.Middle
			return steps.Layout(gtx)
		}),
	)
}

func (a *App) layoutPhonePairingPanel(gtx layout.Context, acc *accountState) layout.Dimensions {
	return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			l := material.Body2(a.theme.Material, "Ingresa tu número con código de país (sin signos, ej. 573001234567):")
			l.Color = a.theme.Palette.TextMuted
			l.Alignment = text.Middle
			return l.Layout(gtx)
		}),
		layout.Rigid(layout.Spacer{Height: 10}.Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Background{}.Layout(gtx,
				func(gtx layout.Context) layout.Dimensions {
					fillRounded(gtx, gtx.Constraints.Min, 8, a.theme.Palette.InputBg)
					return layout.Dimensions{Size: gtx.Constraints.Min}
				},
				func(gtx layout.Context) layout.Dimensions {
					return layout.UniformInset(10).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						ed := material.Editor(a.theme.Material, &a.pairPhoneEditor, "573001234567")
						ed.Color = a.theme.Palette.Text
						ed.HintColor = a.theme.Palette.TextMuted
						return ed.Layout(gtx)
					})
				},
			)
		}),
		layout.Rigid(layout.Spacer{Height: 10}.Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return iconActionButton(gtx, a.theme, &a.pairSubmitBtn, a.icons.Phone, "Solicitar código de 8 caracteres", true)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if acc.status.PairCode == "" {
				return layout.Dimensions{}
			}
			return layout.Inset{Top: 16}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Background{}.Layout(gtx,
					func(gtx layout.Context) layout.Dimensions {
						fillRounded(gtx, gtx.Constraints.Min, 10, a.theme.Palette.SelectedBg)
						return layout.Dimensions{Size: gtx.Constraints.Min}
					},
					func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Top: 12, Bottom: 12, Left: 22, Right: 22}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							code := material.H4(a.theme.Material, acc.status.PairCode)
							code.Color = a.theme.Palette.Accent
							code.Font.Weight = font.Bold
							return code.Layout(gtx)
						})
					},
				)
			})
		}),
	)
}

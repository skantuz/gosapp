package ui

import (
	"fmt"
	"image/color"
	"strings"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
	"github.com/skantuz/gosapp/internal/backend"
	"github.com/skantuz/gosapp/internal/model"
	"github.com/skantuz/gosapp/internal/settings"
	"github.com/skantuz/gosapp/internal/theme"
)

// layoutDialogOverlay renders a dimmed modal backdrop with the active dialog card.
func (a *App) layoutDialogOverlay(gtx layout.Context) layout.Dimensions {
	fillRect(gtx, gtx.Constraints.Max, color.NRGBA{R: 0, G: 0, B: 0, A: 145})

	if a.dlgCloseBtn.Clicked(gtx) {
		a.dialog = dialogNone
	}

	return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		cardW := min(gtx.Dp(460), gtx.Constraints.Max.X-gtx.Dp(32))
		gtx.Constraints.Min.X = cardW
		gtx.Constraints.Max.X = cardW

		return layout.Background{}.Layout(gtx,
			func(gtx layout.Context) layout.Dimensions {
				fillRounded(gtx, gtx.Constraints.Min, 14, a.theme.Palette.SurfaceBg)
				strokeRounded(gtx, gtx.Constraints.Min, 14, 1, a.theme.Palette.Border)
				return layout.Dimensions{Size: gtx.Constraints.Min}
			},
			func(gtx layout.Context) layout.Dimensions {
				return layout.UniformInset(20).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					switch a.dialog {
					case dialogAccounts:
						return a.layoutAccountsDialog(gtx)
					case dialogSettings:
						return a.layoutSettingsDialog(gtx)
					case dialogNewChat:
						return a.layoutNewChatDialog(gtx)
					case dialogExport:
						return a.layoutExportDialog(gtx)
					case dialogChatInfo:
						return a.layoutChatInfoDialog(gtx)
					default:
						return layout.Dimensions{}
					}
				})
			},
		)
	})
}

func (a *App) dialogHeader(gtx layout.Context, title string) layout.Dimensions {
	return layout.Flex{Alignment: layout.Middle, Spacing: layout.SpaceBetween}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			h := material.H6(a.theme.Material, title)
			h.Color = a.theme.Palette.Text
			h.Font.Weight = font.Bold
			return h.Layout(gtx)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return iconButton(gtx, a.theme, &a.dlgCloseBtn, a.icons.Close, 32, 18, false, a.theme.Palette.TextMuted)
		}),
	)
}

func (a *App) layoutAccountsDialog(gtx layout.Context) layout.Dimensions {
	if a.addAccountBtn.Clicked(gtx) {
		a.addNewAccount()
		a.dialog = dialogNone
	}

	var rows []layout.FlexChild
	rows = append(rows,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return a.dialogHeader(gtx, "Cuentas de WhatsApp")
		}),
		layout.Rigid(layout.Spacer{Height: 12}.Layout),
	)

	for _, id := range a.accountOrder {
		accID := id
		acc := a.accounts[accID]
		if acc == nil {
			continue
		}
		sw, ok := a.accSwitchClicks[accID]
		if !ok {
			sw = new(widget.Clickable)
			a.accSwitchClicks[accID] = sw
		}
		rm, ok := a.accRemoveClicks[accID]
		if !ok {
			rm = new(widget.Clickable)
			a.accRemoveClicks[accID] = rm
		}
		if sw.Clicked(gtx) {
			a.switchAccount(accID)
			a.dialog = dialogNone
		}
		if rm.Clicked(gtx) {
			a.removeAccount(accID)
			continue
		}

		isActive := accID == a.activeID
		rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Bottom: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Background{}.Layout(gtx,
					func(gtx layout.Context) layout.Dimensions {
						bg := a.theme.Palette.HeaderBg
						if isActive {
							bg = a.theme.Palette.SelectedBg
						}
						fillRounded(gtx, gtx.Constraints.Min, 10, bg)
						return layout.Dimensions{Size: gtx.Constraints.Min}
					},
					func(gtx layout.Context) layout.Dimensions {
						return layout.UniformInset(10).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									return drawAvatar(gtx, a.theme, 34, acc.initials(), accID.String(), acc.unreadChats > 0)
								}),
								layout.Rigid(layout.Spacer{Width: 10}.Layout),
								layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
									return sw.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
										return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
											layout.Rigid(func(gtx layout.Context) layout.Dimensions {
												return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
													layout.Rigid(func(gtx layout.Context) layout.Dimensions {
														l := material.Body2(a.theme.Material, acc.summary.Label)
														l.Color = a.theme.Palette.Text
														l.Font.Weight = font.SemiBold
														return l.Layout(gtx)
													}),
													layout.Rigid(func(gtx layout.Context) layout.Dimensions {
														if !isActive {
															return layout.Dimensions{}
														}
														return layout.Inset{Left: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
															return drawIcon(gtx, a.icons.CheckCircle, 15, a.theme.Palette.Accent)
														})
													}),
												)
											}),
											layout.Rigid(func(gtx layout.Context) layout.Dimensions {
												sub := fmt.Sprintf("Cuenta #%s · %s · %d sin leer", accID, a.statusShortLabel(acc.status.Phase), acc.unreadChats)
												l := material.Caption(a.theme.Material, sub)
												l.Color = a.theme.Palette.TextMuted
												return l.Layout(gtx)
											}),
										)
									})
								}),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									if len(a.accountOrder) <= 1 {
										return layout.Dimensions{}
									}
									return iconButton(gtx, a.theme, rm, a.icons.Delete, 30, 17, false, a.theme.Palette.Danger)
								}),
							)
						})
					},
				)
			})
		}))
	}

	rows = append(rows,
		layout.Rigid(layout.Spacer{Height: 6}.Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return iconActionButton(gtx, a.theme, &a.addAccountBtn, a.icons.Add, "Añadir otra cuenta", true)
		}),
	)

	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
}

func (a *App) layoutSettingsDialog(gtx layout.Context) layout.Dimensions {
	if a.readReceiptBool.Update(gtx) {
		a.settings.SendReadReceipt = a.readReceiptBool.Value
		a.broadcastSettings()
	}
	if a.typingBool.Update(gtx) {
		a.settings.ShowTyping = a.typingBool.Value
		a.broadcastSettings()
	}
	if a.logoutBtn.Clicked(gtx) {
		if acc := a.activeAccount(); acc != nil {
			acc.backend.Send(backend.CmdLogout{})
		}
		a.dialog = dialogNone
	}

	var themePills []layout.FlexChild
	for _, name := range theme.BuiltinNames() {
		n := name
		clk, ok := a.themeClicks[n]
		if !ok {
			clk = new(widget.Clickable)
			a.themeClicks[n] = clk
		}
		if clk.Clicked(gtx) {
			a.setTheme(n)
		}
		p := theme.ByName(n)
		themePills = append(themePills, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Right: 6, Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return pillButton(gtx, a.theme, clk, p.DisplayName, a.theme.Palette.Name == n, a.theme.Palette.HeaderBg, a.theme.Palette.Text)
			})
		}))
	}

	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return a.dialogHeader(gtx, "Ajustes de Gosapp")
		}),
		layout.Rigid(layout.Spacer{Height: 14}.Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			l := material.Body2(a.theme.Material, "Tema visual")
			l.Color = a.theme.Palette.Text
			l.Font.Weight = font.SemiBold
			return l.Layout(gtx)
		}),
		layout.Rigid(layout.Spacer{Height: 8}.Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal}.Layout(gtx, themePills...)
		}),
		layout.Rigid(layout.Spacer{Height: 12}.Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			cb := material.CheckBox(a.theme.Material, &a.readReceiptBool, "Enviar confirmaciones de lectura (doble check azul)")
			cb.Color = a.theme.Palette.Text
			cb.IconColor = a.theme.Palette.Accent
			return cb.Layout(gtx)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			cb := material.CheckBox(a.theme.Material, &a.typingBool, "Mostrar indicador de \"escribiendo...\"")
			cb.Color = a.theme.Palette.Text
			cb.IconColor = a.theme.Palette.Accent
			return cb.Layout(gtx)
		}),
		layout.Rigid(layout.Spacer{Height: 12}.Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			l := material.Caption(a.theme.Material, "Directorio local: "+a.dirs.StateDir)
			l.Color = a.theme.Palette.TextMuted
			return l.Layout(gtx)
		}),
		layout.Rigid(layout.Spacer{Height: 14}.Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return iconPillButton(gtx, a.theme, &a.logoutBtn, a.icons.Logout, "Cerrar sesión de esta cuenta", false, a.theme.Palette.HeaderBg, a.theme.Palette.Danger)
		}),
	)
}

func (a *App) broadcastSettings() {
	if !a.demo {
		_ = settings.Save(a.dirs.SettingsFile(), a.settings)
	}
	for _, acc := range a.accounts {
		acc.backend.Send(backend.CmdUpdateSettings{
			SendReadReceipts: a.settings.SendReadReceipt,
			ShowTyping:       a.settings.ShowTyping,
		})
	}
}

func (a *App) layoutNewChatDialog(gtx layout.Context) layout.Dimensions {
	if a.newChatSubmitBtn.Clicked(gtx) {
		if acc := a.activeAccount(); acc != nil {
			acc.backend.Send(backend.CmdStartNewChat{
				Phone: a.newChatPhone.Text(),
				Name:  a.newChatName.Text(),
			})
		}
		a.dialog = dialogNone
	}

	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return a.dialogHeader(gtx, "Iniciar nuevo chat")
		}),
		layout.Rigid(layout.Spacer{Height: 12}.Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return a.modalInput(gtx, &a.newChatPhone, "Número con código de país (ej. 573001234567)")
		}),
		layout.Rigid(layout.Spacer{Height: 8}.Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return a.modalInput(gtx, &a.newChatName, "Nombre opcional")
		}),
		layout.Rigid(layout.Spacer{Height: 14}.Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return iconActionButton(gtx, a.theme, &a.newChatSubmitBtn, a.icons.NewChat, "Abrir chat", true)
		}),
	)
}

func (a *App) layoutExportDialog(gtx layout.Context) layout.Dimensions {
	acc := a.activeAccount()
	if acc == nil {
		return layout.Dimensions{}
	}
	chat, ok := acc.currentChat()
	if !ok {
		return layout.Dimensions{}
	}

	if a.exportTxtBtn.Clicked(gtx) {
		dst := strings.TrimSpace(a.exportPathEditor.Text())
		if dst != "" {
			if strings.HasSuffix(dst, ".zip") {
				dst = strings.TrimSuffix(dst, ".zip") + ".txt"
			}
			acc.backend.Send(backend.CmdExportChat{ChatID: chat.ID, Format: model.ExportText, DstPath: dst})
			a.dialog = dialogNone
		}
	}
	if a.exportZipBtn.Clicked(gtx) {
		dst := strings.TrimSpace(a.exportPathEditor.Text())
		if dst != "" {
			if strings.HasSuffix(dst, ".txt") {
				dst = strings.TrimSuffix(dst, ".txt") + ".zip"
			} else if !strings.HasSuffix(dst, ".zip") {
				dst += ".zip"
			}
			acc.backend.Send(backend.CmdExportChat{ChatID: chat.ID, Format: model.ExportZIP, DstPath: dst})
			a.dialog = dialogNone
		}
	}

	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return a.dialogHeader(gtx, "Exportar historial")
		}),
		layout.Rigid(layout.Spacer{Height: 8}.Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			l := material.Body2(a.theme.Material, "Chat: "+chat.DisplayName())
			l.Color = a.theme.Palette.TextMuted
			return l.Layout(gtx)
		}),
		layout.Rigid(layout.Spacer{Height: 10}.Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return a.modalInput(gtx, &a.exportPathEditor, "Ruta de salida")
		}),
		layout.Rigid(layout.Spacer{Height: 14}.Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return iconActionButton(gtx, a.theme, &a.exportTxtBtn, a.icons.Download, "Exportar TXT", true)
				}),
				layout.Rigid(layout.Spacer{Width: 8}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return iconActionButton(gtx, a.theme, &a.exportZipBtn, a.icons.Archive, "Exportar ZIP + adjuntos", false)
				}),
			)
		}),
	)
}

func (a *App) layoutChatInfoDialog(gtx layout.Context) layout.Dimensions {
	acc := a.activeAccount()
	if acc == nil {
		return layout.Dimensions{}
	}
	chat, ok := acc.currentChat()
	if !ok {
		return layout.Dimensions{}
	}

	if a.infoPinBtn.Clicked(gtx) {
		acc.backend.Send(backend.CmdTogglePin{ChatID: chat.ID, Pinned: !chat.Pinned})
	}
	if a.infoMuteBtn.Clicked(gtx) {
		acc.backend.Send(backend.CmdToggleMute{ChatID: chat.ID, Muted: !chat.Muted})
	}
	if a.infoArchiveBtn.Clicked(gtx) {
		acc.backend.Send(backend.CmdToggleArchive{ChatID: chat.ID, Archived: !chat.Archived})
		a.dialog = dialogNone
	}
	if a.infoExportBtn.Clicked(gtx) {
		a.dialog = dialogExport
	}

	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return a.dialogHeader(gtx, "Información del chat")
		}),
		layout.Rigid(layout.Spacer{Height: 14}.Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return drawAvatar(gtx, a.theme, 52, chat.Initials(), chat.ID, false)
				}),
				layout.Rigid(layout.Spacer{Width: 14}.Layout),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							l := material.Body1(a.theme.Material, chat.DisplayName())
							l.Color = a.theme.Palette.Text
							l.Font.Weight = font.Bold
							return l.Layout(gtx)
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							l := material.Caption(a.theme.Material, chat.ID)
							l.Color = a.theme.Palette.TextMuted
							return l.Layout(gtx)
						}),
					)
				}),
			)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if chat.Description == "" {
				return layout.Dimensions{}
			}
			return layout.Inset{Top: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				l := material.Body2(a.theme.Material, chat.Description)
				l.Color = a.theme.Palette.TextMuted
				return l.Layout(gtx)
			})
		}),
		layout.Rigid(layout.Spacer{Height: 16}.Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					lbl := "Fijar"
					ic := a.icons.PinOutline
					if chat.Pinned {
						lbl = "Desfijar"
						ic = a.icons.Pin
					}
					return iconPillButton(gtx, a.theme, &a.infoPinBtn, ic, lbl, chat.Pinned, a.theme.Palette.HeaderBg, a.theme.Palette.Text)
				}),
				layout.Rigid(layout.Spacer{Width: 6}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					lbl := "Silenciar"
					ic := a.icons.Muted
					if chat.Muted {
						lbl = "Con sonido"
						ic = a.icons.Unmuted
					}
					return iconPillButton(gtx, a.theme, &a.infoMuteBtn, ic, lbl, chat.Muted, a.theme.Palette.HeaderBg, a.theme.Palette.Text)
				}),
				layout.Rigid(layout.Spacer{Width: 6}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					lbl := "Archivar"
					ic := a.icons.Archive
					if chat.Archived {
						lbl = "Desarchivar"
						ic = a.icons.Unarchive
					}
					return iconPillButton(gtx, a.theme, &a.infoArchiveBtn, ic, lbl, chat.Archived, a.theme.Palette.HeaderBg, a.theme.Palette.Text)
				}),
			)
		}),
	)
}

func (a *App) modalInput(gtx layout.Context, ed *widget.Editor, hint string) layout.Dimensions {
	return layout.Background{}.Layout(gtx,
		func(gtx layout.Context) layout.Dimensions {
			fillRounded(gtx, gtx.Constraints.Min, 8, a.theme.Palette.InputBg)
			return layout.Dimensions{Size: gtx.Constraints.Min}
		},
		func(gtx layout.Context) layout.Dimensions {
			return layout.UniformInset(10).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				e := material.Editor(a.theme.Material, ed, hint)
				e.Color = a.theme.Palette.Text
				e.HintColor = a.theme.Palette.TextMuted
				e.TextSize = unit.Sp(13.5)
				return e.Layout(gtx)
			})
		},
	)
}

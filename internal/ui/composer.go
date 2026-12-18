package ui

import (
	"strings"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
	"github.com/skantuz/gosapp/internal/backend"
	"github.com/skantuz/gosapp/internal/model"
)

var composerEmojis = [6]string{"😊", "👍", "❤️", "😂", "🔥", "🚀"}

// layoutComposer draws the message composer bar with vector icon buttons,
// reply/edit banners, quick emoji tray, attachment bar, and text input.
func (a *App) layoutComposer(gtx layout.Context, acc *accountState, chat model.Chat) layout.Dimensions {
	submitText := func() {
		txt := strings.TrimSpace(a.composerEditor.Text())
		if txt == "" {
			return
		}
		if a.editingMsgID != "" {
			acc.backend.Send(backend.CmdEditMessage{
				ChatID:    chat.ID,
				MessageID: a.editingMsgID,
				NewText:   txt,
			})
			a.editingMsgID = ""
		} else {
			acc.backend.Send(backend.CmdSendText{
				ChatID:  chat.ID,
				Text:    txt,
				ReplyTo: a.replyTo,
			})
			a.replyTo = nil
		}
		a.composerEditor.SetText("")
		a.msgList.ScrollToEnd = true
	}

	for {
		ev, ok := a.composerEditor.Update(gtx)
		if !ok {
			break
		}
		switch ev.(type) {
		case widget.SubmitEvent:
			submitText()
		case widget.ChangeEvent:
			acc.backend.Send(backend.CmdSendTyping{
				ChatID: chat.ID,
				Typing: strings.TrimSpace(a.composerEditor.Text()) != "",
			})
		}
	}

	if a.sendBtn.Clicked(gtx) {
		submitText()
	}
	if a.attachToggle.Clicked(gtx) {
		a.showAttachBar = !a.showAttachBar
	}
	if a.emojiToggle.Clicked(gtx) {
		a.showEmojiBar = !a.showEmojiBar
	}
	if a.cancelModeBtn.Clicked(gtx) {
		a.replyTo = nil
		a.editingMsgID = ""
	}
	if a.attachSendBtn.Clicked(gtx) {
		fp := strings.TrimSpace(a.attachEditor.Text())
		if fp != "" {
			acc.backend.Send(backend.CmdSendAttachment{
				ChatID:   chat.ID,
				FilePath: fp,
				Caption:  strings.TrimSpace(a.composerEditor.Text()),
				ReplyTo:  a.replyTo,
			})
			a.attachEditor.SetText("")
			a.composerEditor.SetText("")
			a.replyTo = nil
			a.showAttachBar = false
			a.msgList.ScrollToEnd = true
		}
	}
	for i := range composerEmojis {
		if a.quickEmojiBtns[i].Clicked(gtx) {
			a.composerEditor.Insert(composerEmojis[i])
		}
	}

	return layout.Background{}.Layout(gtx,
		func(gtx layout.Context) layout.Dimensions {
			fillRect(gtx, gtx.Constraints.Min, a.theme.Palette.HeaderBg)
			return layout.Dimensions{Size: gtx.Constraints.Min}
		},
		func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 8, Bottom: 10, Left: 12, Right: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				var rows []layout.FlexChild

				if a.replyTo != nil || a.editingMsgID != "" {
					rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						title := "Editando mensaje"
						preview := ""
						modeIcon := a.icons.Edit
						if a.replyTo != nil {
							title = "Respondiendo a " + a.replyTo.SenderName
							preview = a.replyTo.Preview
							modeIcon = a.icons.Reply
						}
						return layout.Inset{Bottom: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return layout.Background{}.Layout(gtx,
								func(gtx layout.Context) layout.Dimensions {
									fillRounded(gtx, gtx.Constraints.Min, 8, a.theme.Palette.SurfaceBg)
									return layout.Dimensions{Size: gtx.Constraints.Min}
								},
								func(gtx layout.Context) layout.Dimensions {
									return layout.Inset{Top: 6, Bottom: 6, Left: 10, Right: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
										return layout.Flex{Alignment: layout.Middle, Spacing: layout.SpaceBetween}.Layout(gtx,
											layout.Rigid(func(gtx layout.Context) layout.Dimensions {
												return drawIcon(gtx, modeIcon, 16, a.theme.Palette.Accent)
											}),
											layout.Rigid(layout.Spacer{Width: 8}.Layout),
											layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
												return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
													layout.Rigid(func(gtx layout.Context) layout.Dimensions {
														l := material.Caption(a.theme.Material, title)
														l.Color = a.theme.Palette.Accent
														l.Font.Weight = font.Bold
														return l.Layout(gtx)
													}),
													layout.Rigid(func(gtx layout.Context) layout.Dimensions {
														if preview == "" {
															return layout.Dimensions{}
														}
														l := material.Caption(a.theme.Material, preview)
														l.Color = a.theme.Palette.TextMuted
														l.MaxLines = 1
														return l.Layout(gtx)
													}),
												)
											}),
											layout.Rigid(func(gtx layout.Context) layout.Dimensions {
												return iconButton(gtx, a.theme, &a.cancelModeBtn, a.icons.Close, 28, 16, false, a.theme.Palette.TextMuted)
											}),
										)
									})
								},
							)
						})
					}))
				}

				if a.showAttachBar {
					rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Bottom: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
								layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
									return layout.Background{}.Layout(gtx,
										func(gtx layout.Context) layout.Dimensions {
											fillRounded(gtx, gtx.Constraints.Min, 8, a.theme.Palette.InputBg)
											return layout.Dimensions{Size: gtx.Constraints.Min}
										},
										func(gtx layout.Context) layout.Dimensions {
											return layout.Inset{Top: 8, Bottom: 8, Left: 10, Right: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
												ed := material.Editor(a.theme.Material, &a.attachEditor, "Ruta local del archivo o imagen (ej. /home/.../foto.png)")
												ed.Color = a.theme.Palette.Text
												ed.HintColor = a.theme.Palette.TextMuted
												ed.TextSize = unit.Sp(13)
												return ed.Layout(gtx)
											})
										},
									)
								}),
								layout.Rigid(layout.Spacer{Width: 8}.Layout),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									return iconActionButton(gtx, a.theme, &a.attachSendBtn, a.icons.Send, "Enviar archivo", true)
								}),
							)
						})
					}))
				}

				if a.showEmojiBar {
					rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Bottom: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							var items []layout.FlexChild
							for i := range composerEmojis {
								idx := i
								items = append(items, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									return pillButton(gtx, a.theme, &a.quickEmojiBtns[idx], composerEmojis[idx], false, a.theme.Palette.SurfaceBg, a.theme.Palette.Text)
								}))
								items = append(items, layout.Rigid(layout.Spacer{Width: 6}.Layout))
							}
							return layout.Flex{Axis: layout.Horizontal}.Layout(gtx, items...)
						})
					}))
				}

				rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return iconButton(gtx, a.theme, &a.emojiToggle, a.icons.Emoji, 36, 21, a.showEmojiBar, a.theme.Palette.TextMuted)
						}),
						layout.Rigid(layout.Spacer{Width: 4}.Layout),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return iconButton(gtx, a.theme, &a.attachToggle, a.icons.Attach, 36, 21, a.showAttachBar, a.theme.Palette.TextMuted)
						}),
						layout.Rigid(layout.Spacer{Width: 8}.Layout),
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							return layout.Background{}.Layout(gtx,
								func(gtx layout.Context) layout.Dimensions {
									fillRounded(gtx, gtx.Constraints.Min, 10, a.theme.Palette.InputBg)
									return layout.Dimensions{Size: gtx.Constraints.Min}
								},
								func(gtx layout.Context) layout.Dimensions {
									return layout.Inset{Top: 9, Bottom: 9, Left: 12, Right: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
										hint := "Escribe un mensaje (Enter para enviar)..."
										if a.editingMsgID != "" {
											hint = "Edita tu mensaje..."
										}
										ed := material.Editor(a.theme.Material, &a.composerEditor, hint)
										ed.Color = a.theme.Palette.Text
										ed.HintColor = a.theme.Palette.TextMuted
										ed.TextSize = unit.Sp(14)
										return ed.Layout(gtx)
									})
								},
							)
						}),
						layout.Rigid(layout.Spacer{Width: 8}.Layout),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							ic := a.icons.Send
							lbl := "Enviar"
							if a.editingMsgID != "" {
								ic = a.icons.Check
								lbl = "Guardar"
							}
							return iconActionButton(gtx, a.theme, &a.sendBtn, ic, lbl, true)
						}),
					)
				}))

				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
			})
		},
	)
}

package ui

import (
	"fmt"
	"image"
	"path/filepath"
	"strings"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
	"github.com/skantuz/gosapp/internal/backend"
	"github.com/skantuz/gosapp/internal/model"
	"github.com/skantuz/gosapp/internal/theme"
)

var quickReactions = [5]string{"👍", "❤️", "😂", "🔥", "🙏"}

// layoutConversation renders the active chat header, message timeline, and composer.
func (a *App) layoutConversation(gtx layout.Context, acc *accountState) layout.Dimensions {
	fillRect(gtx, gtx.Constraints.Max, a.theme.Palette.CanvasBg)

	chat, ok := acc.currentChat()
	if !ok {
		return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return drawBrandBadge(gtx, a.theme, a.icons.Chats, 56)
				}),
				layout.Rigid(layout.Spacer{Height: 12}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					h := material.H5(a.theme.Material, "Gosapp")
					h.Color = a.theme.Palette.Text
					h.Font.Weight = font.Bold
					return h.Layout(gtx)
				}),
				layout.Rigid(layout.Spacer{Height: 6}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					l := material.Body2(a.theme.Material, "Selecciona una conversación en la izquierda o crea un chat nuevo.")
					l.Color = a.theme.Palette.TextMuted
					return l.Layout(gtx)
				}),
			)
		})
	}

	if a.hdrPinBtn.Clicked(gtx) {
		acc.backend.Send(backend.CmdTogglePin{ChatID: chat.ID, Pinned: !chat.Pinned})
	}
	if a.hdrArchiveBtn.Clicked(gtx) {
		acc.backend.Send(backend.CmdToggleArchive{ChatID: chat.ID, Archived: !chat.Archived})
	}
	if a.hdrHistoryBtn.Clicked(gtx) {
		acc.backend.Send(backend.CmdFetchOlderHistory{ChatID: chat.ID})
	}
	if a.hdrExportBtn.Clicked(gtx) {
		defaultName := sanitizeFileName(chat.DisplayName()) + ".txt"
		a.exportPathEditor.SetText(filepath.Join(a.dirs.ExportsDir(), defaultName))
		a.dialog = dialogExport
	}
	if a.hdrInfoBtn.Clicked(gtx) {
		a.dialog = dialogChatInfo
	}

	msgs := acc.messages[chat.ID]

	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return a.layoutConversationHeader(gtx, chat)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return dividerH(gtx, a.theme.Palette.Border)
		}),

		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			if len(msgs) == 0 {
				return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					l := material.Body2(a.theme.Material, "Aún no hay mensajes locales en este chat.")
					l.Color = a.theme.Palette.TextMuted
					return l.Layout(gtx)
				})
			}

			a.msgList.Axis = layout.Vertical
			hasMore := acc.hasMore[chat.ID]
			totalRows := len(msgs)
			if hasMore {
				totalRows++
			}

			return material.List(a.theme.Material, &a.msgList).Layout(gtx, totalRows, func(gtx layout.Context, idx int) layout.Dimensions {
				if hasMore && idx == 0 {
					if a.loadMoreBtn.Clicked(gtx) && len(msgs) > 0 {
						first := msgs[0]
						acc.backend.Send(backend.CmdLoadMessages{
							ChatID:   chat.ID,
							BeforeTS: first.Timestamp,
							BeforeID: first.ID,
							Limit:    60,
						})
					}
					return layout.Inset{Top: 10, Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return iconActionButton(gtx, a.theme, &a.loadMoreBtn, a.icons.History, "Cargar mensajes anteriores", false)
						})
					})
				}
				msgIdx := idx
				if hasMore {
					msgIdx--
				}
				return a.layoutMessageRow(gtx, acc, chat, msgs[msgIdx])
			})
		}),

		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return dividerH(gtx, a.theme.Palette.Border)
		}),

		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return a.layoutComposer(gtx, acc, chat)
		}),
	)
}

func (a *App) layoutConversationHeader(gtx layout.Context, chat model.Chat) layout.Dimensions {
	return layout.Background{}.Layout(gtx,
		func(gtx layout.Context) layout.Dimensions {
			fillRect(gtx, gtx.Constraints.Min, a.theme.Palette.HeaderBg)
			return layout.Dimensions{Size: gtx.Constraints.Min}
		},
		func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 10, Bottom: 10, Left: 16, Right: 16}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return drawAvatar(gtx, a.theme, 38, chat.Initials(), chat.ID, false)
					}),
					layout.Rigid(layout.Spacer{Width: 12}.Layout),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								t := material.Body1(a.theme.Material, chat.DisplayName())
								t.Color = a.theme.Palette.Text
								t.Font.Weight = font.Bold
								t.MaxLines = 1
								return t.Layout(gtx)
							}),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								sub := a.chatSubtitle(chat)
								col := a.theme.Palette.TextMuted
								if chat.Activity != model.ActivityNone {
									col = a.theme.Palette.Accent
								}
								s := material.Caption(a.theme.Material, sub)
								s.Color = col
								s.MaxLines = 1
								return s.Layout(gtx)
							}),
						)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						ic := a.icons.PinOutline
						if chat.Pinned {
							ic = a.icons.Pin
						}
						return iconButton(gtx, a.theme, &a.hdrPinBtn, ic, 34, 19, chat.Pinned, a.theme.Palette.TextMuted)
					}),
					layout.Rigid(layout.Spacer{Width: 4}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return iconButton(gtx, a.theme, &a.hdrHistoryBtn, a.icons.History, 34, 19, false, a.theme.Palette.TextMuted)
					}),
					layout.Rigid(layout.Spacer{Width: 4}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return iconButton(gtx, a.theme, &a.hdrExportBtn, a.icons.Download, 34, 19, false, a.theme.Palette.TextMuted)
					}),
					layout.Rigid(layout.Spacer{Width: 4}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return iconButton(gtx, a.theme, &a.hdrInfoBtn, a.icons.Info, 34, 19, a.dialog == dialogChatInfo, a.theme.Palette.TextMuted)
					}),
				)
			})
		},
	)
}

func (a *App) chatSubtitle(chat model.Chat) string {
	switch chat.Activity {
	case model.ActivityTyping:
		if chat.Kind == model.ChatKindGroup && chat.ActivityBy != "" {
			return chat.ActivityBy + " está escribiendo..."
		}
		return "escribiendo..."
	case model.ActivityRecordingAudio:
		if chat.Kind == model.ChatKindGroup && chat.ActivityBy != "" {
			return chat.ActivityBy + " está grabando audio..."
		}
		return "grabando audio..."
	}
	if chat.Kind == model.ChatKindGroup {
		if chat.MemberCount > 0 {
			return fmt.Sprintf("Grupo · %d participantes", chat.MemberCount)
		}
		return "Grupo de WhatsApp"
	}
	if chat.Phone != "" {
		return chat.Phone
	}
	return chat.ID
}

func (a *App) layoutMessageRow(gtx layout.Context, acc *accountState, chat model.Chat, msg model.Message) layout.Dimensions {
	clk := acc.msgClickable(msg.ID)
	if clk.Clicked(gtx) && msg.Content.Kind != model.ContentDeleted {
		if a.selectedMsgID == msg.ID {
			a.selectedMsgID = ""
		} else {
			a.selectedMsgID = msg.ID
		}
	}

	isSelected := a.selectedMsgID == msg.ID
	maxBubbleW := min(gtx.Dp(540), int(float32(gtx.Constraints.Max.X)*0.76))
	if maxBubbleW < gtx.Dp(180) {
		maxBubbleW = gtx.Constraints.Max.X - gtx.Dp(24)
	}

	align := layout.W
	if msg.FromMe {
		align = layout.E
	}

	return layout.Inset{Top: 4, Bottom: 4, Left: 18, Right: 18}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return align.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Max.X = maxBubbleW
					gtx.Constraints.Min.X = 0
					return a.layoutMessageBubble(gtx, acc, chat, msg, clk, isSelected)
				})
			}),

			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if !isSelected {
					return layout.Dimensions{}
				}
				return align.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return a.layoutMessageActionBar(gtx, acc, chat, msg)
				})
			}),
		)
	})
}

func (a *App) layoutMessageBubble(gtx layout.Context, acc *accountState, chat model.Chat, msg model.Message, clk *widget.Clickable, selected bool) layout.Dimensions {
	bubbleBg := a.theme.Palette.BubbleIn
	if msg.FromMe {
		bubbleBg = a.theme.Palette.BubbleOut
	}

	return clk.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Background{}.Layout(gtx,
			func(gtx layout.Context) layout.Dimensions {
				fillRounded(gtx, gtx.Constraints.Min, 12, bubbleBg)
				if selected {
					strokeRounded(gtx, gtx.Constraints.Min, 12, 1.5, a.theme.Palette.Accent)
				}
				return layout.Dimensions{Size: gtx.Constraints.Min}
			},
			func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: 8, Bottom: 7, Left: 11, Right: 11}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					var children []layout.FlexChild

					if chat.Kind == model.ChatKindGroup && !msg.FromMe && msg.SenderName != "" {
						children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							l := material.Caption(a.theme.Material, msg.SenderName)
							l.Color = theme.AvatarColor(msg.SenderID + msg.SenderName)
							l.Font.Weight = font.Bold
							return layout.Inset{Bottom: 3}.Layout(gtx, l.Layout)
						}))
					}

					if msg.Quote != nil && msg.Quote.Preview != "" {
						children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return layout.Inset{Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
								return a.layoutQuoteBox(gtx, msg.Quote)
							})
						}))
					}

					children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return a.layoutMessageContent(gtx, acc, msg)
					}))

					// Footer: star icon, edited, timestamp, vector delivery tick
					children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Top: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							var footer []layout.FlexChild
							if msg.Starred {
								footer = append(footer,
									layout.Rigid(func(gtx layout.Context) layout.Dimensions {
										return drawIcon(gtx, a.icons.Star, 12, a.theme.Palette.Accent)
									}),
									layout.Rigid(layout.Spacer{Width: 4}.Layout),
								)
							}
							meta := formatMsgTime(msg.Timestamp)
							if msg.Edited {
								meta = "editado · " + meta
							}
							footer = append(footer, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								l := material.Caption(a.theme.Material, meta)
								l.Color = a.theme.Palette.TextMuted
								l.TextSize = unit.Sp(11)
								return l.Layout(gtx)
							}))
							if msg.FromMe && msg.Content.Kind != model.ContentDeleted {
								footer = append(footer, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									return layout.Inset{Left: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
										return a.drawDeliveryIcon(gtx, msg.Delivery)
									})
								}))
							}
							return layout.Flex{Alignment: layout.Middle, Spacing: layout.SpaceStart}.Layout(gtx, footer...)
						})
					}))

					if len(msg.Reactions) > 0 {
						children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return layout.Inset{Top: 5}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
								return a.layoutReactionsRow(gtx, msg.Reactions)
							})
						}))
					}

					return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
				})
			},
		)
	})
}

func (a *App) drawDeliveryIcon(gtx layout.Context, d model.Delivery) layout.Dimensions {
	switch d {
	case model.DeliveryPending:
		return drawIcon(gtx, a.icons.Pending, 13, a.theme.Palette.TextMuted)
	case model.DeliverySent:
		return drawIcon(gtx, a.icons.TickSingle, 14, a.theme.Palette.TextMuted)
	case model.DeliveryDelivered:
		return drawIcon(gtx, a.icons.TickDouble, 14, a.theme.Palette.TextMuted)
	case model.DeliveryRead:
		return drawIcon(gtx, a.icons.TickDouble, 14, a.theme.Palette.ReadTick)
	case model.DeliveryFailed:
		return drawIcon(gtx, a.icons.Error, 14, a.theme.Palette.Danger)
	default:
		return layout.Dimensions{}
	}
}

func (a *App) layoutQuoteBox(gtx layout.Context, q *model.Quote) layout.Dimensions {
	return layout.Background{}.Layout(gtx,
		func(gtx layout.Context) layout.Dimensions {
			fillRounded(gtx, gtx.Constraints.Min, 6, a.theme.Palette.QuoteBg)
			bar := image.Pt(gtx.Dp(3), gtx.Constraints.Min.Y)
			fillRect(gtx, bar, a.theme.Palette.Accent)
			return layout.Dimensions{Size: gtx.Constraints.Min}
		},
		func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 4, Bottom: 4, Left: 10, Right: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						who := q.SenderName
						if who == "" {
							who = "Mensaje citado"
						}
						l := material.Caption(a.theme.Material, who)
						l.Color = a.theme.Palette.Accent
						l.Font.Weight = font.SemiBold
						return l.Layout(gtx)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						l := material.Caption(a.theme.Material, q.Preview)
						l.Color = a.theme.Palette.TextMuted
						l.MaxLines = 2
						return l.Layout(gtx)
					}),
				)
			})
		},
	)
}

func (a *App) layoutMessageContent(gtx layout.Context, acc *accountState, msg model.Message) layout.Dimensions {
	switch msg.Content.Kind {
	case model.ContentDeleted:
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return drawIcon(gtx, a.icons.Delete, 15, a.theme.Palette.TextMuted)
			}),
			layout.Rigid(layout.Spacer{Width: 6}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				l := material.Body2(a.theme.Material, "Mensaje eliminado")
				l.Color = a.theme.Palette.TextMuted
				l.Font.Style = font.Italic
				return l.Layout(gtx)
			}),
		)

	case model.ContentImage:
		return a.layoutImageContent(gtx, acc, msg)

	case model.ContentDocument, model.ContentAudio, model.ContentVideo, model.ContentSticker:
		return a.layoutAttachmentCard(gtx, acc, msg)

	case model.ContentLocation:
		text := msg.Content.PlaceName
		if text == "" {
			text = "Ubicación (" + msg.Content.Text + ")"
		}
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return drawIcon(gtx, a.icons.Location, 17, a.theme.Palette.Link)
			}),
			layout.Rigid(layout.Spacer{Width: 6}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				l := material.Body2(a.theme.Material, text)
				l.Color = a.theme.Palette.Link
				return l.Layout(gtx)
			}),
		)

	default:
		return a.layoutFormattedText(gtx, msg.Content.Text)
	}
}

func (a *App) layoutImageContent(gtx layout.Context, acc *accountState, msg model.Message) layout.Dimensions {
	dlBtn := acc.dlClickable(msg.ID)
	localPath := ""
	if msg.Content.Media != nil {
		localPath = msg.Content.Media.LocalPath
	}

	if dlBtn.Clicked(gtx) {
		if localPath != "" {
			a.openExternal(localPath)
		} else {
			acc.backend.Send(backend.CmdDownloadMedia{ChatID: msg.ChatID, MessageID: msg.ID})
		}
	}

	var rows []layout.FlexChild
	if imgOp, ok := a.loadImageOp(localPath); ok {
		rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return dlBtn.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				maxW := min(gtx.Dp(320), gtx.Constraints.Max.X)
				gtx.Constraints.Max = image.Pt(maxW, gtx.Dp(220))
				im := widget.Image{Src: imgOp, Fit: widget.Contain}
				return im.Layout(gtx)
			})
		}))
	} else {
		rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return a.layoutAttachmentCard(gtx, acc, msg)
		}))
	}
	if msg.Content.Caption != "" {
		rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return a.layoutFormattedText(gtx, msg.Content.Caption)
			})
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
}

func (a *App) mediaIconFor(kind model.ContentKind) *widget.Icon {
	switch kind {
	case model.ContentAudio:
		return a.icons.Mic
	case model.ContentVideo:
		return a.icons.Video
	case model.ContentImage, model.ContentSticker:
		return a.icons.Photo
	default:
		return a.icons.Document
	}
}

func (a *App) layoutAttachmentCard(gtx layout.Context, acc *accountState, msg model.Message) layout.Dimensions {
	dlBtn := acc.dlClickable(msg.ID)
	m := msg.Content.Media
	localPath := ""
	if m != nil {
		localPath = m.LocalPath
	}

	if dlBtn.Clicked(gtx) {
		if localPath != "" {
			a.openExternal(localPath)
		} else {
			acc.backend.Send(backend.CmdDownloadMedia{ChatID: msg.ChatID, MessageID: msg.ID})
		}
	}

	title := msg.Content.PreviewText()
	sub := ""
	if m != nil {
		var parts []string
		if m.HumanSize() != "" {
			parts = append(parts, m.HumanSize())
		}
		if m.MIME != "" {
			parts = append(parts, m.MIME)
		}
		if m.DownloadErr != "" {
			parts = append(parts, "Error: "+m.DownloadErr)
		}
		sub = strings.Join(parts, " · ")
	}
	btnLbl := "Descargar"
	btnIcon := a.icons.Download
	if localPath != "" {
		btnLbl = "Abrir"
		btnIcon = a.icons.OpenExternal
	}

	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Background{}.Layout(gtx,
				func(gtx layout.Context) layout.Dimensions {
					fillRounded(gtx, gtx.Constraints.Min, 8, a.theme.Palette.QuoteBg)
					return layout.Dimensions{Size: gtx.Constraints.Min}
				},
				func(gtx layout.Context) layout.Dimensions {
					return layout.UniformInset(10).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Alignment: layout.Middle, Spacing: layout.SpaceBetween}.Layout(gtx,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return drawIcon(gtx, a.mediaIconFor(msg.Content.Kind), 22, a.theme.Palette.Accent)
							}),
							layout.Rigid(layout.Spacer{Width: 10}.Layout),
							layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
								return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
									layout.Rigid(func(gtx layout.Context) layout.Dimensions {
										l := material.Body2(a.theme.Material, title)
										l.Color = a.theme.Palette.Text
										l.Font.Weight = font.SemiBold
										l.MaxLines = 2
										return l.Layout(gtx)
									}),
									layout.Rigid(func(gtx layout.Context) layout.Dimensions {
										if sub == "" {
											return layout.Dimensions{}
										}
										l := material.Caption(a.theme.Material, sub)
										l.Color = a.theme.Palette.TextMuted
										l.MaxLines = 1
										return l.Layout(gtx)
									}),
								)
							}),
							layout.Rigid(layout.Spacer{Width: 10}.Layout),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return iconPillButton(gtx, a.theme, dlBtn, btnIcon, btnLbl, localPath == "", a.theme.Palette.SurfaceHover, a.theme.Palette.Text)
							}),
						)
					})
				},
			)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if msg.Content.Caption == "" {
				return layout.Dimensions{}
			}
			return layout.Inset{Top: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return a.layoutFormattedText(gtx, msg.Content.Caption)
			})
		}),
	)
}

func (a *App) layoutFormattedText(gtx layout.Context, body string) layout.Dimensions {
	spans := model.ParseMarkup(body)
	if len(spans) == 0 {
		return layout.Dimensions{}
	}
	if len(spans) == 1 && spans[0].Style == model.StylePlain {
		l := material.Body2(a.theme.Material, spans[0].Text)
		l.Color = a.theme.Palette.Text
		l.TextSize = unit.Sp(14)
		return l.Layout(gtx)
	}

	var rows []layout.FlexChild
	var inlineBuf strings.Builder
	flushInline := func() {
		if inlineBuf.Len() == 0 {
			return
		}
		txt := inlineBuf.String()
		inlineBuf.Reset()
		rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			l := material.Body2(a.theme.Material, txt)
			l.Color = a.theme.Palette.Text
			l.TextSize = unit.Sp(14)
			return l.Layout(gtx)
		}))
	}

	for _, sp := range spans {
		switch sp.Style {
		case model.StyleCodeBlock:
			flushInline()
			codeText := strings.TrimSpace(sp.Text)
			rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: 4, Bottom: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Background{}.Layout(gtx,
						func(gtx layout.Context) layout.Dimensions {
							fillRounded(gtx, gtx.Constraints.Min, 6, a.theme.Palette.QuoteBg)
							return layout.Dimensions{Size: gtx.Constraints.Min}
						},
						func(gtx layout.Context) layout.Dimensions {
							return layout.UniformInset(8).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
								l := material.Body2(a.theme.Material, codeText)
								l.Color = a.theme.Palette.Accent
								l.Font.Typeface = "Go Mono"
								l.TextSize = unit.Sp(12.5)
								return l.Layout(gtx)
							})
						},
					)
				})
			}))
		case model.StyleCode:
			inlineBuf.WriteString("`")
			inlineBuf.WriteString(sp.Text)
			inlineBuf.WriteString("`")
		case model.StyleStrike:
			inlineBuf.WriteString("~")
			inlineBuf.WriteString(sp.Text)
			inlineBuf.WriteString("~")
		default:
			inlineBuf.WriteString(sp.Text)
		}
	}
	flushInline()

	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
}

func (a *App) layoutReactionsRow(gtx layout.Context, reactions []model.Reaction) layout.Dimensions {
	counts := make(map[string]int)
	var order []string
	for _, r := range reactions {
		if _, ok := counts[r.Emoji]; !ok {
			order = append(order, r.Emoji)
		}
		counts[r.Emoji]++
	}
	var pills []layout.FlexChild
	for _, emoji := range order {
		lbl := emoji
		if counts[emoji] > 1 {
			lbl = fmt.Sprintf("%s %d", emoji, counts[emoji])
		}
		txt := lbl
		pills = append(pills, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Right: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Background{}.Layout(gtx,
					func(gtx layout.Context) layout.Dimensions {
						fillRounded(gtx, gtx.Constraints.Min, 10, a.theme.Palette.ReactionBg)
						return layout.Dimensions{Size: gtx.Constraints.Min}
					},
					func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Top: 2, Bottom: 2, Left: 7, Right: 7}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							l := material.Caption(a.theme.Material, txt)
							l.Color = a.theme.Palette.Text
							return l.Layout(gtx)
						})
					},
				)
			})
		}))
	}
	return layout.Flex{Axis: layout.Horizontal}.Layout(gtx, pills...)
}

func (a *App) layoutMessageActionBar(gtx layout.Context, acc *accountState, chat model.Chat, msg model.Message) layout.Dimensions {
	if a.actReplyBtn.Clicked(gtx) {
		a.editingMsgID = ""
		a.replyTo = &model.Quote{
			MessageID:  msg.ID,
			SenderID:   msg.SenderID,
			SenderName: msg.SenderName,
			Preview:    msg.Content.PreviewText(),
		}
		a.selectedMsgID = ""
	}
	if a.actEditBtn.Clicked(gtx) && msg.FromMe && msg.Content.Kind == model.ContentText {
		a.replyTo = nil
		a.editingMsgID = msg.ID
		a.composerEditor.SetText(msg.Content.Text)
		a.selectedMsgID = ""
	}
	if a.actStarBtn.Clicked(gtx) {
		acc.backend.Send(backend.CmdToggleStar{ChatID: chat.ID, MessageID: msg.ID})
		a.selectedMsgID = ""
	}
	if a.actDeleteMeBtn.Clicked(gtx) {
		acc.backend.Send(backend.CmdDeleteMessage{ChatID: chat.ID, MessageID: msg.ID, SenderID: msg.SenderID, ForEveryone: false})
		a.selectedMsgID = ""
	}
	if a.actDeleteAllBtn.Clicked(gtx) && msg.FromMe {
		acc.backend.Send(backend.CmdDeleteMessage{ChatID: chat.ID, MessageID: msg.ID, SenderID: msg.SenderID, ForEveryone: true})
		a.selectedMsgID = ""
	}
	if a.actCloseBarBtn.Clicked(gtx) {
		a.selectedMsgID = ""
	}
	for i := range quickReactions {
		if a.actQuickReacts[i].Clicked(gtx) {
			acc.backend.Send(backend.CmdReactMessage{
				ChatID:    chat.ID,
				MessageID: msg.ID,
				SenderID:  msg.SenderID,
				Emoji:     quickReactions[i],
			})
			a.selectedMsgID = ""
		}
	}

	return layout.Inset{Top: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Background{}.Layout(gtx,
			func(gtx layout.Context) layout.Dimensions {
				fillRounded(gtx, gtx.Constraints.Min, 10, a.theme.Palette.SurfaceBg)
				strokeRounded(gtx, gtx.Constraints.Min, 10, 1, a.theme.Palette.Border)
				return layout.Dimensions{Size: gtx.Constraints.Min}
			},
			func(gtx layout.Context) layout.Dimensions {
				return layout.UniformInset(6).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					var items []layout.FlexChild
					for i := range quickReactions {
						idx := i
						items = append(items, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return pillButton(gtx, a.theme, &a.actQuickReacts[idx], quickReactions[idx], false, a.theme.Palette.HeaderBg, a.theme.Palette.Text)
						}))
						items = append(items, layout.Rigid(layout.Spacer{Width: 4}.Layout))
					}
					items = append(items,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return iconPillButton(gtx, a.theme, &a.actReplyBtn, a.icons.Reply, "Responder", false, a.theme.Palette.HeaderBg, a.theme.Palette.Text)
						}),
						layout.Rigid(layout.Spacer{Width: 4}.Layout),
					)
					if msg.FromMe && msg.Content.Kind == model.ContentText {
						items = append(items,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return iconPillButton(gtx, a.theme, &a.actEditBtn, a.icons.Edit, "Editar", false, a.theme.Palette.HeaderBg, a.theme.Palette.Text)
							}),
							layout.Rigid(layout.Spacer{Width: 4}.Layout),
						)
					}
					starIcon := a.icons.StarBorder
					if msg.Starred {
						starIcon = a.icons.Star
					}
					items = append(items,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return iconButton(gtx, a.theme, &a.actStarBtn, starIcon, 28, 16, msg.Starred, a.theme.Palette.TextMuted)
						}),
						layout.Rigid(layout.Spacer{Width: 4}.Layout),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return iconPillButton(gtx, a.theme, &a.actDeleteMeBtn, a.icons.Delete, "Mí", false, a.theme.Palette.HeaderBg, a.theme.Palette.Danger)
						}),
					)
					if msg.FromMe {
						items = append(items,
							layout.Rigid(layout.Spacer{Width: 4}.Layout),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return iconPillButton(gtx, a.theme, &a.actDeleteAllBtn, a.icons.DeleteForever, "Todos", false, a.theme.Palette.HeaderBg, a.theme.Palette.Danger)
							}),
						)
					}
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, items...)
				})
			},
		)
	})
}

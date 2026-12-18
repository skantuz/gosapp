package ui

import (
	"fmt"
	"image"
	"strings"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
	"github.com/skantuz/gosapp/internal/backend"
	"github.com/skantuz/gosapp/internal/model"
)

// layoutChatList draws the left chat sidebar: header, search input, filter chips, and chat rows.
func (a *App) layoutChatList(gtx layout.Context, acc *accountState) layout.Dimensions {
	sideW := gtx.Dp(320)
	if gtx.Constraints.Max.X < gtx.Dp(760) {
		sideW = min(gtx.Dp(260), gtx.Constraints.Max.X/2)
	}
	gtx.Constraints.Min.X = sideW
	gtx.Constraints.Max.X = sideW
	fillRect(gtx, image.Pt(sideW, gtx.Constraints.Max.Y), a.theme.Palette.SidebarBg)

	for {
		ev, ok := a.searchEditor.Update(gtx)
		if !ok {
			break
		}
		if _, changed := ev.(widget.ChangeEvent); changed {
			q := strings.TrimSpace(a.searchEditor.Text())
			if q != a.lastSearchQuery {
				a.lastSearchQuery = q
				acc.backend.Send(backend.CmdRefreshChats{Filter: a.activeFilter, Query: q})
				if len(q) >= 2 {
					acc.backend.Send(backend.CmdSearchMessages{Query: q})
				} else {
					acc.searchHits = nil
				}
			}
		}
	}

	if a.chipAll.Clicked(gtx) {
		a.navTab = navChats
		a.activeFilter = model.FilterAll
		a.refreshActiveChats()
	}
	if a.chipUnread.Clicked(gtx) {
		a.navTab = navChats
		a.activeFilter = model.FilterUnread
		a.refreshActiveChats()
	}
	if a.chipGroups.Clicked(gtx) {
		a.navTab = navChats
		a.activeFilter = model.FilterGroups
		a.refreshActiveChats()
	}
	if a.chipArchived.Clicked(gtx) {
		a.navTab = navArchived
		a.activeFilter = model.FilterArchived
		a.refreshActiveChats()
	}

	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		// Sidebar Header
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			title := "Gosapp"
			if a.navTab == navArchived {
				title = "Archivados"
			} else if a.navTab == navStarred {
				title = "Destacados"
			}
			return layout.Inset{Top: 14, Bottom: 10, Left: 16, Right: 16}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Alignment: layout.Middle, Spacing: layout.SpaceBetween}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						h := material.H6(a.theme.Material, title)
						h.Color = a.theme.Palette.Text
						h.Font.Weight = font.Bold
						return h.Layout(gtx)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						badge := a.statusShortLabel(acc.status.Phase)
						col := a.theme.Palette.TextMuted
						if acc.status.Phase == model.LinkConnected {
							col = a.theme.Palette.Accent
						} else if acc.status.Phase == model.LinkFailed || acc.status.Phase == model.LinkLoggedOut {
							col = a.theme.Palette.Danger
						}
						return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								dot := image.Pt(gtx.Dp(7), gtx.Dp(7))
								fillRounded(gtx, dot, 4, col)
								return layout.Dimensions{Size: dot}
							}),
							layout.Rigid(layout.Spacer{Width: 6}.Layout),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								l := material.Caption(a.theme.Material, badge)
								l.Color = col
								l.Font.Weight = font.SemiBold
								return l.Layout(gtx)
							}),
						)
					}),
				)
			})
		}),

		// Search box with vector search icon
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 12, Right: 12, Bottom: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Background{}.Layout(gtx,
					func(gtx layout.Context) layout.Dimensions {
						fillRounded(gtx, gtx.Constraints.Min, 10, a.theme.Palette.InputBg)
						return layout.Dimensions{Size: gtx.Constraints.Min}
					},
					func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Top: 7, Bottom: 7, Left: 10, Right: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									return drawIcon(gtx, a.icons.Search, 16, a.theme.Palette.TextMuted)
								}),
								layout.Rigid(layout.Spacer{Width: 8}.Layout),
								layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
									ed := material.Editor(a.theme.Material, &a.searchEditor, "Buscar chats o mensajes...")
									ed.Color = a.theme.Palette.Text
									ed.HintColor = a.theme.Palette.TextMuted
									ed.TextSize = unit.Sp(13)
									return ed.Layout(gtx)
								}),
							)
						})
					},
				)
			})
		}),

		// Filter chips
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if a.navTab == navStarred {
				return layout.Dimensions{}
			}
			return layout.Inset{Left: 12, Right: 12, Bottom: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Spacing: layout.SpaceEnd}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return pillButton(gtx, a.theme, &a.chipAll, "Todos", a.activeFilter == model.FilterAll, a.theme.Palette.SurfaceBg, a.theme.Palette.TextMuted)
					}),
					layout.Rigid(layout.Spacer{Width: 6}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return pillButton(gtx, a.theme, &a.chipUnread, "No leídos", a.activeFilter == model.FilterUnread, a.theme.Palette.SurfaceBg, a.theme.Palette.TextMuted)
					}),
					layout.Rigid(layout.Spacer{Width: 6}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return pillButton(gtx, a.theme, &a.chipGroups, "Grupos", a.activeFilter == model.FilterGroups, a.theme.Palette.SurfaceBg, a.theme.Palette.TextMuted)
					}),
					layout.Rigid(layout.Spacer{Width: 6}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return pillButton(gtx, a.theme, &a.chipArchived, "Archiv.", a.activeFilter == model.FilterArchived, a.theme.Palette.SurfaceBg, a.theme.Palette.TextMuted)
					}),
				)
			})
		}),

		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return dividerH(gtx, a.theme.Palette.Border)
		}),

		// List body
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			if a.navTab == navStarred {
				return a.layoutStarredList(gtx, acc)
			}
			if strings.TrimSpace(a.lastSearchQuery) != "" && len(acc.searchHits) > 0 && len(acc.chats) == 0 {
				return a.layoutSearchHitsList(gtx, acc)
			}
			if len(acc.chats) == 0 {
				return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					l := material.Body2(a.theme.Material, "No hay chats para mostrar")
					l.Color = a.theme.Palette.TextMuted
					return l.Layout(gtx)
				})
			}

			a.chatList.Axis = layout.Vertical
			return material.List(a.theme.Material, &a.chatList).Layout(gtx, len(acc.chats), func(gtx layout.Context, i int) layout.Dimensions {
				c := acc.chats[i]
				clk := acc.chatClickable(c.ID)
				if clk.Clicked(gtx) {
					a.selectChat(acc, c.ID)
				}
				return a.layoutChatRow(gtx, c, clk, acc.selectedChat == c.ID)
			})
		}),
	)
}

func (a *App) layoutChatRow(gtx layout.Context, c model.Chat, clk *widget.Clickable, selected bool) layout.Dimensions {
	return clk.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		bg := a.theme.Palette.SidebarBg
		if selected {
			bg = a.theme.Palette.SelectedBg
		} else if clk.Hovered() {
			bg = a.theme.Palette.SurfaceHover
		}
		return layout.Background{}.Layout(gtx,
			func(gtx layout.Context) layout.Dimensions {
				fillRect(gtx, gtx.Constraints.Min, bg)
				return layout.Dimensions{Size: gtx.Constraints.Min}
			},
			func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: 10, Bottom: 10, Left: 12, Right: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return drawAvatar(gtx, a.theme, 42, c.Initials(), c.ID, false)
						}),
						layout.Rigid(layout.Spacer{Width: 12}.Layout),
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
								// Top row: name + pin + time
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									return layout.Flex{Alignment: layout.Middle, Spacing: layout.SpaceBetween}.Layout(gtx,
										layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
											l := material.Body1(a.theme.Material, c.DisplayName())
											l.Color = a.theme.Palette.Text
											l.TextSize = unit.Sp(14)
											l.MaxLines = 1
											l.Font.Weight = font.SemiBold
											return l.Layout(gtx)
										}),
										layout.Rigid(func(gtx layout.Context) layout.Dimensions {
											if !c.Pinned {
												return layout.Dimensions{}
											}
											return layout.Inset{Left: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
												return drawIcon(gtx, a.icons.Pin, 13, a.theme.Palette.Accent)
											})
										}),
										layout.Rigid(layout.Spacer{Width: 6}.Layout),
										layout.Rigid(func(gtx layout.Context) layout.Dimensions {
											ts := material.Caption(a.theme.Material, formatChatTime(c.LastTimestamp))
											ts.Color = a.theme.Palette.TextMuted
											if c.UnreadCount > 0 {
												ts.Color = a.theme.Palette.Accent
											}
											return ts.Layout(gtx)
										}),
									)
								}),
								layout.Rigid(layout.Spacer{Height: 3}.Layout),
								// Bottom row: preview/activity + mute/unread badge
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									return layout.Flex{Alignment: layout.Middle, Spacing: layout.SpaceBetween}.Layout(gtx,
										layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
											preview := c.LastMessage
											col := a.theme.Palette.TextMuted
											if c.Activity == model.ActivityTyping {
												preview = "Escribiendo..."
												col = a.theme.Palette.Accent
											} else if c.Activity == model.ActivityRecordingAudio {
												preview = "Grabando audio..."
												col = a.theme.Palette.Accent
											} else if c.LastFromMe && preview != "" {
												preview = "Tú: " + preview
											}
											l := material.Body2(a.theme.Material, preview)
											l.Color = col
											l.TextSize = unit.Sp(12.5)
											l.MaxLines = 1
											return l.Layout(gtx)
										}),
										layout.Rigid(func(gtx layout.Context) layout.Dimensions {
											if c.UnreadCount <= 0 {
												if c.Muted {
													return layout.Inset{Left: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
														return drawIcon(gtx, a.icons.Muted, 14, a.theme.Palette.TextMuted)
													})
												}
												return layout.Dimensions{}
											}
											return layout.Inset{Left: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
												return layout.Background{}.Layout(gtx,
													func(gtx layout.Context) layout.Dimensions {
														fillRounded(gtx, gtx.Constraints.Min, 10, a.theme.Palette.UnreadBadge)
														return layout.Dimensions{Size: gtx.Constraints.Min}
													},
													func(gtx layout.Context) layout.Dimensions {
														return layout.Inset{Top: 2, Bottom: 2, Left: 7, Right: 7}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
															cnt := material.Caption(a.theme.Material, fmt.Sprintf("%d", c.UnreadCount))
															cnt.Color = a.theme.Palette.UnreadBadgeFg
															cnt.Font.Weight = font.Bold
															return cnt.Layout(gtx)
														})
													},
												)
											})
										}),
									)
								}),
							)
						}),
					)
				})
			},
		)
	})
}

func (a *App) layoutSearchHitsList(gtx layout.Context, acc *accountState) layout.Dimensions {
	a.searchHitsList.Axis = layout.Vertical
	return material.List(a.theme.Material, &a.searchHitsList).Layout(gtx, len(acc.searchHits), func(gtx layout.Context, i int) layout.Dimensions {
		hit := acc.searchHits[i]
		clk := acc.hitClickable(hit.Message.ID)
		if clk.Clicked(gtx) {
			a.selectChat(acc, hit.ChatID)
		}
		return clk.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 8, Bottom: 8, Left: 12, Right: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						l := material.Body2(a.theme.Material, hit.ChatName)
						l.Color = a.theme.Palette.Accent
						l.Font.Weight = font.SemiBold
						return l.Layout(gtx)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						l := material.Body2(a.theme.Material, hit.Message.Content.PreviewText())
						l.Color = a.theme.Palette.Text
						l.MaxLines = 2
						return l.Layout(gtx)
					}),
				)
			})
		})
	})
}

func (a *App) layoutStarredList(gtx layout.Context, acc *accountState) layout.Dimensions {
	if len(acc.starred) == 0 {
		return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			l := material.Body2(a.theme.Material, "No hay mensajes destacados")
			l.Color = a.theme.Palette.TextMuted
			return l.Layout(gtx)
		})
	}
	a.starredList.Axis = layout.Vertical
	return material.List(a.theme.Material, &a.starredList).Layout(gtx, len(acc.starred), func(gtx layout.Context, i int) layout.Dimensions {
		m := acc.starred[i]
		clk := acc.hitClickable("star:" + m.ID)
		if clk.Clicked(gtx) {
			a.navTab = navChats
			a.selectChat(acc, m.ChatID)
		}
		return clk.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 8, Bottom: 8, Left: 12, Right: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return drawIcon(gtx, a.icons.Star, 13, a.theme.Palette.Accent)
							}),
							layout.Rigid(layout.Spacer{Width: 4}.Layout),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								l := material.Caption(a.theme.Material, m.SenderName+" · "+formatChatTime(m.Timestamp))
								l.Color = a.theme.Palette.Accent
								return l.Layout(gtx)
							}),
						)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						l := material.Body2(a.theme.Material, m.Content.PreviewText())
						l.Color = a.theme.Palette.Text
						l.MaxLines = 2
						return l.Layout(gtx)
					}),
				)
			})
		})
	})
}

func (a *App) statusShortLabel(p model.LinkPhase) string {
	switch p {
	case model.LinkConnected:
		return "En línea"
	case model.LinkConnecting, model.LinkStarting:
		return "Conectando"
	case model.LinkDisconnected:
		return "Reconectando"
	case model.LinkUnlinked:
		return "Sin vincular"
	case model.LinkLoggedOut:
		return "Desvinculado"
	default:
		return "Error"
	}
}

package ui

import (
	"image"
	"image/color"

	"gioui.org/layout"
	"gioui.org/widget"
)

// layoutRail renders the 60dp left navigation rail with crisp GPU vector icons.
func (a *App) layoutRail(gtx layout.Context) layout.Dimensions {
	railW := gtx.Dp(60)
	gtx.Constraints.Min.X = railW
	gtx.Constraints.Max.X = railW
	size := image.Pt(railW, gtx.Constraints.Max.Y)
	fillRect(gtx, size, a.theme.Palette.RailBg)

	if a.railChatsBtn.Clicked(gtx) {
		a.navTab = navChats
		a.activeFilter = "all"
		a.refreshActiveChats()
	}
	if a.railArchivedBtn.Clicked(gtx) {
		a.navTab = navArchived
		a.activeFilter = "archived"
		a.refreshActiveChats()
	}
	if a.railStarredBtn.Clicked(gtx) {
		a.navTab = navStarred
	}
	if a.railNewChatBtn.Clicked(gtx) {
		a.dialog = dialogNewChat
		a.newChatPhone.SetText("")
		a.newChatName.SetText("")
	}
	if a.railThemeBtn.Clicked(gtx) {
		a.cycleTheme()
	}
	if a.railSettingsBtn.Clicked(gtx) {
		a.dialog = dialogSettings
	}
	if a.railAccountBtn.Clicked(gtx) {
		a.dialog = dialogAccounts
	}

	otherUnread := a.otherAccountsHaveUnread()
	activeAcc := a.activeAccount()
	initials := "GS"
	if activeAcc != nil {
		initials = activeAcc.initials()
	}

	return layout.Inset{Top: 12, Bottom: 12, Left: 6, Right: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
			// Gosapp brand emblem
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return drawBrandBadge(gtx, a.theme, a.icons.Chats, 36)
			}),
			layout.Rigid(layout.Spacer{Height: 14}.Layout),

			// Primary navigation icons
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return a.railIconItem(gtx, &a.railChatsBtn, a.icons.Chats, a.navTab == navChats)
			}),
			layout.Rigid(layout.Spacer{Height: 6}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return a.railIconItem(gtx, &a.railArchivedBtn, a.icons.Archive, a.navTab == navArchived)
			}),
			layout.Rigid(layout.Spacer{Height: 6}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				ic := a.icons.StarBorder
				if a.navTab == navStarred {
					ic = a.icons.Star
				}
				return a.railIconItem(gtx, &a.railStarredBtn, ic, a.navTab == navStarred)
			}),
			layout.Rigid(layout.Spacer{Height: 6}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return a.railIconItem(gtx, &a.railNewChatBtn, a.icons.NewChat, a.dialog == dialogNewChat)
			}),

			// Flexible spacer
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return layout.Dimensions{Size: image.Pt(1, gtx.Constraints.Max.Y)}
			}),

			// Bottom controls: theme, settings, account avatar
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return a.railIconItem(gtx, &a.railThemeBtn, a.icons.Theme, false)
			}),
			layout.Rigid(layout.Spacer{Height: 6}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return a.railIconItem(gtx, &a.railSettingsBtn, a.icons.Settings, a.dialog == dialogSettings)
			}),
			layout.Rigid(layout.Spacer{Height: 10}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return a.railAccountBtn.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return drawAvatar(gtx, a.theme, 36, initials, a.activeID.String(), otherUnread)
				})
			}),
		)
	})
}

func (a *App) railIconItem(gtx layout.Context, btn *widget.Clickable, ic *widget.Icon, active bool) layout.Dimensions {
	sz := gtx.Dp(42)
	return btn.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints = layout.Exact(image.Pt(sz, sz))
		bg := color.NRGBA{}
		fg := a.theme.Palette.TextMuted
		if active {
			bg = a.theme.Palette.SelectedBg
			fg = a.theme.Palette.Accent
		} else if btn.Hovered() {
			bg = a.theme.Palette.SurfaceHover
			fg = a.theme.Palette.Text
		}
		if bg.A > 0 {
			fillRounded(gtx, image.Pt(sz, sz), 11, bg)
		}
		if active {
			// Crisp left active pill indicator
			ind := image.Pt(gtx.Dp(3), gtx.Dp(18))
			gtxInd := gtx
			gtxInd.Constraints = layout.Exact(image.Pt(sz, sz))
			layout.W.Layout(gtxInd, func(gtx layout.Context) layout.Dimensions {
				fillRounded(gtx, ind, 2, a.theme.Palette.Accent)
				return layout.Dimensions{Size: ind}
			})
		}
		return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return drawIcon(gtx, ic, 22, fg)
		})
	})
}

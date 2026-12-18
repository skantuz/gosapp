package ui

import (
	"image"
	"image/color"

	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"
	mdicons "golang.org/x/exp/shiny/materialdesign/icons"
)

// IconSet holds pre-decoded vector IconVG icons rendered natively on the GPU.
type IconSet struct {
	Chats          *widget.Icon
	Archive        *widget.Icon
	Unarchive      *widget.Icon
	Star           *widget.Icon
	StarBorder     *widget.Icon
	NewChat        *widget.Icon
	Add            *widget.Icon
	Theme          *widget.Icon
	Settings       *widget.Icon
	Search         *widget.Icon
	Pin            *widget.Icon
	PinOutline     *widget.Icon
	History        *widget.Icon
	Download       *widget.Icon
	OpenExternal   *widget.Icon
	Info           *widget.Icon
	Emoji          *widget.Icon
	Attach         *widget.Icon
	Send           *widget.Icon
	Close          *widget.Icon
	Check          *widget.Icon
	Reply          *widget.Icon
	Edit           *widget.Icon
	Delete         *widget.Icon
	DeleteForever  *widget.Icon
	TickSingle     *widget.Icon
	TickDouble     *widget.Icon
	Pending        *widget.Icon
	Error          *widget.Icon
	Muted          *widget.Icon
	Unmuted        *widget.Icon
	Mic            *widget.Icon
	Photo          *widget.Icon
	Video          *widget.Icon
	Document       *widget.Icon
	Location       *widget.Icon
	Phone          *widget.Icon
	QRCode         *widget.Icon
	Logout         *widget.Icon
	Refresh        *widget.Icon
	Group          *widget.Icon
	CheckCircle    *widget.Icon
}

func mustIcon(data []byte) *widget.Icon {
	ic, err := widget.NewIcon(data)
	if err != nil {
		panic(err)
	}
	return ic
}

// NewIconSet decodes Gosapp's vector icon catalog once at startup.
func NewIconSet() *IconSet {
	return &IconSet{
		Chats:         mustIcon(mdicons.CommunicationForum),
		Archive:       mustIcon(mdicons.ContentArchive),
		Unarchive:     mustIcon(mdicons.ContentUnarchive),
		Star:          mustIcon(mdicons.ToggleStar),
		StarBorder:    mustIcon(mdicons.ToggleStarBorder),
		NewChat:       mustIcon(mdicons.SocialPersonAdd),
		Add:           mustIcon(mdicons.ContentAdd),
		Theme:         mustIcon(mdicons.ImageBrightness6),
		Settings:      mustIcon(mdicons.ActionSettings),
		Search:        mustIcon(mdicons.ActionSearch),
		Pin:           mustIcon(mdicons.ActionBookmark),
		PinOutline:    mustIcon(mdicons.ActionBookmarkBorder),
		History:       mustIcon(mdicons.ActionHistory),
		Download:      mustIcon(mdicons.FileFileDownload),
		OpenExternal:  mustIcon(mdicons.ActionOpenInNew),
		Info:          mustIcon(mdicons.ActionInfoOutline),
		Emoji:         mustIcon(mdicons.SocialMood),
		Attach:        mustIcon(mdicons.EditorAttachFile),
		Send:          mustIcon(mdicons.ContentSend),
		Close:         mustIcon(mdicons.NavigationClose),
		Check:         mustIcon(mdicons.NavigationCheck),
		Reply:         mustIcon(mdicons.ContentReply),
		Edit:          mustIcon(mdicons.EditorModeEdit),
		Delete:        mustIcon(mdicons.ActionDelete),
		DeleteForever: mustIcon(mdicons.ActionDeleteForever),
		TickSingle:    mustIcon(mdicons.ActionDone),
		TickDouble:    mustIcon(mdicons.ActionDoneAll),
		Pending:       mustIcon(mdicons.ActionSchedule),
		Error:         mustIcon(mdicons.AlertErrorOutline),
		Muted:         mustIcon(mdicons.AVVolumeOff),
		Unmuted:       mustIcon(mdicons.AVVolumeUp),
		Mic:           mustIcon(mdicons.AVMic),
		Photo:         mustIcon(mdicons.ImagePhoto),
		Video:         mustIcon(mdicons.AVVideocam),
		Document:      mustIcon(mdicons.EditorInsertDriveFile),
		Location:      mustIcon(mdicons.CommunicationLocationOn),
		Phone:         mustIcon(mdicons.CommunicationPhone),
		QRCode:        mustIcon(mdicons.ImageCenterFocusStrong),
		Logout:        mustIcon(mdicons.ActionExitToApp),
		Refresh:       mustIcon(mdicons.NavigationRefresh),
		Group:         mustIcon(mdicons.SocialGroup),
		CheckCircle:   mustIcon(mdicons.ActionCheckCircle),
	}
}

// drawIcon renders a vector icon at an exact square sizeDp with tint color.
func drawIcon(gtx layout.Context, ic *widget.Icon, sizeDp unit.Dp, col color.NRGBA) layout.Dimensions {
	if ic == nil {
		return layout.Dimensions{}
	}
	sz := gtx.Dp(sizeDp)
	gtx.Constraints = layout.Exact(image.Pt(sz, sz))
	return ic.Layout(gtx, col)
}

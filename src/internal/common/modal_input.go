package common

import (
	"fmt"
	"image/color"

	"charm.land/bubbles/v2/textinput"
	"charm.land/lipgloss/v2"
)

const (
	modalInputBlurredMix = 0.16
	modalInputFocusedMix = 0.28
)

// blendColors moves from towards to by the given ratio, so the result is a bit different from from
func blendColors(from, to color.Color, ratio float64) color.Color {
	const maxChannel = 0xffff
	r1, g1, b1, _ := from.RGBA()
	r2, g2, b2, _ := to.RGBA()
	mix := func(a, b uint32) uint32 {
		return uint32(float64(a)+(float64(b)-float64(a))*ratio) * 0xff / maxChannel
	}
	return lipgloss.Color(fmt.Sprintf("#%02x%02x%02x", mix(r1, r2), mix(g1, g2), mix(b1, b2)))
}

// ModalInputStyle is the style of the text inputs in dialogs. They have their own background,
// and the focused input is highlighted more.
func ModalInputStyle(focused bool) lipgloss.Style {
	if ModalBGColor == nil || ModalFGColor == nil {
		return ModalStyle
	}
	if focused {
		return lipgloss.NewStyle().Foreground(ModalTitleStyle.GetForeground()).Bold(true).
			Background(blendColors(ModalBGColor, ModalFGColor, modalInputFocusedMix))
	}
	return lipgloss.NewStyle().Foreground(ModalFGColor).
		Background(blendColors(ModalBGColor, ModalFGColor, modalInputBlurredMix))
}

// RenderModalInput draws the input on its own background, the focused one is highlighted.
// The virtual cursor is off, so the focus is only shown by the colors.
func RenderModalInput(in *textinput.Model, focused bool, sel *InputSelection, width int) string {
	style := ModalInputStyle(focused)
	styles := in.Styles()
	styles.Focused.Text, styles.Blurred.Text = style, style
	styles.Focused.Placeholder, styles.Blurred.Placeholder = style.Faint(true), style.Faint(true)
	in.SetStyles(styles)
	in.SetWidth(width)
	if focused && sel.Active {
		runes := []rune(in.Value())
		end := min(sel.End, len(runes))
		return style.Width(width).Render(RenameSelectionStyle.Render(string(runes[:end])) +
			style.Render(string(runes[end:])))
	}
	return style.Width(width).Render(ViewInput(*in))
}

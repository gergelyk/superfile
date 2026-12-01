package common

import (
	"errors"
	"fmt"
	"image/color"
	"io"
	"log/slog"
	"math"
	"os"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/yorukot/superfile/src/config/icon"
	"github.com/yorukot/superfile/src/pkg/utils"
)

// Size calculation constants
const (
	KilobyteSize      = 1000 // SI decimal unit
	KibibyteSize      = 1024 // Binary unit
	DefaultBufferSize = 1024 // Default buffer size for string operations
	NonBreakingSpace  = 0xa0 // Unicode non-breaking space
	EscapeChar        = 0x1b // ANSI escape character
	ASCIIMax          = 0x7f // Maximum ASCII character value
)

// TODO: This has a bug. Remove its usage. Remove all custom truncation
// And audit and evaluate any problem
// The logic truncates to maxChars - len(tails) first, then checks if truncation occurred. This means:
// - "Hello" with maxChars=5 gets truncated to 2 chars (5-3=2), producing "He..."
// - "Hello" with maxChars=6 gets truncated to 3 chars (6-3=3), producing "Hel..."
// Both cases are wrong - "Hello" fits within 5 and 6 characters, so it shouldn't be truncated at all.
func TruncateText(text string, maxChars int, tails string) string {
	truncatedText := ansi.Truncate(text, maxChars-len(tails), "")
	if text != truncatedText {
		return truncatedText + tails
	}

	return text
}

func TruncateTextBeginning(text string, maxChars int, tails string) string {
	if ansi.StringWidth(text) <= maxChars {
		return text
	}

	truncatedRunes := []rune(text)

	truncatedWidth := ansi.StringWidth(string(truncatedRunes))

	for truncatedWidth > maxChars {
		truncatedRunes = truncatedRunes[1:]
		truncatedWidth = ansi.StringWidth(string(truncatedRunes))
	}

	if len(truncatedRunes) > len(tails) {
		truncatedRunes = append([]rune(tails), truncatedRunes[len(tails):]...)
	}

	return string(truncatedRunes)
}

func TruncateMiddleText(text string, maxChars int, tails string) string {
	if utf8.RuneCountInString(text) <= maxChars {
		return text
	}

	//nolint:mnd // standard halving for center truncation
	halfEllipsisLength := (maxChars - 3) / 2
	// TODO : Use ansi.Substring to correctly handle ANSI escape codes
	truncatedText := text[:halfEllipsisLength] + tails + text[utf8.RuneCountInString(text)-halfEllipsisLength:]

	return truncatedText
}

const ignoredDimMix = 0.7

// dimToward moves the color most of the way to the background, for the items that git ignores
func dimToward(fg, bg color.Color) color.Color {
	if bg == nil {
		return fg
	}
	if _, none := fg.(lipgloss.NoColor); none || fg == nil {
		fg = lipgloss.Color(Theme.FilePanelFG)
	}
	return blendColors(fg, bg, ignoredDimMix)
}

// DirKind tells what a directory contains, which changes its icon
type DirKind int

const (
	DirKindNone DirKind = iota
	// DirKindRepo is a directory with .git
	DirKindRepo
)

const (
	vividSaturation = 0.55
	vividMinLight   = 0.5
	vividMaxLight   = 0.6
)

// vividColor returns the color with a moderate saturation and a medium lightness
func vividColor(hex string) string {
	r, g, b, _ := lipgloss.Color(hex).RGBA()
	rf, gf, bf := float64(r)/0xffff, float64(g)/0xffff, float64(b)/0xffff //nolint:mnd // 16 bit channel
	maxC, minC := max(rf, gf, bf), min(rf, gf, bf)
	light := min(max((maxC+minC)/2, vividMinLight), vividMaxLight) //nolint:mnd // lightness
	var hue float64
	if d := maxC - minC; d > 0 {
		switch maxC {
		case rf:
			hue = math.Mod((gf-bf)/d, 6) //nolint:mnd // hue sectors
		case gf:
			hue = (bf-rf)/d + 2 //nolint:mnd // hue sectors
		default:
			hue = (rf-gf)/d + 4 //nolint:mnd // hue sectors
		}
		if hue < 0 {
			hue += 6
		}
	}
	chroma := (1 - math.Abs(2*light-1)) * vividSaturation
	x := chroma * (1 - math.Abs(math.Mod(hue, 2)-1)) //nolint:mnd // HSL formula
	var r1, g1, b1 float64
	switch int(hue) {
	case 0:
		r1, g1, b1 = chroma, x, 0
	case 1:
		r1, g1, b1 = x, chroma, 0
	case 2: //nolint:mnd // hue sectors
		r1, g1, b1 = 0, chroma, x
	case 3: //nolint:mnd // hue sectors
		r1, g1, b1 = 0, x, chroma
	case 4: //nolint:mnd // hue sectors
		r1, g1, b1 = x, 0, chroma
	default:
		r1, g1, b1 = chroma, 0, x
	}
	m := light - chroma/2                                                //nolint:mnd // HSL formula
	to8 := func(v float64) int { return int(math.Round((v + m) * 255)) } //nolint:mnd // 8 bit channel
	return fmt.Sprintf("#%02x%02x%02x", to8(r1), to8(g1), to8(b1))
}

func FilePanelItemRenderWithIcon(
	name string,
	width int,
	mode os.FileMode,
	isSelected bool,
	bgColor color.Color,
	extWidth int,
	stemWidth int,
	linkTarget string,
	kind DirKind,
	dimmed bool,
) string {
	isLink := mode&os.ModeSymlink != 0
	style := GetElementIcon(name, mode.IsDir(), isLink, Config.Nerdfont)
	if Config.Nerdfont {
		// The archive package marks the tables and views of SQLite databases with these mode bits
		switch {
		case mode&os.ModeExclusive != 0:
			style = icon.Style{Icon: "\uf0ce", Color: "#4fc3f7"}
		case mode&os.ModeTemporary != 0:
			style = icon.Style{Icon: "\uf06e", Color: "#ba68c8"}
		}
	}
	if Config.Nerdfont && mode.IsDir() && !isLink {
		switch kind {
		case DirKindRepo:
			// A brighter color than the other directories
			style.Icon = icon.GitRepoIcon
			style.Color = vividColor(style.Color)
		case DirKindNone:
		}
	}
	iconData := style.Icon + "  "
	nameStyle := FileNameStyle(mode, isSelected)
	iconStyle := StringColorRender(lipgloss.Color(style.Color), bgColor).Background(bgColor)
	if dimmed {
		nameStyle = nameStyle.Foreground(dimToward(nameStyle.GetForeground(), bgColor))
		iconStyle = iconStyle.Foreground(dimToward(lipgloss.Color(style.Color), bgColor))
	}
	suffixColumn := RenderSuffixColumn(name, nameStyle, bgColor, mode, extWidth)
	if ansi.StringWidth(suffixColumn)+ansi.StringWidth(iconData) >= width {
		suffixColumn = ""
	}
	filenameWidth := width - ansi.StringWidth(suffixColumn) - ansi.StringWidth(iconData)
	if filenameWidth <= 0 {
		// This should never happen, unless there is extremely low size or programming bug
		slog.Debug("Too low width for rendering file name", "width", width, "filenameWidth", filenameWidth)
		return ""
	}
	renderedName := RenderFileName(name, filenameWidth, nameStyle, bgColor, mode, extWidth, stemWidth)
	if linkTarget != "" {
		renderedName = renderSymlinkName(name, linkTarget, filenameWidth, nameStyle, bgColor, mode)
	}
	return suffixColumn + iconStyle.Render(iconData) + renderedName
}

// renderSymlinkName renders the name of a symlink followed by a dimmed "-> target", if there is room for it
func renderSymlinkName(
	name string, target string, width int, style lipgloss.Style, bgColor color.Color, mode os.FileMode,
) string {
	nameWidth := min(ansi.StringWidth(name), width)
	rendered := RenderFileName(name, nameWidth, style, bgColor, mode, 0, 0)
	remaining := width - nameWidth
	base := style.Background(bgColor)
	if remaining == 0 {
		return rendered
	}
	dim := dimStyle(base, style.GetForeground(), bgColor)
	return rendered + dim.Width(remaining).Render(ansi.Truncate(" -> "+target, remaining, "..."))
}

func FilePanelItemRender(data string,
	width int,
	isSelected bool,
	bgColor color.Color,
	alignment lipgloss.Position,
) string {
	style := FilePanelStyle
	if isSelected {
		style = FilePanelItemSelectedStyle
	}
	return filePanelItemRenderStyled(data, width, style, bgColor, alignment)
}

func filePanelItemRenderStyled(data string,
	width int,
	style lipgloss.Style,
	bgColor color.Color,
	alignment lipgloss.Position,
) string {
	outputData := ansi.Truncate(data, width, "...")
	return style.Background(bgColor).Width(width).Align(alignment).Render(outputData)
}

func ClipboardPrettierName(name string, width int, isDir bool, isLink bool, isSelected bool) string {
	style := GetElementIcon(filepath.Base(name), isDir, isLink, Config.Nerdfont)
	if isSelected {
		return StringColorRender(lipgloss.Color(style.Color), FooterBGColor).
			Background(FooterBGColor).
			Render(style.Icon+" ") +
			FilePanelItemSelectedStyle.Render(TruncateTextBeginning(name, width, "..."))
	}
	return StringColorRender(lipgloss.Color(style.Color), FooterBGColor).
		Background(FooterBGColor).
		Render(style.Icon+" ") +
		FilePanelStyle.Render(TruncateTextBeginning(name, width, "..."))
}

func FileNameWithoutExtension(fileName string) string {
	if fileName == "" {
		return ""
	}
	dir := filepath.Dir(fileName)
	if dir == "." { // file name don't contains any directory
		dir = ""
	}
	fileNameOnly := filepath.Base(fileName)
	for {
		pos := strings.LastIndexByte(fileNameOnly, '.')
		if pos <= 0 {
			break
		}
		fileNameOnly = fileNameOnly[:pos]
	}
	if dir == "" {
		return fileNameOnly
	}
	return filepath.Join(dir, fileNameOnly)
}

func unitsDec() [7]string {
	return [...]string{"B", "kB", "MB", "GB", "TB", "PB", "EB"}
}

func unitsBin() [7]string {
	return [...]string{"B", "KiB", "MiB", "GiB", "TiB", "PiB", "EiB"}
}

func formatSizeInternal(size int64, power int, unitlist [7]string) string {
	if size == 0 {
		return "0 B"
	}
	unitIndex := int(math.Floor(math.Log(float64(size)) / math.Log(float64(power))))
	if unitIndex == 0 {
		return fmt.Sprintf("%d %s", size, unitlist[unitIndex])
	}
	adjustedSize := float64(size) / math.Pow(float64(power), float64(unitIndex))
	return fmt.Sprintf("%.2f %s", adjustedSize, unitlist[unitIndex])
}

func FormatFileSize(size int64) string {
	units := unitsBin()
	power := KibibyteSize
	if Config.FileSizeUseSI {
		units = unitsDec()
		power = KilobyteSize
	}
	return formatSizeInternal(size, power, units)
}

// FormatFileSizeAligned is like FormatFileSize, but pads the text so that the decimal points
// and the units line up when the sizes are shown in a column.
func FormatFileSizeAligned(size int64) string {
	return PadSizeNumber(FormatFileSize(size), sizeNumberWidth)
}

// PadSizeNumber pads a formatted size so that its number is width characters wide, with the decimal
// point at a fixed position, and its unit is sizeUnitWidth characters wide.
func PadSizeNumber(formatted string, width int) string {
	number, unit, _ := strings.Cut(formatted, " ")
	if !strings.Contains(number, ".") {
		number += "   "
	}
	number = strings.Repeat(" ", max(0, width-len(number))) + number
	return number + " " + unit + strings.Repeat(" ", max(0, sizeUnitWidth-len(unit)))
}

// SizeNumberWidth returns the width of the number part of a formatted size, including the decimals
func SizeNumberWidth(formatted string) int {
	number, _, _ := strings.Cut(formatted, " ")
	if !strings.Contains(number, ".") {
		return len(number) + len("   ")
	}
	return len(number)
}

// sizeNumberWidth fits the largest number, like 1023.99
const sizeNumberWidth = 7

const sizeUnitWidth = 3

func GetHelpMenuHotkeyString(hotkeys []string) string {
	var hotkey strings.Builder
	for i, key := range hotkeys {
		if key == "" {
			continue
		}
		if i != 0 {
			hotkey.WriteString(" | ")
		}
		if key == " " {
			key = "space"
		}
		hotkey.WriteString(key)
	}
	return hotkey.String()
}

// Separated this out out for easy testing.
// atEOF indicates whether buffer is a complete trailing slice of the input
// (true EOF). Incomplete UTF-8 at the end is allowed when atEOF is false
// (fixed-size reads may truncate a multi-byte rune), but rejected at EOF.
func IsBufferPrintable(buffer []byte, atEOF bool) bool {
	i := 0
	for i < len(buffer) {
		if !utf8.FullRune(buffer[i:]) {
			return !atEOF
		}
		r, n := utf8.DecodeRune(buffer[i:])
		if r == utf8.RuneError && n == 1 {
			return false
		}
		// Allow UTF-8 BOM (U+FEFF); unicode.IsPrint/IsSpace reject it.
		if r != '\uFEFF' && !unicode.IsPrint(r) && !unicode.IsSpace(r) {
			return false
		}
		i += n
	}
	return true
}

// IsExtensionExtractable checks if a string is a valid compressed archive file extension.
func IsExtensionExtractable(ext string) bool {
	// Extensions based on the types that package: `xtractr` `ExtractFile` function handles.
	validExtensions := map[string]struct{}{
		".zip":     {},
		".bz":      {},
		".gz":      {},
		".iso":     {},
		".rar":     {},
		".7z":      {},
		".tar":     {},
		".tar.gz":  {},
		".tar.bz2": {},
	}
	_, exists := validExtensions[strings.ToLower(ext)]
	return exists
}

// Check file is text file or not
func IsTextFile(filename string) (bool, error) {
	file, err := os.Open(filename)
	if err != nil {
		return false, err
	}
	defer file.Close()

	buffer := make([]byte, DefaultBufferSize)
	cnt, err := io.ReadFull(file, buffer)
	switch {
	case err == nil:
		// Full buffer filled; peek one byte to distinguish exact-size EOF
		// from a mid-file truncation of a multi-byte UTF-8 sequence.
		var extra [1]byte
		n, err2 := file.Read(extra[:])
		if err2 != nil && !errors.Is(err2, io.EOF) {
			return false, err2
		}
		return IsBufferPrintable(buffer, n == 0), nil
	case errors.Is(err, io.EOF), errors.Is(err, io.ErrUnexpectedEOF):
		return IsBufferPrintable(buffer[:cnt], true), nil
	default:
		return false, err
	}
}

// Although some characters like `\x0b`(vertical tab) are printable,
// previewing them breaks the layout.
// So, among the "non-graphic" printable characters, we only need \n and \t
// Space and NBSP are already considered graphic by unicode.
// Allow Any rune that is above ASCII control characters range 0x7f
// for valid unicodes like nerdfont \uf410 \U000f0868
// Also allow \x0b that is for escape sequences
// This function should better not be broken into multiple functions
func MakePrintableWithEscCheck(line string, allowEsc bool) string { //nolint: gocognit // See above
	var sb strings.Builder
	// where the current line starts in sb, so we can measure the column for tabs

	lastSegmentStart := 0

	for _, r := range line {
		if r == utf8.RuneError {
			continue
		}
		// It needs to be handled separately since considered a space,
		// It is multi-byte in UTF-8, But it has zero display width
		if r == NonBreakingSpace {
			sb.WriteRune(r)
			continue
		}
		// \t is zero-width, expand it to the next tab stop based on current column
		if r == '\t' {
			newSegmentSize := ansi.StringWidth(sb.String()[lastSegmentStart:])
			sb.WriteString(strings.Repeat(" ", utils.TabWidth-newSegmentSize%utils.TabWidth))
			lastSegmentStart = sb.Len()
			continue
		}
		if r == EscapeChar {
			if allowEsc {
				sb.WriteRune(r)
			}
			continue
		}
		if r > ASCIIMax {
			if unicode.IsSpace(r) && utf8.RuneLen(r) > 1 {
				// See https://github.com/charmbracelet/x/issues/466
				// Space chacters spanning more than one bytes are not handled well by
				// ansi.Wrap(), and so lipgloss.Render() has issues
				r = ' '
			}
			sb.WriteRune(r)
			continue
		}
		if r == rune('\n') {
			sb.WriteRune(r)
			lastSegmentStart = sb.Len()
		}
		if unicode.IsGraphic(r) {
			sb.WriteRune(r)
		}
	}
	return sb.String()
}

func MakePrintable(line string) string {
	// We assume default behaviour of allowing ESC is not  a problem
	// If you disallow ESC, then you would see ansi codes afer \x1b and it will look ugly
	// But thats only for files with that kind of data, and its rare.
	// And yazi does it too.
	// We will keep it false only if it can cause a rendering problem
	return MakePrintableWithEscCheck(line, true)
}

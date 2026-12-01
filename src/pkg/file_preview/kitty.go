package filepreview

import (
	"bytes"
	"fmt"
	"image"
	"log/slog"
	"os"
	"strings"
	"sync/atomic"
	"time"

	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/ansi/kitty"
	"github.com/charmbracelet/x/term"
)

const (
	probeTimeout = 500 * time.Millisecond
	probeBufSize = 256
	// The query asks to decode a 1x1 image without displaying it, the terminal answers "OK" if it can.
	// The device attributes request after it is answered by every terminal, so the end of the answer is known.
	kittyProbeQuery = "\x1b_Gi=31,s=1,v=1,a=q,t=d,f=24;AAAA\x1b\\\x1b[c"
	kittyProbeOK    = "\x1b_Gi=31;OK"
)

var kittyProbed atomic.Bool //nolint:gochecknoglobals // result of the terminal query, made once at startup

// ProbeKittySupport asks the terminal whether it supports the Kitty graphics protocol. It must be called
// before the interface starts, as it reads the answer from the terminal. Terminals behind tmux or ssh that
// do not forward the query are reported as not supporting it.
func ProbeKittySupport() {
	in, out := os.Stdin, os.Stdout
	if !term.IsTerminal(in.Fd()) || !term.IsTerminal(out.Fd()) {
		return
	}
	state, err := term.MakeRaw(in.Fd())
	if err != nil {
		return
	}
	defer func() { _ = term.Restore(in.Fd(), state) }()
	if _, err = out.WriteString(wrapForTmux(kittyProbeQuery)); err != nil {
		return
	}
	var answer []byte
	buf := make([]byte, probeBufSize)
	// The answer to the device attributes request ends with "c"
	deadline := time.Now().Add(probeTimeout)
	for !bytes.Contains(answer, []byte("\x1b[?")) || !bytes.HasSuffix(answer, []byte("c")) {
		n, readErr := readWithTimeout(int(in.Fd()), buf, time.Until(deadline))
		answer = append(answer, buf[:n]...)
		if readErr != nil {
			break
		}
	}
	kittyProbed.Store(bytes.Contains(answer, []byte(kittyProbeOK)))
}

// isKittyCapable checks if the terminal supports Kitty graphics protocol
func isKittyCapable() bool {
	// WezTerm answers the probe, but ignores unicode placeholders and draws the image at the cursor instead,
	// which corrupts the layout. The variable is inherited by programs running in tmux.
	if isWezTerm() {
		return false
	}
	termProgram := os.Getenv("TERM_PROGRAM")
	term := os.Getenv("TERM")

	// The allowlist is a fallback for terminals that do not answer the probe.
	// tmux masks the underlying terminal through TERM/TERM_PROGRAM.
	knownTerminals := []string{
		"ghostty",
		"iTerm2",
		"xterm-kitty",
		"kitty",
		"Konsole",
		"WarpTerminal",
	}

	for _, knownTerm := range knownTerminals {
		if strings.EqualFold(termProgram, knownTerm) || strings.EqualFold(term, knownTerm) {
			return true
		}
	}

	return kittyProbed.Load()
}

// GetKittyClearRaw returns the raw APC command to clear all Kitty images.
// This must be sent via tea.Raw(), not embedded in view content.
func (p *ImagePreviewer) GetKittyClearRaw() string {
	if !p.IsKittyCapable() {
		return ""
	}
	return wrapForTmux(ansi.KittyGraphics(nil, "a=d"))
}

// tmuxChunkSize limits the size of a passthrough envelope, as tmux drops longer sequences
const tmuxChunkSize = 32 * 1024

// wrapForTmux wraps every escape sequence in the tmux passthrough envelope when running inside tmux,
// so that the terminal behind it receives the graphics commands. Long data is split in several envelopes,
// the terminal receives them as one stream. Newer versions of tmux need "allow-passthrough on".
func wrapForTmux(s string) string {
	if os.Getenv("TMUX") == "" {
		return s
	}
	const st = "\x1b\\"
	var b strings.Builder
	for len(s) > 0 {
		end := len(s)
		next := ""
		if i := strings.Index(s, st); i >= 0 {
			end = i + len(st)
			next = s[end:]
		}
		piece := s[:end]
		for len(piece) > 0 {
			n := min(len(piece), tmuxChunkSize)
			b.WriteString("\x1bPtmux;")
			b.WriteString(strings.ReplaceAll(piece[:n], "\x1b", "\x1b\x1b"))
			b.WriteString(st)
			piece = piece[n:]
		}
		s = next
	}
	return b.String()
}

// generatePlacementID generates a unique placement ID based on file path
func generatePlacementID(path string) int {
	if len(path) == 0 {
		return kittyHashSeed
	}

	hash := 0
	for _, c := range path {
		hash = hash*kittyHashPrime + int(c)
	}
	return (hash & kittyMaxID) + kittyNonZeroOffset
}

// KittyImageResult holds both the placeholder string for the cell buffer
// and the raw transmission data to send directly to the terminal.
type KittyImageResult struct {
	// Placeholders is the Unicode placeholder string for embedding in the view.
	// It contains kitty.Placeholder characters with diacritics.
	Placeholders string
	// RawTransmit is the Kitty graphics APC data to send via tea.Raw().
	// It transmits the image data to the terminal out-of-band.
	RawTransmit string
}

// renderWithKittyUsingTermCap renders an image using Kitty graphics protocol
// with Unicode virtual placeholders (compatible with cell-based renderers).
func (p *ImagePreviewer) renderWithKittyUsingTermCap(img image.Image, path string,
	originalWidth, originalHeight, maxWidth, maxHeight int, _ int,
) (*KittyImageResult, error) {
	if maxWidth <= 0 || maxHeight <= 0 {
		return nil, fmt.Errorf("dimensions must be positive (maxWidth=%d, maxHeight=%d)", maxWidth, maxHeight)
	}

	cellSize := p.terminalCap.GetTerminalCellSize()
	pixelsPerColumn := cellSize.PixelsPerColumn
	pixelsPerRow := cellSize.PixelsPerRow

	slog.Debug("pixelsPerColumn", "pixelsPerColumn", pixelsPerColumn, "pixelsPerRow", pixelsPerRow)

	dstCols, dstRows := fitCells(originalWidth, originalHeight, maxWidth, maxHeight, cellSize)

	imgID := generatePlacementID(path)
	imgArea := img.Bounds()

	// Encode image data for transmission via tea.Raw()
	var transmitBuf bytes.Buffer

	// Delete previous image with this ID first
	transmitBuf.WriteString(ansi.KittyGraphics(nil, fmt.Sprintf("a=d,d=i,i=%d", imgID)))

	if err := kitty.EncodeGraphics(&transmitBuf, img, &kitty.Options{
		ID:               imgID,
		Action:           kitty.TransmitAndPut,
		Transmission:     kitty.Direct,
		Format:           kitty.RGBA,
		ImageWidth:       imgArea.Dx(),
		ImageHeight:      imgArea.Dy(),
		Columns:          dstCols,
		Rows:             dstRows,
		VirtualPlacement: true,
		Quite:            kittyQuietAll,
		Chunk:            true,
	}); err != nil {
		return nil, fmt.Errorf("failed to encode kitty graphics: %w", err)
	}

	// Build Unicode placeholder cells for the view
	placeholders := buildKittyPlaceholders(imgID, dstCols, dstRows)

	return &KittyImageResult{
		Placeholders: placeholders,
		RawTransmit:  wrapForTmux(transmitBuf.String()),
	}, nil
}

// buildKittyPlaceholders builds a string of Kitty Unicode placeholder characters
// that the terminal replaces with the transmitted image.
func buildKittyPlaceholders(imgID int, cols, rows int) string {
	// Encode image ID as foreground color for the placeholder cells.
	// The terminal uses this color to identify which image to display.
	r, g, b := byte((imgID>>rgbShift16)&rgbMask), byte((imgID>>rgbShift8)&rgbMask), byte(imgID&rgbMask)

	var fgSeq string
	if r == 0 && g == 0 {
		// Use 256-color mode for small IDs
		fgSeq = fmt.Sprintf("\x1b[38;5;%dm", b)
	} else {
		fgSeq = fmt.Sprintf("\x1b[38;2;%d;%d;%dm", r, g, b)
	}
	resetSeq := "\x1b[39m"

	var buf strings.Builder
	for y := range rows {
		if y > 0 {
			buf.WriteByte('\n')
		}
		buf.WriteString(fgSeq)
		// First cell per row gets placeholder + row diacritic + col(0) diacritic
		buf.WriteRune(kitty.Placeholder)
		buf.WriteRune(kitty.Diacritic(y))
		buf.WriteRune(kitty.Diacritic(0))
		// Subsequent cells just get the placeholder
		for x := 1; x < cols; x++ {
			buf.WriteRune(kitty.Placeholder)
		}
		buf.WriteString(resetSeq)
	}
	return buf.String()
}

// IsKittyCapable checks if the terminal supports Kitty graphics protocol
func (p *ImagePreviewer) IsKittyCapable() bool {
	return isKittyCapable()
}

func isWezTerm() bool {
	return os.Getenv("WEZTERM_EXECUTABLE") != "" || strings.EqualFold(os.Getenv("TERM_PROGRAM"), "WezTerm")
}

// fitCells returns the size in cells of the image, scaled to fit the area and keep its ratio
func fitCells(originalWidth, originalHeight, maxWidth, maxHeight int, cell TerminalCellSize) (int, int) {
	imgRatio := float64(originalWidth) / float64(originalHeight)
	termRatio := float64(maxWidth*cell.PixelsPerColumn) / float64(maxHeight*cell.PixelsPerRow)

	var cols, rows int
	if imgRatio > termRatio {
		cols = maxWidth
		rows = int(float64(cols*cell.PixelsPerColumn) / imgRatio / float64(cell.PixelsPerRow))
	} else {
		rows = maxHeight
		cols = int(float64(rows*cell.PixelsPerRow) * imgRatio / float64(cell.PixelsPerColumn))
	}
	return max(cols, 1), max(rows, 1)
}

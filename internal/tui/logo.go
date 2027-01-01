package tui

import (
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/term"
	"github.com/muesli/termenv"
)

// The landing-page wordmark is drawn with half blocks to preserve its square
// pixel grid. The violet face stays fixed; its mint copy slides in behind it.
const (
	logoTagline = "Keep the session. Change the agent."

	ghostShift = 5 // Maximum horizontal offset, in columns.
	restShift  = 1 // Horizontal offset of the settled shadow, in columns.
	restDrop   = 1 // Vertical offset of the settled shadow, in sub-rows.
)

type inkState uint8

const (
	bare inkState = iota
	face
	shadow
)

// logoVersion is set once by the CLI so the ldflags-stamped version stays in
// internal/cli and the TUI keeps no build metadata of its own.
var logoVersion string

// SetVersion hands the running binary's version to the goodbye logo.
func SetVersion(v string) { logoVersion = v }

type farewellMark struct {
	bits  []string
	shift int
}

var (
	fullMark    = &farewellMark{bits: faceBits, shift: ghostShift}
	compactMark = &farewellMark{bits: compactFaceBits, shift: 3}
)

func (mark *farewellMark) markHeight() int { return (len(mark.bits) + restDrop + 1) / 2 }

// logoWidth includes the room the target copy needs when it slides clear.
func (mark *farewellMark) logoWidth() int { return len(mark.bits[0]) + mark.shift }

// logoHeight counts the mark and the caption beneath it.
func (mark *farewellMark) logoHeight() int { return mark.markHeight() + 1 }

func selectFarewellMark(termWidth int) *farewellMark {
	switch {
	case termWidth <= 0 || termWidth >= fullMark.logoWidth():
		return fullMark
	case termWidth >= compactMark.logoWidth():
		return compactMark
	default:
		return nil
	}
}

// faceInk treats everything outside the bitmap as bare.
func (mark *farewellMark) faceInk(subRow, col int) bool {
	if subRow < 0 || subRow >= len(mark.bits) || col < 0 || col >= len(mark.bits[subRow]) {
		return false
	}
	return mark.bits[subRow][col] == '#'
}

// Uneven, fixed scanline offsets keep the tear reproducible in the README GIF.
var tearBands = [...]int{0, +1, -1, +2, -1}

// rowGap maps each torn band's travel from the full script onto this tier,
// rounding to a whole column while keeping the same one-column rest offset.
func (mark *farewellMark) rowGap(cellRow, gap, tear int) int {
	fullTravel := ghostShift - restShift
	distance := min(max(gap+tear*tearBands[cellRow%len(tearBands)], restShift), ghostShift) - restShift
	return restShift + (distance*(mark.shift-restShift)+fullTravel/2)/fullTravel
}

// stateAt draws the violet face in front of the offset mint copy.
func (mark *farewellMark) stateAt(subRow, col, gap, drop int) inkState {
	switch {
	case mark.faceInk(subRow, col):
		return face
	case mark.faceInk(subRow-drop, col-gap):
		return shadow
	default:
		return bare
	}
}

// markRow folds two sub-pixel rows into one row of cells. A cell whose halves
// differ in colour uses a foreground and background on a half block. Styles
// cover plain glyph runs only, so nested ANSI resets cannot clear a background.
func (mark *farewellMark) markRow(cellRow, gap, drop int, ink [3]lipgloss.Color) string {
	var (
		out    strings.Builder
		run    []rune
		curFG  lipgloss.Color
		curBG  lipgloss.Color
		hadFG  bool
		hadBG  bool
		opened bool
	)

	flush := func() {
		if len(run) == 0 {
			return
		}
		style := lipgloss.NewStyle()
		if hadFG {
			style = style.Foreground(curFG)
		}
		if hadBG {
			style = style.Background(curBG)
		}
		out.WriteString(style.Render(string(run)))
		run = run[:0]
	}

	for col := range mark.logoWidth() {
		top := mark.stateAt(2*cellRow, col, gap, drop)
		bottom := mark.stateAt(2*cellRow+1, col, gap, drop)

		var (
			glyph  rune
			fg, bg lipgloss.Color
			useFG  bool
			useBG  bool
		)
		switch {
		case top == bare && bottom == bare:
			glyph = ' '
		case top != bare && bottom != bare && ink[top] == ink[bottom]:
			glyph, fg, useFG = '█', ink[top], true
		case bottom == bare:
			glyph, fg, useFG = '▀', ink[top], true
		case top == bare:
			glyph, fg, useFG = '▄', ink[bottom], true
		default:
			glyph, fg, useFG = '▀', ink[top], true
			bg, useBG = ink[bottom], true
		}

		if !opened || useFG != hadFG || useBG != hadBG || fg != curFG || bg != curBG {
			flush()
			curFG, curBG, hadFG, hadBG, opened = fg, bg, useFG, useBG, true
		}
		run = append(run, glyph)
	}
	flush()
	return out.String()
}

// captionRow puts the tagline hard left and the version hard right.
func captionRow(width int) string {
	version := logoVersion
	if version != "" && !strings.HasPrefix(version, "v") {
		version = "v" + version
	}
	gap := width - lipgloss.Width(logoTagline) - lipgloss.Width(version)
	if version == "" || gap < 1 {
		return mutedStyle.Render(padRight(truncateDisplay(logoTagline, width), width))
	}
	return mutedStyle.Render(logoTagline) + strings.Repeat(" ", gap) + mutedStyle.Render(version)
}

// renderFrame draws a beat of the shared script at this mark's scale.
func (mark *farewellMark) renderFrame(gap, drop, tear int) string {
	ink := [3]lipgloss.Color{face: twinTheme.source, shadow: twinTheme.target}
	if lipgloss.ColorProfile() == termenv.Ascii {
		// A two-tone half block would lose its background in plain output.
		ink[shadow] = ink[face]
	}

	lines := make([]string, 0, mark.logoHeight())
	for row := range mark.markHeight() {
		lines = append(lines, mark.markRow(row, mark.rowGap(row, gap, tear), drop, ink))
	}
	lines = append(lines, captionRow(mark.logoWidth()))
	return strings.Join(lines, "\n")
}

// restFrame is the landing lockup that stays in scrollback.
func (mark *farewellMark) restFrame() string { return mark.renderFrame(restShift, restDrop, 0) }

// The mint copy opens to the right, tears through uneven bands as it closes,
// then settles behind the face. The final beat has no hold.
var goodbyeScript = []struct {
	gap  int
	drop int
	tear int
}{
	{ghostShift, 0, 0}, {ghostShift, 0, 0},
	{ghostShift, 0, 2}, {4, 0, 2}, {4, 0, 1},
	{3, 0, 2}, {3, 0, 1}, {2, 0, 2},
	{2, restDrop, 1}, {restShift, restDrop, 1},
	{restShift, restDrop, 0},
}

// Browsers slow down GIFs with frame delays below 20ms.
const frameDelay = 20 * time.Millisecond

// renderFarewell is the selected still image, or the framed banner when
// neither wordmark fits.
func (mark *farewellMark) renderFarewell() string {
	if mark == nil {
		return "\n" + renderBanner() + "\n"
	}
	return "\n" + mark.restFrame() + "\n"
}

// motionAllowed keeps the animation out of pipes, logs, CI, and terminals too
// short to redraw in without scrolling the frame apart. An unknown height
// counts as too short.
func (mark *farewellMark) motionAllowed(termHeight int, tty bool) bool {
	if mark == nil || !tty || lipgloss.ColorProfile() == termenv.Ascii {
		return false
	}
	if os.Getenv("ANOTHER_NO_MOTION") != "" || os.Getenv("NO_COLOR") != "" || os.Getenv("CI") != "" {
		return false
	}
	// One spare line for the cursor, one so the first paint does not scroll the
	// block off its own starting row.
	return termHeight >= mark.logoHeight()+2
}

// playFarewell prints the goodbye. It paints the first frame normally so the
// terminal finishes any scrolling, then redraws in place; whatever the terminal
// keeps in scrollback is the settled frame.
func playFarewell(w io.Writer, termWidth, termHeight int, animate bool) {
	mark := selectFarewellMark(termWidth)
	if !animate || !mark.motionAllowed(termHeight, term.IsTerminal(os.Stdout.Fd())) {
		fmt.Fprintln(w, mark.renderFarewell())
		return
	}
	fmt.Fprintln(w)
	for i, f := range goodbyeScript {
		if i > 0 {
			time.Sleep(frameDelay)
			fmt.Fprintf(w, "\x1b[%dA\r\x1b[0J", mark.logoHeight())
		}
		fmt.Fprintln(w, mark.renderFrame(f.gap, f.drop, f.tear))
	}
	fmt.Fprintln(w)
}

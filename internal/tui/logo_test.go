package tui

import (
	"bytes"
	"strconv"
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/exp/charmtone"
	"github.com/muesli/termenv"
)

func forEachFarewellMark(t *testing.T, check func(*testing.T, *farewellMark)) {
	t.Helper()
	t.Run("full", func(t *testing.T) { check(t, fullMark) })
	t.Run("compact", func(t *testing.T) { check(t, compactMark) })
}

func TestGeneratedFacesAreUnpackedRectangles(t *testing.T) {
	for _, tc := range []struct {
		mark                *farewellMark
		faceWidth, faceRows int
		width, height       int
	}{
		{fullMark, 82, 14, 87, 9},
		{compactMark, 41, 7, 44, 5},
	} {
		if got := len(tc.mark.bits); got != tc.faceRows {
			t.Fatalf("face has %d rows, want %d", got, tc.faceRows)
		}
		for i, row := range tc.mark.bits {
			if len(row) != tc.faceWidth || strings.Trim(row, "# ") != "" {
				t.Fatalf("face row %d is not %d unpacked pixels: %q", i, tc.faceWidth, row)
			}
		}
		if tc.mark.logoWidth() != tc.width || tc.mark.logoHeight() != tc.height {
			t.Errorf("logo block is %d × %d, want %d × %d", tc.mark.logoWidth(), tc.mark.logoHeight(), tc.width, tc.height)
		}
	}
}

// Every shifted shadow sub-pixel must fit, even in a torn band.
func TestGhostIsNeverClipped(t *testing.T) {
	forEachFarewellMark(t, func(t *testing.T, mark *farewellMark) {
		for i, beat := range goodbyeScript {
			for sub, bits := range mark.bits {
				y := sub + beat.drop
				gap := mark.rowGap(y/2, beat.gap, beat.tear)
				for col, bit := range bits {
					x := col + gap
					if bit == '#' && (y < 0 || y >= 2*mark.markHeight() || x < 0 || x >= mark.logoWidth()) {
						t.Fatalf("beat %d clips shadow sub-pixel (%d,%d)", i, x, y)
					}
				}
			}
		}
	})
}

// The animation redraws in place with a cursor-up jump of exactly logoHeight()
// lines. If any frame differs in height the jump desyncs and the block smears;
// if any line differs in width the wipe leaves debris from the previous frame.
func TestEveryFrameHasIdenticalDimensions(t *testing.T) {
	SetVersion("1.27.1")
	t.Cleanup(func() { SetVersion("") })

	forEachFarewellMark(t, func(t *testing.T, mark *farewellMark) {
		for _, f := range goodbyeScript {
			frame := mark.renderFrame(f.gap, f.drop, f.tear)
			lines := strings.Split(frame, "\n")
			if len(lines) != mark.logoHeight() {
				t.Fatalf("frame gap=%d has %d lines, want %d", f.gap, len(lines), mark.logoHeight())
			}
			for i, line := range lines {
				if got := ansi.StringWidth(line); got != mark.logoWidth() {
					t.Errorf("frame gap=%d line %d width = %d, want %d", f.gap, i, got, mark.logoWidth())
				}
			}
		}
	})
}

func TestScriptOpensSplitAndSettlesAsOffsetLockup(t *testing.T) {
	first, last := goodbyeScript[0], goodbyeScript[len(goodbyeScript)-1]
	if first.gap != 5 || first.drop != 0 || first.tear != 0 {
		t.Errorf("script opens at %+v, want a clean five-column split", first)
	}
	if last.gap != 1 || last.drop != 1 || last.tear != 0 {
		t.Errorf("script closes at %+v, want a clean +1/+1 offset", last)
	}
	forEachFarewellMark(t, func(t *testing.T, mark *farewellMark) {
		if got := mark.rowGap(0, first.gap, first.tear); got != mark.shift {
			t.Errorf("opening gap = %d, want %d", got, mark.shift)
		}
		penultimate := goodbyeScript[len(goodbyeScript)-2]
		if mark.renderFrame(penultimate.gap, penultimate.drop, penultimate.tear) == mark.restFrame() {
			t.Error("the settled frame should appear only on the final beat")
		}
	})
}

func TestTearOffsetsBandsDifferently(t *testing.T) {
	forEachFarewellMark(t, func(t *testing.T, mark *farewellMark) {
		for _, beat := range goodbyeScript {
			if beat.tear == 0 {
				continue
			}
			for row := 1; row < mark.markHeight(); row++ {
				if mark.rowGap(row, beat.gap, beat.tear) != mark.rowGap(0, beat.gap, beat.tear) {
					return
				}
			}
		}
		t.Fatal("no beat offsets rows by different amounts")
	})
}

func TestScriptOnlyEverClosesTheGap(t *testing.T) {
	for i := 1; i < len(goodbyeScript); i++ {
		if goodbyeScript[i].gap > goodbyeScript[i-1].gap {
			t.Fatalf("beat %d reopens the gap: %+v after %+v",
				i, goodbyeScript[i], goodbyeScript[i-1])
		}
	}
}

// The last beat is what renderFarewell prints for everyone who never sees the
// animation, so the two must agree exactly.
func TestRestFrameIsTheScriptsFinalBeat(t *testing.T) {
	forEachFarewellMark(t, func(t *testing.T, mark *farewellMark) {
		last := goodbyeScript[len(goodbyeScript)-1]
		if mark.restFrame() != mark.renderFrame(last.gap, last.drop, last.tear) {
			t.Error("restFrame() and the script's final beat render differently")
		}
	})
}

func TestFaceCoversShadowAtRest(t *testing.T) {
	forEachFarewellMark(t, func(t *testing.T, mark *farewellMark) {
		for sub := range 2 * mark.markHeight() {
			for col := range mark.logoWidth() {
				want := bare
				if mark.faceInk(sub-1, col-1) {
					want = shadow
				}
				if mark.faceInk(sub, col) {
					want = face
				}
				if got := mark.stateAt(sub, col, restShift, restDrop); got != want {
					t.Fatalf("rest pixel (%d,%d) is %v, want %v", col, sub, got, want)
				}
			}
		}
	})
}

func TestOpeningAndRestFramesUseVioletAndMint(t *testing.T) {
	previous := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.TrueColor)
	t.Cleanup(func() { lipgloss.SetColorProfile(previous) })

	first := goodbyeScript[0]
	forEachFarewellMark(t, func(t *testing.T, mark *farewellMark) {
		for _, frame := range []string{mark.renderFrame(first.gap, first.drop, first.tear), mark.restFrame()} {
			for _, color := range []lipgloss.Color{twinTheme.source, twinTheme.target} {
				if !strings.Contains(frame, colorOf(t, color)) {
					t.Errorf("mark does not show %s", color)
				}
			}
			if strings.Contains(frame, colorOf(t, twinTheme.intersection)) {
				t.Error("mark should not show intersection cyan")
			}
		}
	})
}

func TestWordmarkUsesBrandColours(t *testing.T) {
	if got := string(twinTheme.source); got != charmtone.Charple.Hex() {
		t.Errorf("source = %s, want Charple %s", got, charmtone.Charple.Hex())
	}
	if got := string(twinTheme.target); got != charmtone.Julep.Hex() {
		t.Errorf("target = %s, want Julep %s", got, charmtone.Julep.Hex())
	}
}

var previewInk = [3]lipgloss.Color{face: twinTheme.source, shadow: twinTheme.target}

// A terminal cell holds two sub-pixels, so the glyph has to say which halves
// carry ink and the colours have to say whose ink it is. This walks every cell
// of every beat and checks the packing against the states it came from.
func TestEveryCellPacksItsTwoSubPixels(t *testing.T) {
	previous := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.TrueColor)
	t.Cleanup(func() { lipgloss.SetColorProfile(previous) })

	forEachFarewellMark(t, func(t *testing.T, mark *farewellMark) {
		for _, beat := range goodbyeScript {
			for row := range mark.markHeight() {
				gap := mark.rowGap(row, beat.gap, beat.tear)
				cells := []rune(ansi.Strip(mark.markRow(row, gap, beat.drop, previewInk)))
				if len(cells) != mark.logoWidth() {
					t.Fatalf("gap=%d row %d renders %d cells, want %d",
						beat.gap, row, len(cells), mark.logoWidth())
				}
				for col, got := range cells {
					top := mark.stateAt(2*row, col, gap, beat.drop)
					bottom := mark.stateAt(2*row+1, col, gap, beat.drop)

					var want rune
					switch {
					case top == bare && bottom == bare:
						want = ' '
					case top != bare && bottom != bare:
						// Both halves inked. A full block can only carry one
						// colour, so halves that disagree must stay a half block
						// with the second colour behind it.
						if top == bottom {
							want = '█'
						} else {
							want = '▀'
						}
					case bottom == bare:
						want = '▀'
					default:
						want = '▄'
					}
					if got != want {
						t.Fatalf("gap=%d cell (%d,%d) is %q, want %q for states %v/%v",
							beat.gap, row, col, got, want, top, bottom)
					}
				}
			}
		}
	})
}

func TestPlainRestFrameKeepsBothHalvesOfTwoToneCells(t *testing.T) {
	previous := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.Ascii)
	t.Cleanup(func() { lipgloss.SetColorProfile(previous) })

	forEachFarewellMark(t, func(t *testing.T, mark *farewellMark) {
		lines := strings.Split(mark.restFrame(), "\n")
		var found bool
		for row := range mark.markHeight() {
			for col, glyph := range []rune(lines[row]) {
				top := mark.stateAt(2*row, col, restShift, restDrop)
				bottom := mark.stateAt(2*row+1, col, restShift, restDrop)
				if top != bare && bottom != bare && top != bottom {
					found = true
					if glyph != '█' {
						t.Errorf("plain two-tone cell (%d,%d) = %q, want full block", col, row, glyph)
					}
				}
			}
		}
		if !found {
			t.Fatal("no two-tone cells to check")
		}
	})
}

// countBackgroundRuns walks the SGR parameter lists in a rendered line and
// counts the styles that set a background. Searching for a "48;" substring is
// not good enough: lipgloss merges foreground and background into one sequence,
// and a foreground whose red channel is 148 would contain "48;2;" by accident.
func countBackgroundRuns(line string) int {
	var n int
	for i := 0; i < len(line); {
		if !strings.HasPrefix(line[i:], "\x1b[") {
			i++
			continue
		}
		end := strings.Index(line[i:], "m")
		if end < 0 {
			break
		}
		params := strings.Split(line[i+2:i+end], ";")
		for p := 0; p < len(params); {
			kind := params[p]
			if kind != "38" && kind != "48" {
				p++
				continue
			}
			// 38;2;r;g;b and 38;5;n, and the same pair for 48.
			width := 1
			if p+1 < len(params) {
				switch params[p+1] {
				case "2":
					width = 5
				case "5":
					width = 3
				}
			}
			if kind == "48" {
				n++
			}
			p += width
		}
		i += end + 1
	}
	return n
}

// A background is only legitimate on a cell whose two halves carry different
// agents' ink. Anywhere else it would be a fill, which is what tears in
// Ghostty, and it would also paint colour into bare cells that should stay the
// terminal's own background.
func TestBackgroundsOnlyAppearWhereTwoAgentsShareACell(t *testing.T) {
	previous := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.TrueColor)
	t.Cleanup(func() { lipgloss.SetColorProfile(previous) })

	forEachFarewellMark(t, func(t *testing.T, mark *farewellMark) {
		for _, beat := range goodbyeScript {
			for row := range mark.markHeight() {
				gap := mark.rowGap(row, beat.gap, beat.tear)
				var wantBG int
				for col := range mark.logoWidth() {
					top := mark.stateAt(2*row, col, gap, beat.drop)
					bottom := mark.stateAt(2*row+1, col, gap, beat.drop)
					if top != bare && bottom != bare && top != bottom {
						wantBG++
					}
				}
				line := mark.markRow(row, gap, beat.drop, previewInk)
				gotBG := countBackgroundRuns(line)
				if wantBG == 0 && gotBG != 0 {
					t.Errorf("gap=%d row %d paints %d backgrounds but no cell needs one",
						beat.gap, row, gotBG)
				}
				if wantBG > 0 && gotBG == 0 {
					t.Errorf("gap=%d row %d needs a background on %d cells but paints none",
						beat.gap, row, wantBG)
				}
			}
		}
	})
}

// Every styled run is a leaf: one style opened over plain runes and closed
// again. The Ghostty artifact recorded in theme.go comes from nesting styled
// content inside a filled container, where the inner reset clears the outer
// fill, so the mark must never open a second style before closing the first.
func TestStyledRunsAreLeavesAndNeverNest(t *testing.T) {
	previous := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.TrueColor)
	t.Cleanup(func() { lipgloss.SetColorProfile(previous) })

	forEachFarewellMark(t, func(t *testing.T, mark *farewellMark) {
		for row := range mark.markHeight() {
			line := mark.markRow(row, restShift, restDrop, previewInk)
			var depth int
			for i := 0; i < len(line); {
				switch {
				case strings.HasPrefix(line[i:], "\x1b[0m"):
					if depth == 0 {
						t.Fatalf("row %d closes a style that was never opened: %q", row, line)
					}
					depth--
					i += len("\x1b[0m")
				case strings.HasPrefix(line[i:], "\x1b["):
					if depth != 0 {
						t.Fatalf("row %d opens a style inside another: %q", row, line)
					}
					depth++
					i += strings.Index(line[i:], "m") + 1
				default:
					i++
				}
			}
			if depth != 0 {
				t.Errorf("row %d leaves a style open: %q", row, line)
			}
		}
	})
}

func TestCaptionCarriesTaglineAndVersion(t *testing.T) {
	SetVersion("1.27.1")
	t.Cleanup(func() { SetVersion("") })

	forEachFarewellMark(t, func(t *testing.T, mark *farewellMark) {
		caption := ansi.Strip(captionRow(mark.logoWidth()))
		if !strings.HasPrefix(caption, logoTagline) || !strings.HasSuffix(caption, "v1.27.1") {
			t.Errorf("caption %q should place the tagline left and version right", caption)
		}
	})
}

func TestCaptionDropsVersionThenTruncates(t *testing.T) {
	t.Cleanup(func() { SetVersion("") })
	for _, tc := range []struct {
		width         int
		version, want string
	}{
		{44, "", logoTagline},
		{44, "v0.30.0-1-gac136bf-dirty+dev", logoTagline},
		{17, "v0.30.0", "Keep the session…"},
	} {
		SetVersion(tc.version)
		got := ansi.Strip(captionRow(tc.width))
		if ansi.StringWidth(got) != tc.width || strings.TrimRight(got, " ") != tc.want {
			t.Errorf("caption at width %d is %q, want %q padded to fit", tc.width, got, tc.want)
		}
	}
}

func TestStillGoodbyeSelectsTierWithoutCursorMotion(t *testing.T) {
	for _, tc := range []struct {
		width int
		mark  *farewellMark
	}{
		{87, fullMark}, {86, compactMark}, {48, compactMark},
		{44, compactMark}, {43, nil}, {0, fullMark},
	} {
		t.Run(strconv.Itoa(tc.width), func(t *testing.T) {
			if got := selectFarewellMark(tc.width); got != tc.mark {
				t.Fatal("selected the wrong farewell tier")
			}
			want := renderBanner()
			if tc.mark != nil {
				want = tc.mark.restFrame()
			}
			var buf bytes.Buffer
			playFarewell(&buf, tc.width, 40, false)
			if got := buf.String(); got != "\n"+want+"\n\n" {
				t.Error("still goodbye must print exactly the selected tier without cursor movement")
			}
		})
	}
}

func TestMotionUsesSelectedTierHeightAndHonoursOptOut(t *testing.T) {
	previous := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.TrueColor)
	t.Cleanup(func() { lipgloss.SetColorProfile(previous) })
	for _, env := range []string{"ANOTHER_NO_MOTION", "NO_COLOR", "CI"} {
		t.Setenv(env, "")
		t.Run(env, func(t *testing.T) {
			t.Setenv(env, "1")
			if compactMark.motionAllowed(40, true) {
				t.Error("environment opt-out should suppress motion")
			}
		})
	}
	for _, tc := range []struct {
		width, height int
		tty, want     bool
	}{
		{87, 11, true, true},
		{87, 10, true, false},
		{86, 7, true, true},
		{44, 7, true, true},
		{44, 6, true, false},
		{44, 0, true, false},
		{44, 40, false, false},
		{43, 40, true, false},
		{0, 10, true, false},
		{0, 11, true, true},
	} {
		if got := selectFarewellMark(tc.width).motionAllowed(tc.height, tc.tty); got != tc.want {
			t.Errorf("%d×%d tty=%t: motion = %t, want %t", tc.width, tc.height, tc.tty, got, tc.want)
		}
	}
}

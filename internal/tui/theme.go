package tui

import (
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/exp/charmtone"
	"github.com/muesli/termenv"
)

// theme names colors by their job, not by a raw ANSI slot. Neutral ink carries
// the dense interface; the brand pair only appears where direction matters.
//
// A brand color has two forms because a light terminal needs both: source and
// target fill a chip or draw a frame, sourceInk and success are the same hues
// moved far enough from the background to be read as text.
type theme struct {
	light                            bool
	source, target, intersection     lipgloss.Color
	sourceInk                        lipgloss.Color
	onSource, onTarget, onDanger     lipgloss.Color
	text, textSubtle, textMostSubtle lipgloss.Color
	border, frame, neutral, surface  lipgloss.Color
	success, danger, warning, info   lipgloss.Color
	// highlight is the fill behind the current row's title. Empty means the
	// row is marked by its ink alone.
	highlight lipgloss.Color
}

func charm(key charmtone.Key) lipgloss.Color { return lipgloss.Color(key.Hex()) }

var darkTheme = theme{
	source:         lipgloss.Color("#6B50FF"),
	target:         lipgloss.Color("#00FFB2"),
	intersection:   lipgloss.Color("#68FFD6"),
	sourceInk:      lipgloss.Color("#8D79FC"),
	onSource:       lipgloss.Color("#F4F4F5"),
	onTarget:       lipgloss.Color("#0A0A0A"),
	onDanger:       lipgloss.Color("#0A0A0A"),
	text:           lipgloss.Color("#F4F4F5"),
	textSubtle:     lipgloss.Color("#A1A1B3"),
	textMostSubtle: lipgloss.Color("#7E7E8F"),
	border:         lipgloss.Color("#2D2D38"),
	frame:          lipgloss.Color("#2D2D38"),
	neutral:        lipgloss.Color("#2D2D38"),
	surface:        lipgloss.Color("#0A0A0A"),
	success:        lipgloss.Color("#00FFB2"),
	danger:         lipgloss.Color("#FF6B6B"),
	warning:        lipgloss.Color("#FF6B6B"),
	info:           lipgloss.Color("#62D8FF"),
}

// lightTheme keeps the violet and mint fills and takes its paper, ink and lime
// from the Daruma light palette. The intersection color is a glow, and a glow
// cannot be seen on paper, so the current row is marked with a highlighter.
var lightTheme = theme{
	light:          true,
	source:         lipgloss.Color("#6B50FF"),
	target:         lipgloss.Color("#00FFB2"),
	intersection:   lipgloss.Color("#14121F"),
	sourceInk:      lipgloss.Color("#4A1FD6"),
	onSource:       lipgloss.Color("#FAFAF7"),
	onTarget:       lipgloss.Color("#14121F"),
	onDanger:       lipgloss.Color("#FAFAF7"),
	text:           lipgloss.Color("#14121F"),
	textSubtle:     lipgloss.Color("#413F53"),
	textMostSubtle: lipgloss.Color("#5A586C"),
	border:         lipgloss.Color("#DCDCD4"),
	frame:          lipgloss.Color("#A9A7B4"),
	neutral:        lipgloss.Color("#E6E6DF"),
	surface:        lipgloss.Color("#FAFAF7"),
	success:        lipgloss.Color("#00734F"),
	danger:         lipgloss.Color("#CC0033"),
	warning:        lipgloss.Color("#BF3600"),
	info:           lipgloss.Color("#006682"),
	highlight:      lipgloss.Color("#DCF77F"),
}

// twinTheme is the theme on screen. It is chosen once, before the program
// takes the terminal, and never changes while the program runs.
var twinTheme = darkTheme

func init() { applyTheme(twinTheme) }

// minRuleContrast is how far a rule or a neutral block must stand off the
// background. It is the ratio #2D2D38 has against #0A0A0A, rounded down.
const minRuleContrast = 1.4

// resolveTheme picks a palette and fits it to the background behind it. mode is
// ui.theme; anything but "light" or "dark" follows the terminal. background is
// the "#RRGGBB" the terminal reported, or empty when it reported none.
func resolveTheme(mode, background string, dark bool) theme {
	light := !dark
	switch mode {
	case "light":
		light = true
	case "dark":
		light = false
	}
	t := darkTheme
	if light {
		t = lightTheme
	}
	// A forced mode that disagrees with the reported background is a person
	// overruling the report, so its color is not used either.
	if _, ok := parseHex(background); !ok || light == dark {
		return t
	}
	t.surface = lipgloss.Color(background)
	t.sourceInk = t.legible(t.sourceInk, t.surface)
	t.textSubtle = t.legible(t.textSubtle, t.surface)
	t.textMostSubtle = t.legible(t.textMostSubtle, t.surface)
	if !light && contrastOf(t.neutral, t.surface) < minRuleContrast {
		t.neutral = blend(t.text, t.surface, 0.18)
		t.border, t.frame = t.neutral, t.neutral
	}
	return t
}

// useTerminalTheme applies the theme for the terminal another is running in.
// Bubble Tea's own init has already asked for the background, so this reads
// the cached answer rather than querying a terminal the program is about to own.
func useTerminalTheme(mode string) {
	background := ""
	if rgb, ok := termenv.BackgroundColor().(termenv.RGBColor); ok {
		background = string(rgb)
	}
	applyTheme(resolveTheme(mode, background, lipgloss.HasDarkBackground()))
}

// legible moves a color away from the background until it can be read there.
// On a dark background it is lifted toward the text color. On a light one it is
// darkened by scaling, which keeps the hue that mixing in ink would gray out.
func (t theme) legible(ink, back lipgloss.Color) lipgloss.Color {
	for i := 0; i < 16 && contrastOf(ink, back) < minChipContrast; i++ {
		if t.light {
			ink = blend(ink, lipgloss.Color("#000000"), 0.93)
		} else {
			ink = blend(t.text, ink, 0.25)
		}
	}
	return ink
}

func contrastOf(a, b lipgloss.Color) float64 {
	return contrastRatio(relativeLuminance(string(a)), relativeLuminance(string(b)))
}

// providerColors keeps every agent out of the hues this interface has already
// spent on meaning: brand purple is "source", mint is "target" and "done", red
// is "danger", pale cyan is "info". An agent painted in one of those reads as a
// state instead of a name. What is left is divided by hue rather than by brand
// fidelity, so eleven labels stay apart in one dense column; a brand color is only
// used where it happens to land in a free hue. OpenCode and OpenCode 2 share a
// hue at two lightnesses because they are the same agent's two generations.
var providerColors = map[string]lipgloss.Color{
	"claude-code": charm(charmtone.Tang),    // orange
	"codex":       charm(charmtone.Smoke),   // neutral silver
	"cursor":      charm(charmtone.Thunder), // blue
	"opencode":    charm(charmtone.Pony),    // magenta
	"opencode2":   charm(charmtone.Cheeky),  // magenta, lighter
	"commandcode": charm(charmtone.Zest),    // lime
	"codem":       charm(charmtone.Guac),    // green
	"hermes":      charm(charmtone.Malibu),  // azure
	"pi":          charm(charmtone.Turtle),  // cyan
	"qwen":        charm(charmtone.Mauve),   // violet
	"agy":         charm(charmtone.Mustard), // yellow
	"crush":       charm(charmtone.Dolly),   // pink-coral
	"omp":         charm(charmtone.Citron),  // chartreuse-yellow
	"grok":        charm(charmtone.Cumin),   // tan
}

// providerFallbacks colors an agent this build does not know about. Registry
// entries can outlive this map, and a single uncolored label in a colored
// column reads as a rendering fault rather than as a new provider.
var providerFallbacks = []lipgloss.Color{
	charm(charmtone.Yam), charm(charmtone.Salmon), charm(charmtone.Lichen),
	charm(charmtone.Anchovy), charm(charmtone.Orchid),
}

// projectColors identifies a project by hue so repeated paths are recognized
// before they are read. They are drawn through chipColors, which lays the hue
// over the surface at low strength, so neighbouring hues may sit closer
// together here than in the agent palette without either one shouting.
var projectColors = []lipgloss.Color{
	charm(charmtone.Malibu), charm(charmtone.Guac), charm(charmtone.Tang),
	charm(charmtone.Cheeky), charm(charmtone.Citron), charm(charmtone.Violet),
	charm(charmtone.Sardine), charm(charmtone.Uni), charm(charmtone.Turtle),
	charm(charmtone.Hazy), charm(charmtone.Zest), charm(charmtone.Tuna),
}

// providerColor never fails, so no row can lose its agent color.
func providerColor(id string) lipgloss.Color {
	if c, ok := providerColors[id]; ok {
		return c
	}
	return providerFallbacks[int(hashKey(id)%uint32(len(providerFallbacks)))]
}

// providerInk is the agent's color for its spelled-out name, which is written
// straight on the background rather than on a tint.
func providerInk(id string) lipgloss.Color {
	return twinTheme.legible(providerColor(id), twinTheme.surface)
}

// projectColor is stable across runs and across processes: the same project
// keeps its bar color for as long as its path does.
func projectColor(path string) lipgloss.Color {
	return projectColors[int(hashKey(path)%uint32(len(projectColors)))]
}

// hashKey is FNV-1a, written out to keep this file free of a hash import for
// one call site and to pin the mapping to something that will not change under
// us the way a runtime map seed would.
func hashKey(s string) uint32 {
	h := uint32(2166136261)
	for i := 0; i < len(s); i++ {
		h ^= uint32(s[i])
		h *= 16777619
	}
	return h
}

var (
	accentStyle, titleStyle, mutedStyle, okStyle, errStyle lipgloss.Style

	paneStyle, neutralModalStyle, sourceModalStyle, targetModalStyle, modalStyle lipgloss.Style

	footerStyle, sourceChipStyle, targetChipStyle, chipActive, scopeChipStyle lipgloss.Style

	chipMuted, cursorStyle, selectedRow, dangerChoice lipgloss.Style
)

// applyTheme rebuilds every shared style from one theme.
func applyTheme(t theme) {
	twinTheme = t
	chip := lipgloss.NewStyle().Bold(true).Padding(0, 1)

	accentStyle = lipgloss.NewStyle().Bold(true).Foreground(t.sourceInk)
	titleStyle = lipgloss.NewStyle().Bold(true).Foreground(t.text)
	mutedStyle = lipgloss.NewStyle().Foreground(t.textMostSubtle)
	okStyle = lipgloss.NewStyle().Foreground(t.success)
	errStyle = lipgloss.NewStyle().Foreground(t.danger)
	pluginWarningStyle = lipgloss.NewStyle().Foreground(t.warning)
	paneStyle = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(t.border).Padding(0, 1)
	// Do not paint one inherited background behind nested styled content.
	// Provider labels emit ANSI resets, which also reset the inherited background
	// and leave black rectangles in Ghostty. Direction comes from the frame and
	// labels, never from a large inherited fill.
	neutralModalStyle = lipgloss.NewStyle().Border(lipgloss.ThickBorder()).BorderForeground(t.frame).Padding(1, 3)
	sourceModalStyle = neutralModalStyle.BorderForeground(t.source)
	targetModalStyle = neutralModalStyle.BorderForeground(t.success)
	modalStyle = neutralModalStyle
	footerStyle = lipgloss.NewStyle().Foreground(t.textMostSubtle)
	sourceChipStyle = chip.Foreground(t.onSource).Background(t.source)
	targetChipStyle = chip.Foreground(t.onTarget).Background(t.target)
	chipActive = chip.Foreground(t.text).Background(t.neutral)
	// scopeChipStyle carries the project scope. It is deliberately neutral:
	// the violet chip beside it means "source", and a scope painted in the
	// same colour read as a second source rather than as a different question.
	scopeChipStyle = chip.Foreground(t.text).Background(t.neutral)
	chipMuted = lipgloss.NewStyle().Foreground(t.textSubtle).Padding(0, 1)
	cursorStyle = lipgloss.NewStyle().Bold(true).Foreground(t.intersection)
	selectedRow = lipgloss.NewStyle().Bold(true).Foreground(t.intersection)
	// The fill belongs to one plain string with nothing styled inside it, so
	// no reset can cut a hole in it.
	if t.highlight != "" {
		cursorStyle = cursorStyle.Foreground(t.sourceInk)
		selectedRow = selectedRow.Background(t.highlight)
	}
	dangerChoice = chip.Foreground(t.onDanger).Background(t.danger)
}

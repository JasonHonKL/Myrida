package tui

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
)

type ThemePalette struct {
	ID              string
	Name            string
	BgSurface       string
	BgElevated      string
	BgHighlight     string
	BorderSubtle    string
	BorderFocus     string
	TextPrimary     string
	TextSecondary   string
	TextMuted       string
	AccentPrimary   string
	AccentSecondary string
	AccentContrast  string
	Success         string
	Danger          string
	Warning         string
	Benchmark       string
}

var BuiltinThemes = []ThemePalette{
	{
		ID:              "tokyo_night",
		Name:            "Tokyo Night",
		BgSurface:       "#1A1B26",
		BgElevated:      "#24283B",
		BgHighlight:     "#292E42",
		BorderSubtle:    "#3B4261",
		BorderFocus:     "#7AA2F7",
		TextPrimary:     "#C0CAF5",
		TextSecondary:   "#A9B1D6",
		TextMuted:       "#565F89",
		AccentPrimary:   "#7AA2F7",
		AccentSecondary: "#BB9AF7",
		AccentContrast:  "#15161E",
		Success:         "#73DACA",
		Danger:          "#F7768E",
		Warning:         "#E0AF68",
		Benchmark:       "#E0AF68",
	},
	{
		ID:              "catppuccin",
		Name:            "Catppuccin Mocha",
		BgSurface:       "#1E1E2E",
		BgElevated:      "#313244",
		BgHighlight:     "#313244",
		BorderSubtle:    "#45475A",
		BorderFocus:     "#CBA6F7",
		TextPrimary:     "#CDD6F4",
		TextSecondary:   "#BAC2DE",
		TextMuted:       "#6C7086",
		AccentPrimary:   "#CBA6F7",
		AccentSecondary: "#89DCEB",
		AccentContrast:  "#11111B",
		Success:         "#A6E3A1",
		Danger:          "#F38BA8",
		Warning:         "#FAB387",
		Benchmark:       "#F9E2AF",
	},
	{
		ID:              "bloomberg",
		Name:            "Bloomberg Amber",
		BgSurface:       "#0D0D0D",
		BgElevated:      "#171717",
		BgHighlight:     "#261C06",
		BorderSubtle:    "#3D2E0E",
		BorderFocus:     "#FFB000",
		TextPrimary:     "#F5F5F0",
		TextSecondary:   "#FFD066",
		TextMuted:       "#8C734B",
		AccentPrimary:   "#FFB000",
		AccentSecondary: "#FF7700",
		AccentContrast:  "#0A0A0A",
		Success:         "#00E676",
		Danger:          "#FF3D00",
		Warning:         "#FFD600",
		Benchmark:       "#5C9EFF",
	},
	{
		ID:              "rose_pine",
		Name:            "Rosé Pine",
		BgSurface:       "#191724",
		BgElevated:      "#1F1D2E",
		BgHighlight:     "#26233A",
		BorderSubtle:    "#403D52",
		BorderFocus:     "#C4A7E7",
		TextPrimary:     "#E0DEF4",
		TextSecondary:   "#9CCFD8",
		TextMuted:       "#6E6A86",
		AccentPrimary:   "#EBBCBA",
		AccentSecondary: "#C4A7E7",
		AccentContrast:  "#191724",
		Success:         "#9CCFD8",
		Danger:          "#EB6F92",
		Warning:         "#F6C177",
		Benchmark:       "#F6C177",
	},
	{
		ID:              "nord",
		Name:            "Nordic Frost",
		BgSurface:       "#2E3440",
		BgElevated:      "#3B4252",
		BgHighlight:     "#434C5E",
		BorderSubtle:    "#4C566A",
		BorderFocus:     "#88C0D0",
		TextPrimary:     "#ECEFF4",
		TextSecondary:   "#D8DEE9",
		TextMuted:       "#7B88A1",
		AccentPrimary:   "#88C0D0",
		AccentSecondary: "#81A1C1",
		AccentContrast:  "#2E3440",
		Success:         "#A3BE8C",
		Danger:          "#BF616A",
		Warning:         "#EBCB8B",
		Benchmark:       "#EBCB8B",
	},
}

func FindTheme(id string) (ThemePalette, int) {
	clean := strings.ToLower(strings.TrimSpace(id))
	for i, t := range BuiltinThemes {
		if t.ID == clean {
			return t, i
		}
	}
	return BuiltinThemes[0], 0
}

type Styles struct {
	Palette        ThemePalette
	AppHeader      lipgloss.Style
	Brand          lipgloss.Style
	TabActive      lipgloss.Style
	TabInactive    lipgloss.Style
	Badge          lipgloss.Style
	BadgeAccent    lipgloss.Style
	BadgeLive      lipgloss.Style
	BadgeWarn      lipgloss.Style
	BadgePrivacy   lipgloss.Style
	Card           lipgloss.Style
	CardFocused    lipgloss.Style
	CardLabel      lipgloss.Style
	CardValue      lipgloss.Style
	PaneFocused    lipgloss.Style
	PaneBlurred    lipgloss.Style
	PaneTitleFocus lipgloss.Style
	PaneTitleBlur  lipgloss.Style
	SectionHeader  lipgloss.Style
	RowSelected    lipgloss.Style
	RowCursor      lipgloss.Style
	RowNormal      lipgloss.Style
	Muted          lipgloss.Style
	Secondary      lipgloss.Style
	Bold           lipgloss.Style
	Accent         lipgloss.Style
	AccentAlt      lipgloss.Style
	Positive       lipgloss.Style
	Negative       lipgloss.Style
	Warning        lipgloss.Style
	Neutral        lipgloss.Style
	PillActive     lipgloss.Style
	PillInactive   lipgloss.Style
	ChipBuy        lipgloss.Style
	ChipHold       lipgloss.Style
	ChipExit       lipgloss.Style
	ChipNeutral    lipgloss.Style
	TableHeader    lipgloss.Style
	StatusBar      lipgloss.Style
	KeyHint        lipgloss.Style
	ModalBox       lipgloss.Style
	ModalTitle     lipgloss.Style
	InputFocused   lipgloss.Style
	InputBlurred   lipgloss.Style
	ErrorText      lipgloss.Style
	ChartAxis      lipgloss.Style
	ChartLabel     lipgloss.Style
	ChartLineUp    lipgloss.Style
	ChartLineDown  lipgloss.Style
	ChartLineStrat lipgloss.Style
	ChartLineBench lipgloss.Style
}

func NewStyles(themeID string) Styles {
	p, _ := FindTheme(themeID)

	fgPrimary := lipgloss.Color(p.TextPrimary)
	fgSecondary := lipgloss.Color(p.TextSecondary)
	fgMuted := lipgloss.Color(p.TextMuted)
	accent := lipgloss.Color(p.AccentPrimary)
	accentAlt := lipgloss.Color(p.AccentSecondary)
	contrast := lipgloss.Color(p.AccentContrast)
	borderSubtle := lipgloss.Color(p.BorderSubtle)
	borderFocus := lipgloss.Color(p.BorderFocus)
	bgHighlight := lipgloss.Color(p.BgHighlight)
	bgSurface := lipgloss.Color(p.BgSurface)
	green := lipgloss.Color(p.Success)
	red := lipgloss.Color(p.Danger)
	amber := lipgloss.Color(p.Warning)
	bench := lipgloss.Color(p.Benchmark)

	return Styles{
		Palette: p,
		AppHeader: lipgloss.NewStyle().
			Padding(0, 1).
			Foreground(fgPrimary),
		Brand: lipgloss.NewStyle().
			Bold(true).
			Foreground(contrast).
			Background(accent).
			Padding(0, 1),
		TabActive: lipgloss.NewStyle().
			Bold(true).
			Foreground(contrast).
			Background(accent).
			Padding(0, 2),
		TabInactive: lipgloss.NewStyle().
			Foreground(fgSecondary).
			Background(bgHighlight).
			Padding(0, 2),
		Badge: lipgloss.NewStyle().
			Foreground(fgMuted).
			Padding(0, 1),
		BadgeAccent: lipgloss.NewStyle().
			Foreground(accentAlt).
			Bold(true).
			Padding(0, 1),
		BadgeLive: lipgloss.NewStyle().
			Foreground(green).
			Bold(true).
			Padding(0, 1),
		BadgeWarn: lipgloss.NewStyle().
			Foreground(amber).
			Bold(true).
			Padding(0, 1),
		BadgePrivacy: lipgloss.NewStyle().
			Foreground(contrast).
			Background(amber).
			Bold(true).
			Padding(0, 1),
		Card: lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(borderSubtle).
			Padding(0, 2),
		CardFocused: lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(borderFocus).
			Padding(0, 2),
		CardLabel: lipgloss.NewStyle().
			Foreground(fgMuted).
			Bold(true),
		CardValue: lipgloss.NewStyle().
			Foreground(fgPrimary).
			Bold(true),
		PaneFocused: lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(borderFocus).
			Padding(0, 1),
		PaneBlurred: lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(borderSubtle).
			Padding(0, 1),
		PaneTitleFocus: lipgloss.NewStyle().
			Bold(true).
			Foreground(accent),
		PaneTitleBlur: lipgloss.NewStyle().
			Bold(true).
			Foreground(fgSecondary),
		SectionHeader: lipgloss.NewStyle().
			Foreground(accentAlt).
			Bold(true),
		RowSelected: lipgloss.NewStyle().
			Background(bgHighlight).
			Foreground(fgPrimary).
			Bold(true),
		RowCursor: lipgloss.NewStyle().
			Background(bgHighlight).
			Foreground(accent).
			Bold(true),
		RowNormal: lipgloss.NewStyle().
			Foreground(fgPrimary),
		Muted: lipgloss.NewStyle().
			Foreground(fgMuted),
		Secondary: lipgloss.NewStyle().
			Foreground(fgSecondary),
		Bold: lipgloss.NewStyle().
			Bold(true).
			Foreground(fgPrimary),
		Accent: lipgloss.NewStyle().
			Foreground(accent).
			Bold(true),
		AccentAlt: lipgloss.NewStyle().
			Foreground(accentAlt).
			Bold(true),
		Positive: lipgloss.NewStyle().
			Foreground(green),
		Negative: lipgloss.NewStyle().
			Foreground(red),
		Warning: lipgloss.NewStyle().
			Foreground(amber),
		Neutral: lipgloss.NewStyle().
			Foreground(fgMuted),
		PillActive: lipgloss.NewStyle().
			Bold(true).
			Foreground(contrast).
			Background(accent).
			Padding(0, 1),
		PillInactive: lipgloss.NewStyle().
			Foreground(fgMuted).
			Padding(0, 1),
		ChipBuy: lipgloss.NewStyle().
			Bold(true).
			Foreground(contrast).
			Background(green).
			Padding(0, 1),
		ChipHold: lipgloss.NewStyle().
			Bold(true).
			Foreground(green),
		ChipExit: lipgloss.NewStyle().
			Bold(true).
			Foreground(red),
		ChipNeutral: lipgloss.NewStyle().
			Foreground(fgMuted),
		TableHeader: lipgloss.NewStyle().
			Bold(true).
			Foreground(fgMuted).
			BorderStyle(lipgloss.NormalBorder()).
			BorderBottom(true).
			BorderForeground(borderSubtle),
		StatusBar: lipgloss.NewStyle().
			Foreground(fgMuted).
			Padding(0, 1),
		KeyHint: lipgloss.NewStyle().
			Bold(true).
			Foreground(accent),
		ModalBox: lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(borderFocus).
			Background(bgSurface).
			Padding(1, 2),
		ModalTitle: lipgloss.NewStyle().
			Bold(true).
			Foreground(accent),
		InputFocused: lipgloss.NewStyle().
			Foreground(accent).
			Bold(true),
		InputBlurred: lipgloss.NewStyle().
			Foreground(fgSecondary),
		ErrorText: lipgloss.NewStyle().
			Foreground(red).
			Bold(true),
		ChartAxis: lipgloss.NewStyle().
			Foreground(borderSubtle),
		ChartLabel: lipgloss.NewStyle().
			Foreground(fgMuted),
		ChartLineUp: lipgloss.NewStyle().
			Foreground(green),
		ChartLineDown: lipgloss.NewStyle().
			Foreground(red),
		ChartLineStrat: lipgloss.NewStyle().
			Foreground(accent),
		ChartLineBench: lipgloss.NewStyle().
			Foreground(bench),
	}
}

func DefaultStyles() Styles {
	return NewStyles("tokyo_night")
}

func (s Styles) SignedStyle(isPositive, isNegative bool) lipgloss.Style {
	if isPositive {
		return s.Positive
	}
	if isNegative {
		return s.Negative
	}
	return s.Neutral
}

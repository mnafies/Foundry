// Package ui renders Foundry state for humans. It is the only package that
// cares about layout, symbols and colour; everything upstream deals in data.
package ui

import (
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	"github.com/mnafies/foundry/internal/doctor"
	"github.com/mnafies/foundry/internal/version"
)

const (
	ruleWidth  = 32
	minNameCol = 14

	symbolOK      = "✓"
	symbolMissing = "✗"
	symbolWarn    = "!"
	symbolKept    = "="

	labelMissing = "missing"
	labelUnknown = "unknown"

	colorReset  = "\033[0m"
	colorGreen  = "\033[32m"
	colorRed    = "\033[31m"
	colorYellow = "\033[33m"
	colorDim    = "\033[2m"
)

// Printer writes Foundry output to a stream.
type Printer struct {
	out   io.Writer
	color bool
}

// NewPrinter returns a Printer for out, enabling colour only when out is an
// interactive terminal and NO_COLOR is unset.
func NewPrinter(out io.Writer) *Printer {
	return &Printer{out: out, color: supportsColor(out)}
}

// Doctor renders a full doctor report.
func (p *Printer) Doctor(report doctor.Report) {
	p.line("%s Doctor %s", version.Name, p.dim(version.Version))

	width := nameColumn(report)
	for _, section := range report.Sections {
		p.heading(string(section.Category))
		for _, result := range section.Results {
			p.result(result, width)
		}
	}

	p.summary(report)
}

func (p *Printer) result(result doctor.Result, width int) {
	symbol, color := symbolMissing, colorRed
	if result.Found {
		symbol, color = symbolOK, colorGreen
	}
	p.line("%s %-*s %s", p.paint(symbol, color), width, result.Name, p.detail(result))
}

// detail is the right-hand column: the tool's own version banner when it gave
// one, otherwise why it could not be reported.
func (p *Printer) detail(result doctor.Result) string {
	switch {
	case result.Found && result.Version != "":
		return result.Version
	case result.Found:
		return p.dim(labelUnknown)
	default:
		return p.dim(labelMissing)
	}
}

func (p *Printer) summary(report doctor.Report) {
	p.heading("Summary")
	p.line("%d Passed", report.Passed())
	p.line("%d Missing", report.Missing())

	p.line("")
	if report.Ready() {
		p.line("%s", p.paint("Environment Ready", colorGreen))
		return
	}

	p.line("%s", p.paint("Environment Not Ready", colorRed))
	for _, blocker := range report.Blockers {
		p.line("  %s %s", symbolMissing, blocker)
	}
}

func (p *Printer) heading(title string) {
	p.line("")
	p.line("%s", title)
	p.line("%s", strings.Repeat("-", ruleWidth))
}

func (p *Printer) line(format string, args ...any) {
	fmt.Fprintf(p.out, format+"\n", args...)
}

func (p *Printer) paint(text, color string) string {
	if !p.color {
		return text
	}
	return color + text + colorReset
}

func (p *Printer) dim(text string) string { return p.paint(text, colorDim) }

// nameColumn sizes the label column to the longest name in the report.
func nameColumn(report doctor.Report) int {
	width := minNameCol
	for _, section := range report.Sections {
		for _, result := range section.Results {
			if n := len([]rune(result.Name)); n > width {
				width = n
			}
		}
	}
	return width
}

// columnFor sizes a label column to the widest of n labels.
func columnFor(n int, label func(i int) string) int {
	width := minNameCol
	for i := 0; i < n; i++ {
		if runes := len([]rune(label(i))); runes > width {
			width = runes
		}
	}
	return width
}

func itoa(n int) string { return strconv.Itoa(n) }

func repeat(value string, count int) string { return strings.Repeat(value, count) }

func join(values []string, sep string) string { return strings.Join(values, sep) }

func supportsColor(out io.Writer) bool {
	if _, set := os.LookupEnv("NO_COLOR"); set {
		return false
	}
	file, ok := out.(*os.File)
	if !ok {
		return false
	}
	info, err := file.Stat()
	if err != nil {
		return false
	}
	return info.Mode()&os.ModeCharDevice != 0
}

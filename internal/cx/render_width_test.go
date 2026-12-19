package cx

import (
	"strings"
	"testing"
	"time"
)

func TestVisibleCellsIgnoresStyling(t *testing.T) {
	if got := visibleCells("\x1b[1mabc\x1b[22m"); got != 3 {
		t.Fatalf("visibleCells=%d want 3", got)
	}
	if got := visibleCells("█░›"); got != 3 {
		t.Fatalf("multi-byte runes counted as bytes: %d", got)
	}
}

// The dashboard runs with wrapping disabled, so an over-long line is chopped at
// the margin — sometimes mid-sequence, which bleeds the style into the rest of
// the screen. Truncation has to happen before the terminal gets there.
func TestFitCellsCutsByCellAndClosesTheStyle(t *testing.T) {
	if got := fitCells("abcdef", 0); got != "abcdef" {
		t.Fatalf("unbounded width should not truncate: %q", got)
	}
	if got := fitCells("abcdef", 6); got != "abcdef" {
		t.Fatalf("a line that fits should be untouched: %q", got)
	}
	if got := fitCells("abcdef", 4); got != "abc…" {
		t.Fatalf("fitCells=%q want %q", got, "abc…")
	}
	cut := fitCells("\x1b[31mabcdef\x1b[39m", 4)
	if visibleCells(cut) != 4 {
		t.Fatalf("styled truncation kept %d cells: %q", visibleCells(cut), cut)
	}
	if !strings.HasSuffix(cut, "\x1b[0m") {
		t.Fatalf("a cut through styling must close it: %q", cut)
	}
	if strings.Count(cut, "\x1b") != 2 {
		t.Fatalf("escape sequence was split: %q", cut)
	}
}

func TestNarrowDashboardKeepsTheRelativeResetTime(t *testing.T) {
	old := useColor
	useColor = false
	defer func() { useColor = old }()

	v := layoutTestView(t, 2, 0, termSize{})
	now := time.Now().Add(30 * time.Second)
	weekly := WeeklyUsage{UsedPercent: 43, WindowMinutes: 10080, WindowStarted: true, ResetsAt: now.Add(3*24*time.Hour + 4*time.Hour).Unix()}
	five := WeeklyUsage{UsedPercent: 0, WindowMinutes: 300, WindowStarted: true, ResetsAt: now.Add(2*time.Hour + 30*time.Minute).Unix()}
	v.results[0].Usage, v.results[0].FiveHour = weekly, &five
	v.results[0].BankedLoaded = true
	v.results[0].BankedResets = []BankedReset{{ExpiresAt: now.Add(8 * 24 * time.Hour).Format(time.RFC3339)}}
	v.accounts[1].Subscription = agyPro
	v.results[1] = UsageResult{Account: v.accounts[1], QuotaGroups: []quotaGroup{{Name: "Gemini Models", Weekly: weekly, FiveHour: &five}}}
	for _, cols := range []int{54, 60, 76, 100, 120, 160} {
		v.size.cols = cols
		frame, layout := renderDashboardFrame(v)
		rows := strings.Split(frame, "\n")
		for _, row := range layout.headerRows {
			line := rows[row-1]
			for _, want := range []string{"100%", "2h", "30m", "57%", "3d", "4h"} {
				if !strings.Contains(line, want) {
					t.Fatalf("%d columns: missing %q in quota row:\n%s", cols, want, frame)
				}
			}
		}
	}
}

func TestQuotaCountdownAlignment(t *testing.T) {
	for _, sample := range []struct {
		duration time.Duration
		want     string
	}{
		{0, "     0m"},
		{9 * time.Minute, "     9m"},
		{2*time.Hour + 5*time.Minute, " 2h 05m"},
		{24*time.Hour + 3*time.Hour, " 1d  3h"},
		{10*24*time.Hour + 20*time.Hour, "10d 20h"},
	} {
		if got := quotaCountdown(sample.duration, quotaCountdownWidth); got != sample.want {
			t.Errorf("%s: got %q, want %q", sample.duration, got, sample.want)
		}
	}
}

func TestDetectColorHonoursTheEnvironment(t *testing.T) {
	t.Setenv("NO_COLOR", "")
	t.Setenv("FORCE_COLOR", "")
	t.Setenv("CLICOLOR_FORCE", "")
	t.Setenv("TERM", "xterm")

	t.Setenv("NO_COLOR", "1")
	if detectColor() {
		t.Fatal("NO_COLOR must win")
	}
	t.Setenv("NO_COLOR", "")
	t.Setenv("TERM", "dumb")
	if detectColor() {
		t.Fatal("a dumb terminal has no styling to render")
	}
	// Forcing is how a caller keeps color through a pipe, where the
	// char-device test says no.
	t.Setenv("FORCE_COLOR", "1")
	if !detectColor() {
		t.Fatal("FORCE_COLOR should override the terminal test")
	}
	t.Setenv("FORCE_COLOR", "0")
	if detectColor() {
		t.Fatal("FORCE_COLOR=0 is not a request for color")
	}
}

func TestTerminalSizeReadsTheEnvironmentOverride(t *testing.T) {
	t.Setenv("LINES", "31")
	t.Setenv("COLUMNS", "97")
	if got := terminalSize(); got.rows != 31 || got.cols != 97 {
		t.Fatalf("terminalSize=%+v", got)
	}
	t.Setenv("COLUMNS", "0")
	// A bad override falls through to stty, which has no terminal here and so
	// reports an unknown size that every caller treats as unbounded.
	if got := terminalSize(); got.rows != 0 || got.cols != 0 {
		t.Fatalf("terminalSize with a bad override=%+v", got)
	}
}

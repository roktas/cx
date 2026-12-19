package cx

import (
	"strings"
	"testing"
	"time"
)

func TestRefreshingFrameShowsCachedAgeWithoutStale(t *testing.T) {
	oldColor := useColor
	useColor = false
	defer func() { useColor = oldColor }()

	p := makeTestPaths(t)
	a := Account{ID: "a", Name: "primary"}
	accounts := []Account{a}
	results := []UsageResult{{
		Account: a,
		Err:     refreshingError("refreshing…"),
		Usage: WeeklyUsage{
			UsedPercent:   20,
			WindowMinutes: 10080,
			ResetsAt:      time.Now().Add(5 * 24 * time.Hour).Unix(),
			FetchedAt:     time.Now().Add(-15 * time.Second),
			Fresh:         false,
			WindowStarted: true,
		},
	}}

	v := newDashboardView(p, accounts, results, 0)
	v.footer = refreshFooter(0, 1)
	frame, _ := renderDashboardFrame(v)
	if !strings.Contains(frame, "refreshing… · cached 15s ago") {
		t.Fatalf("refreshing state missing cached age:\n%s", frame)
	}
	if strings.Contains(frame, "stale") {
		t.Fatalf("refresh-in-progress should not be labeled stale:\n%s", frame)
	}
}

func TestFiveHourZeroPercentStartedWindowStopsLookingIdleQuickly(t *testing.T) {
	now := time.Now().Truncate(time.Second)
	startedAt := now.Add(-15 * time.Second)
	u := WeeklyUsage{
		UsedPercent:   0,
		WindowMinutes: 300,
		ResetsAt:      startedAt.Add(5 * time.Hour).Unix(),
		FetchedAt:     now,
	}
	if looksLikeUnstartedWindow(u, now) {
		t.Fatal("a fixed five-hour reset 15 seconds into the window should be treated as started")
	}

	u.ResetsAt = now.Add(5 * time.Hour).Unix()
	if !looksLikeUnstartedWindow(u, now) {
		t.Fatal("a moving full-window reset should still be treated as not started")
	}
}

func TestFiveHourIdleLineExplainsHowItStarts(t *testing.T) {
	oldColor := useColor
	useColor = false
	defer func() { useColor = oldColor }()

	now := time.Now().Truncate(time.Second)
	u := WeeklyUsage{
		UsedPercent:   0,
		WindowMinutes: 300,
		ResetsAt:      now.Add(5 * time.Hour).Unix(),
		FetchedAt:     now,
	}
	line := strings.Join(usageLines(UsageResult{FiveHour: &u}), "\n")
	if !strings.Contains(line, "not started · starts with Codex use") {
		t.Fatalf("five-hour idle line is ambiguous: %q", line)
	}
}

func TestRefreshFooterShowsAccountProgress(t *testing.T) {
	if got := refreshFooter(3, 7); got != "refreshing 3/7 accounts…" {
		t.Fatalf("refresh footer=%q", got)
	}
}

func TestAgyRefreshKeepsCachedQuota(t *testing.T) {
	p := makeTestPaths(t)
	a := Account{ID: "agy", Name: "work", Subscription: agyPro}
	usage := autoResult(a, 75, 37)
	now := time.Now()
	usage.Usage.FetchedAt, usage.FiveHour.FetchedAt = now, now
	usage.Usage.ResetsAt = now.Add(3 * 24 * time.Hour).Unix()
	usage.FiveHour.ResetsAt = now.Add(2 * time.Hour).Unix()
	fresh := UsageResult{Account: a, QuotaGroups: []quotaGroup{{Name: "Gemini Models", Weekly: usage.Usage, FiveHour: usage.FiveHour}}}
	saveFreshCache(p, []UsageResult{fresh})

	results := initialRefreshingResults(p, []Account{a})
	v := newDashboardView(p, []Account{a}, results, 0)
	v.size = termSize{cols: 100}
	frame, _ := renderDashboardFrame(v)
	if !strings.Contains(plain(frame), "~75%") || !strings.Contains(plain(frame), "~37%") || !strings.Contains(plain(frame), "cached") {
		t.Fatalf("refresh discarded the cached quota:\n%s", frame)
	}
	failed := UsageResult{Account: a, Err: "agy quota request: context deadline exceeded"}
	cache, err := loadCache(p)
	if err != nil {
		t.Fatal(err)
	}
	applyCachedUsageFallbackResult(cache, &failed)
	if len(failed.QuotaGroups) != 1 || failed.QuotaGroups[0].FiveHour == nil {
		t.Fatalf("cached quota missing: %+v", failed)
	}
	group := failed.QuotaGroups[0]
	if group.Weekly.Fresh || group.FiveHour.Fresh || group.Weekly.ResetsAt != fresh.QuotaGroups[0].Weekly.ResetsAt ||
		group.FiveHour.ResetsAt != fresh.QuotaGroups[0].FiveHour.ResetsAt {
		t.Fatalf("invalid cached quota: %+v", group)
	}
	if !strings.Contains(plain(accountNote(failed)), failed.Err) || !strings.Contains(plain(accountNote(failed)), "stale") {
		t.Fatalf("cached quota must disclose the failure: %s", accountNote(failed))
	}
	saveFreshCache(p, []UsageResult{failed})
	older := fresh
	older.QuotaGroups = []quotaGroup{{Name: "Gemini Models", Weekly: WeeklyUsage{FetchedAt: now.Add(-time.Hour)}}}
	saveFreshCache(p, []UsageResult{older})
	cache, err = loadCache(p)
	groups := cache.Agy[a.ID]
	if err != nil || len(groups) != 1 || groups[0].FiveHour == nil ||
		!groups[0].Weekly.FetchedAt.Equal(now) || !groups[0].Weekly.Fresh || !groups[0].FiveHour.Fresh {
		t.Fatalf("failed or older refresh overwrote the last good cache: %+v, %v", cache, err)
	}
}

package cx

import "testing"

func TestAgyRefreshAcceptsSlowResponses(t *testing.T) {
	p := makeTestPaths(t)
	installTestAgy(t)
	t.Setenv("TEST_AGY_DELAY", "7")
	accounts := []Account{
		{ID: "codex", Name: "codex"},
		{ID: "agy", Name: "agy", Subscription: agyPro},
	}
	a := accounts[1]
	credential := []byte(`{"id_token_email":"agy@example.com","token":{"refresh_token":"test"}}`)
	if err := atomicWrite(agyCredentialPath(p, a), credential, 0o600); err != nil {
		t.Fatal(err)
	}
	updates := fetchUsageUpdatesWithPriming(p, accounts, true)
	update, ok := <-updates
	if !ok || !update.Final || update.Index != 1 || update.Result.Err != "" || len(update.Result.QuotaGroups) != 2 {
		t.Fatalf("Antigravity refresh failed: %+v", update)
	}
	if _, ok := <-updates; ok {
		t.Fatal("Antigravity refresh queried another account")
	}
}

func TestQuotaPrimingNeededStartsFiveHourWhenWeeklyAlreadyStarted(t *testing.T) {
	r := UsageResult{
		Usage:    WeeklyUsage{WindowMinutes: 10080, WindowStarted: true},
		FiveHour: &WeeklyUsage{WindowMinutes: 300, WindowStarted: false},
	}
	needed, status := quotaPrimingNeeded(r)
	if !needed {
		t.Fatal("five-hour window should be primed when dashboard sees it unstarted")
	}
	if status != "starting 5-hour quota window…" {
		t.Fatalf("status=%q", status)
	}
}

func TestQuotaPrimingNeededStartsBothWindows(t *testing.T) {
	r := UsageResult{
		Usage:    WeeklyUsage{WindowMinutes: 10080, WindowStarted: false},
		FiveHour: &WeeklyUsage{WindowMinutes: 300, WindowStarted: false},
	}
	needed, status := quotaPrimingNeeded(r)
	if !needed || status != "starting 5-hour + weekly quota windows…" {
		t.Fatalf("needed=%v status=%q", needed, status)
	}
}

func TestQuotaPrimingNeededSkipsActiveWindows(t *testing.T) {
	r := UsageResult{
		Usage:    WeeklyUsage{WindowMinutes: 10080, WindowStarted: true},
		FiveHour: &WeeklyUsage{WindowMinutes: 300, WindowStarted: true},
	}
	needed, status := quotaPrimingNeeded(r)
	if needed || status != "" {
		t.Fatalf("needed=%v status=%q", needed, status)
	}
}

func TestQuotaPrimingNeededSkipsMissingFiveHourWhenWeeklyActive(t *testing.T) {
	r := UsageResult{Usage: WeeklyUsage{WindowMinutes: 10080, WindowStarted: true}}
	needed, status := quotaPrimingNeeded(r)
	if needed || status != "" {
		t.Fatalf("needed=%v status=%q", needed, status)
	}
}

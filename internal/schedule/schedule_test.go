package schedule

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestFromInitOptions_Thursday3AM_Toronto_WinterAndSummer(t *testing.T) {
	winter := time.Date(2026, time.December, 10, 12, 0, 0, 0, time.UTC)
	cfgWinter, err := FromInitOptions(InitOptions{
		EnableSchedule: true,
		Profile:        "preview",
		Provider:       "github",
		Timezone:       "America/Toronto",
		Days:           []string{"thu"},
		TimeOfDay:      "03:00",
		ReferenceTime:  winter,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// December in America/Toronto is EST (UTC-5): 03:00 EST == 08:00 UTC on Thursday (4).
	if cfgWinter.CronUTC != "0 8 * * 4" {
		t.Fatalf("expected winter cron '0 8 * * 4', got %q", cfgWinter.CronUTC)
	}
	if cfgWinter.DSTNotice == "" {
		t.Fatalf("expected DSTNotice for America/Toronto")
	}

	summer := time.Date(2026, time.July, 9, 12, 0, 0, 0, time.UTC)
	cfgSummer, err := FromInitOptions(InitOptions{
		EnableSchedule: true,
		Profile:        "preview",
		Provider:       "github",
		Timezone:       "America/Toronto",
		Days:           []string{"thu"},
		TimeOfDay:      "03:00",
		ReferenceTime:  summer,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// July in America/Toronto is EDT (UTC-4): 03:00 EDT == 07:00 UTC on Thursday (4).
	if cfgSummer.CronUTC != "0 7 * * 4" {
		t.Fatalf("expected summer cron '0 7 * * 4', got %q", cfgSummer.CronUTC)
	}
}

func TestBuildUTCCron_DayRolloverAcrossUTC(t *testing.T) {
	loc, err := time.LoadLocation("America/Los_Angeles")
	if err != nil {
		t.Fatalf("load LA: %v", err)
	}
	winter := time.Date(2026, time.December, 10, 12, 0, 0, 0, time.UTC)
	// Wednesday 21:00 PST (UTC-8) == Thursday 05:00 UTC (dow 4).
	cronExpr, err := BuildUTCCronAt(21, 0, []string{"wed"}, loc, winter)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cronExpr != "0 5 * * 4" {
		t.Fatalf("expected rollover cron '0 5 * * 4', got %q", cronExpr)
	}
}

func TestSaveLoadAndRenderAllProviders(t *testing.T) {
	dir := t.TempDir()
	winter := time.Date(2026, time.December, 10, 12, 0, 0, 0, time.UTC)

	for _, prov := range []string{"github", "codemagic", "bitrise"} {
		cfg, err := FromInitOptions(InitOptions{
			EnableSchedule: true,
			ScheduleName:   "qa-thursday",
			Profile:        "preview",
			Provider:       prov,
			Branch:         "main",
			Timezone:       "America/Toronto",
			Days:           []string{"thursday"},
			TimeOfDay:      "03:00",
			ReferenceTime:  winter,
		})
		if err != nil {
			t.Fatalf("FromInitOptions(%s): %v", prov, err)
		}

		subDir := filepath.Join(dir, prov)
		if err := os.MkdirAll(subDir, 0o755); err != nil {
			t.Fatal(err)
		}

		if _, err := Save(subDir, cfg); err != nil {
			t.Fatalf("Save(%s): %v", prov, err)
		}
		loaded, err := Load(subDir)
		if err != nil {
			t.Fatalf("Load(%s): %v", prov, err)
		}
		if loaded.CronUTC != "0 8 * * 4" {
			t.Fatalf("unexpected CronUTC: %q", loaded.CronUTC)
		}

		wfPath, err := WriteWorkflow(subDir, loaded)
		if err != nil {
			t.Fatalf("WriteWorkflow(%s): %v", prov, err)
		}
		raw, err := os.ReadFile(wfPath)
		if err != nil {
			t.Fatalf("read workflow(%s): %v", prov, err)
		}
		if !strings.Contains(string(raw), "0 8 * * 4") {
			t.Fatalf("expected cron '0 8 * * 4' in %s, got:\n%s", wfPath, string(raw))
		}
	}
}

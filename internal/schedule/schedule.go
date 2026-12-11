package schedule

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

const DefaultFileName = "builder.schedule.json"

// Provider identifies the supported CI provider.
type Provider string

const (
	ProviderGitHub    Provider = "github"
	ProviderCodemagic Provider = "codemagic"
	ProviderBitrise   Provider = "bitrise"
)

// Config defines scheduled build settings stored in builder.schedule.json.
type Config struct {
	Schema    string   `json:"$schema,omitempty"`
	Enabled   bool     `json:"enabled"`
	Name      string   `json:"name,omitempty"`
	Profile   string   `json:"profile"`
	Provider  Provider `json:"provider"`
	Branch    string   `json:"branch"`
	Timezone  string   `json:"timezone"`
	Days      []string `json:"days"`
	Time      string   `json:"time"`                // 24h HH:MM in local Timezone, e.g. "03:00"
	CronUTC   string   `json:"cronUTC"`             // Computed 5-field UTC cron, e.g. "0 8 * * 4"
	DSTNotice string   `json:"dstNotice,omitempty"` // Set when timezone has seasonal DST offset shifts
}

// InitOptions captures options passed to or collected during `builder init`.
type InitOptions struct {
	EnableSchedule bool
	ScheduleName   string
	Profile        string
	Provider       string
	Branch         string
	Timezone       string
	Days           []string
	TimeOfDay      string
	ReferenceTime  time.Time // Optional; defaults to time.Now()
}

var dayToCronDow = map[string]int{
	"sun": 0, "sunday": 0,
	"mon": 1, "monday": 1,
	"tue": 2, "tues": 2, "tuesday": 2,
	"wed": 3, "wednesday": 3,
	"thu": 4, "thur": 4, "thurs": 4, "thursday": 4,
	"fri": 5, "friday": 5,
	"sat": 6, "saturday": 6,
}

var cronDowToShort = []string{"sun", "mon", "tue", "wed", "thu", "fri", "sat"}

// FromInitOptions builds a validated Config and computes its UTC cron expression.
func FromInitOptions(opts InitOptions) (*Config, error) {
	tzName := strings.TrimSpace(opts.Timezone)
	if tzName == "" {
		tzName = "America/Toronto"
	}
	loc, err := time.LoadLocation(tzName)
	if err != nil {
		return nil, fmt.Errorf("invalid timezone %q: %w", tzName, err)
	}

	timeStr := strings.TrimSpace(opts.TimeOfDay)
	if timeStr == "" {
		timeStr = "03:00"
	}
	hour, minute, err := parseHHMM(timeStr)
	if err != nil {
		return nil, err
	}

	days := expandDayAliases(normalizeDays(opts.Days))
	if len(days) == 0 {
		days = []string{"thu"}
	}

	ref := opts.ReferenceTime
	if ref.IsZero() {
		ref = time.Now()
	}

	cronExpr, err := BuildUTCCronAt(hour, minute, days, loc, ref)
	if err != nil {
		return nil, err
	}

	name := strings.TrimSpace(opts.ScheduleName)
	if name == "" {
		name = fmt.Sprintf("%s-%s", strings.Join(days, "-"), strings.ReplaceAll(fmt.Sprintf("%02d%02d", hour, minute), ":", ""))
	}

	provider, err := normalizeProvider(opts.Provider)
	if err != nil {
		return nil, err
	}

	branch := strings.TrimSpace(opts.Branch)
	if branch == "" {
		branch = "main"
	}

	profile := strings.TrimSpace(opts.Profile)
	if profile == "" {
		profile = "preview"
	}

	cfg := &Config{
		Schema:    "./builder.schedule.schema.json",
		Enabled:   opts.EnableSchedule,
		Name:      name,
		Profile:   profile,
		Provider:  provider,
		Branch:    branch,
		Timezone:  tzName,
		Days:      days,
		Time:      fmt.Sprintf("%02d:%02d", hour, minute),
		CronUTC:   cronExpr,
		DSTNotice: checkDSTNotice(loc, ref.Year()),
	}
	return cfg, cfg.Validate()
}

// BuildUTCCron converts local hour/minute and day names into a 5-field UTC cron string using current date.
func BuildUTCCron(hour, minute int, days []string, loc *time.Location) (string, error) {
	return BuildUTCCronAt(hour, minute, days, loc, time.Now())
}

// BuildUTCCronAt converts local hour/minute and day names into a 5-field UTC cron string
// anchored at refTime (allowing deterministic testing and accurate DST offset resolution).
func BuildUTCCronAt(hour, minute int, days []string, loc *time.Location, refTime time.Time) (string, error) {
	if hour < 0 || hour > 23 || minute < 0 || minute > 59 {
		return "", fmt.Errorf("time out of range: %02d:%02d", hour, minute)
	}
	if loc == nil {
		loc = time.UTC
	}
	if refTime.IsZero() {
		refTime = time.Now()
	}

	normDays := expandDayAliases(normalizeDays(days))
	if len(normDays) == 0 || containsDay(normDays, "daily") || containsDay(normDays, "*") {
		localAnchor := time.Date(refTime.Year(), refTime.Month(), refTime.Day(), hour, minute, 0, 0, loc)
		utcTime := localAnchor.UTC()
		return fmt.Sprintf("%d %d * * *", utcTime.Minute(), utcTime.Hour()), nil
	}

	// Find the Sunday of refTime's week in local timezone to preserve exact DST offset for that week.
	localRef := refTime.In(loc)
	sundayOffset := -int(localRef.Weekday())
	weekSunday := time.Date(localRef.Year(), localRef.Month(), localRef.Day()+sundayOffset, 0, 0, 0, 0, loc)

	var utcDows []int
	seen := map[int]bool{}
	utcHour, utcMin := 0, 0

	for i, d := range normDays {
		baseDow, ok := dayToCronDow[d]
		if !ok {
			return "", fmt.Errorf("unsupported day %q", d)
		}
		localTarget := time.Date(weekSunday.Year(), weekSunday.Month(), weekSunday.Day()+baseDow, hour, minute, 0, 0, loc)
		utcTime := localTarget.UTC()
		if i == 0 {
			utcHour = utcTime.Hour()
			utcMin = utcTime.Minute()
		}
		dow := int(utcTime.Weekday())
		if !seen[dow] {
			seen[dow] = true
			utcDows = append(utcDows, dow)
		}
	}

	sort.Ints(utcDows)
	dowStrs := make([]string, len(utcDows))
	for i, d := range utcDows {
		dowStrs[i] = strconv.Itoa(d)
	}

	return fmt.Sprintf("%d %d * * %s", utcMin, utcHour, strings.Join(dowStrs, ",")), nil
}

// RefreshCron recalculates CronUTC and DSTNotice for the current date (useful when DST changes).
func (c *Config) RefreshCron(refTime time.Time) error {
	if c == nil {
		return errors.New("schedule config is nil")
	}
	loc, err := time.LoadLocation(c.Timezone)
	if err != nil {
		return fmt.Errorf("invalid timezone %q: %w", c.Timezone, err)
	}
	hour, minute, err := parseHHMM(c.Time)
	if err != nil {
		return err
	}
	if refTime.IsZero() {
		refTime = time.Now()
	}
	cronExpr, err := BuildUTCCronAt(hour, minute, c.Days, loc, refTime)
	if err != nil {
		return err
	}
	c.CronUTC = cronExpr
	c.DSTNotice = checkDSTNotice(loc, refTime.Year())
	return nil
}

// Validate checks invariants on Config.
func (c *Config) Validate() error {
	if c == nil {
		return errors.New("schedule config is nil")
	}
	if _, err := normalizeProvider(string(c.Provider)); err != nil {
		return err
	}
	if c.Enabled && strings.TrimSpace(c.CronUTC) == "" && strings.TrimSpace(c.Time) == "" {
		return errors.New("enabled schedule requires either cronUTC or time")
	}
	if strings.TrimSpace(c.Time) != "" {
		if _, _, err := parseHHMM(c.Time); err != nil {
			return err
		}
	}
	return nil
}

// Save writes builder.schedule.json to dir.
func Save(dir string, cfg *Config) (string, error) {
	if err := cfg.Validate(); err != nil {
		return "", err
	}
	path := filepath.Join(dir, DefaultFileName)
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return "", err
	}
	data = append(data, '\n')
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return "", err
	}
	return path, nil
}

// Load reads builder.schedule.json from dir.
func Load(dir string) (*Config, error) {
	path := filepath.Join(dir, DefaultFileName)
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var cfg Config
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return nil, err
	}
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	return &cfg, nil
}

func checkDSTNotice(loc *time.Location, year int) string {
	jan := time.Date(year, time.January, 15, 12, 0, 0, 0, loc)
	jul := time.Date(year, time.July, 15, 12, 0, 0, 0, loc)
	_, janOff := jan.Zone()
	_, julOff := jul.Zone()
	if janOff != julOff {
		return fmt.Sprintf("%s observes Daylight Saving Time; run 'builder schedule sync' after clock changes to keep local trigger time exact.", loc.String())
	}
	return ""
}

func normalizeProvider(raw string) (Provider, error) {
	p := Provider(strings.ToLower(strings.TrimSpace(raw)))
	if p == "" {
		return ProviderGitHub, nil
	}
	switch p {
	case ProviderGitHub, ProviderCodemagic, ProviderBitrise:
		return p, nil
	default:
		return "", fmt.Errorf("unsupported CI provider %q (expected github, codemagic, or bitrise)", raw)
	}
}

func parseHHMM(val string) (int, int, error) {
	parts := strings.Split(val, ":")
	if len(parts) != 2 {
		return 0, 0, fmt.Errorf("invalid time %q (expected HH:MM)", val)
	}
	h, err := strconv.Atoi(parts[0])
	if err != nil {
		return 0, 0, fmt.Errorf("invalid hour in %q: %w", val, err)
	}
	m, err := strconv.Atoi(parts[1])
	if err != nil {
		return 0, 0, fmt.Errorf("invalid minute in %q: %w", val, err)
	}
	if h < 0 || h > 23 || m < 0 || m > 59 {
		return 0, 0, fmt.Errorf("time out of bounds in %q", val)
	}
	return h, m, nil
}

func normalizeDays(days []string) []string {
	var out []string
	for _, d := range days {
		for _, token := range strings.Split(d, ",") {
			t := strings.ToLower(strings.TrimSpace(token))
			if t != "" {
				out = append(out, t)
			}
		}
	}
	return out
}

func expandDayAliases(days []string) []string {
	var out []string
	for _, d := range days {
		switch d {
		case "weekdays", "weekday":
			out = append(out, "mon", "tue", "wed", "thu", "fri")
		case "weekend", "weekends":
			out = append(out, "sat", "sun")
		default:
			if dow, ok := dayToCronDow[d]; ok {
				out = append(out, cronDowToShort[dow])
			} else {
				out = append(out, d)
			}
		}
	}
	return out
}

func containsDay(days []string, target string) bool {
	for _, d := range days {
		if d == target {
			return true
		}
	}
	return false
}

package main

import (
	"bufio"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/MobAI-App/ios-builder/internal/schedule"
	"github.com/spf13/cobra"
)

// ScheduleFlags holds CLI flags added to `builder init` and `builder schedule init`.
type ScheduleFlags struct {
	Schedule         bool
	ScheduleTime     string
	ScheduleDays     string
	ScheduleTZ       string
	ScheduleProf     string
	ScheduleProvider string
	ScheduleBranch   string
	ScheduleBatch    bool
}

// RegisterScheduleInitFlags attaches schedule options to the `init` Cobra command.
func RegisterScheduleInitFlags(cmd *cobra.Command, opts *ScheduleFlags) {
	cmd.Flags().BoolVar(&opts.Schedule, "schedule", false, "Enable scheduled builds by default during init")
	cmd.Flags().StringVar(&opts.ScheduleTime, "schedule-time", "03:00", "Local time of day (HH:MM, 24h) for scheduled builds")
	cmd.Flags().StringVar(&opts.ScheduleDays, "schedule-days", "thu", "Days of week (e.g. thu, weekdays, daily, mon,wed,fri)")
	cmd.Flags().StringVar(&opts.ScheduleTZ, "schedule-tz", "America/Toronto", "IANA timezone for schedule-time (e.g. America/Toronto, UTC)")
	cmd.Flags().StringVar(&opts.ScheduleProf, "schedule-profile", "preview", "Build profile to run on schedule")
	cmd.Flags().StringVar(&opts.ScheduleProvider, "schedule-provider", "github", "CI provider (github, codemagic, bitrise)")
	cmd.Flags().StringVar(&opts.ScheduleBranch, "schedule-branch", "main", "Git branch for scheduled builds")
	cmd.Flags().BoolVar(&opts.ScheduleBatch, "no-prompt", false, "Use flag values without interactive prompts")
}

// ResolveInitSchedule prompts interactively (unless --no-prompt is set or --schedule is explicitly passed)
// and writes builder.schedule.json plus the target CI workflow file when enabled.
func ResolveInitSchedule(repoRoot string, in io.Reader, out io.Writer, flags ScheduleFlags, scheduleFlagChanged bool) (*schedule.Config, error) {
	enable := flags.Schedule
	timeStr := flags.ScheduleTime
	daysStr := flags.ScheduleDays
	tzStr := flags.ScheduleTZ
	profStr := flags.ScheduleProf
	provStr := flags.ScheduleProvider
	branchStr := flags.ScheduleBranch

	if !flags.ScheduleBatch && !scheduleFlagChanged {
		reader := bufio.NewReader(in)
		fmt.Fprint(out, "Schedule builds automatically (e.g. 3:00 AM for Thursday QA)? [y/N]: ")
		ans, _ := reader.ReadString('\n')
		ans = strings.ToLower(strings.TrimSpace(ans))
		enable = ans == "y" || ans == "yes"

		if enable {
			fmt.Fprintf(out, "Time of day (24h HH:MM) [%s]: ", timeStr)
			if v, _ := reader.ReadString('\n'); strings.TrimSpace(v) != "" {
				timeStr = strings.TrimSpace(v)
			}

			fmt.Fprintf(out, "Days of week ('thu', 'weekdays', 'daily', or comma-separated) [%s]: ", daysStr)
			if v, _ := reader.ReadString('\n'); strings.TrimSpace(v) != "" {
				daysStr = strings.TrimSpace(v)
			}

			fmt.Fprintf(out, "Timezone [%s]: ", tzStr)
			if v, _ := reader.ReadString('\n'); strings.TrimSpace(v) != "" {
				tzStr = strings.TrimSpace(v)
			}

			fmt.Fprintf(out, "Build profile [%s]: ", profStr)
			if v, _ := reader.ReadString('\n'); strings.TrimSpace(v) != "" {
				profStr = strings.TrimSpace(v)
			}

			fmt.Fprintf(out, "CI provider (github, codemagic, bitrise) [%s]: ", provStr)
			if v, _ := reader.ReadString('\n'); strings.TrimSpace(v) != "" {
				provStr = strings.TrimSpace(v)
			}

			fmt.Fprintf(out, "Target branch [%s]: ", branchStr)
			if v, _ := reader.ReadString('\n'); strings.TrimSpace(v) != "" {
				branchStr = strings.TrimSpace(v)
			}
		}
	}

	if !enable {
		return nil, nil
	}

	cfg, err := schedule.FromInitOptions(schedule.InitOptions{
		EnableSchedule: true,
		Profile:        profStr,
		Provider:       provStr,
		Branch:         branchStr,
		Timezone:       tzStr,
		Days:           []string{daysStr},
		TimeOfDay:      timeStr,
	})
	if err != nil {
		return nil, err
	}

	cfgPath, err := schedule.Save(repoRoot, cfg)
	if err != nil {
		return nil, err
	}
	wfPath, err := schedule.WriteWorkflow(repoRoot, cfg)
	if err != nil {
		return nil, err
	}

	fmt.Fprintf(out, "Saved schedule config: %s (UTC cron: %s)\n", cfgPath, cfg.CronUTC)
	fmt.Fprintf(out, "Generated CI workflow: %s\n", wfPath)
	if cfg.DSTNotice != "" {
		fmt.Fprintf(out, "Note: %s\n", cfg.DSTNotice)
	}
	return cfg, nil
}

// NewScheduleCommand creates `builder schedule` with `init` and `sync` subcommands.
func NewScheduleCommand() *cobra.Command {
	schedCmd := &cobra.Command{
		Use:   "schedule",
		Short: "Manage scheduled iOS builds (builder.schedule.json)",
	}

	var flags ScheduleFlags
	initSub := &cobra.Command{
		Use:   "init",
		Short: "Configure builder.schedule.json and generate scheduled CI workflow",
		RunE: func(cmd *cobra.Command, args []string) error {
			_, err := ResolveInitSchedule(".", cmd.InOrStdin(), cmd.OutOrStdout(), flags, cmd.Flags().Changed("schedule"))
			return err
		},
	}
	RegisterScheduleInitFlags(initSub, &flags)

	syncSub := &cobra.Command{
		Use:   "sync",
		Short: "Regenerate UTC cron and CI workflow from builder.schedule.json",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := schedule.Load(".")
			if err != nil {
				return err
			}
			if err := cfg.RefreshCron(time.Now()); err != nil {
				return err
			}
			if _, err := schedule.Save(".", cfg); err != nil {
				return err
			}
			wfPath, err := schedule.WriteWorkflow(".", cfg)
			if err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Synced schedule (%s) -> %s\n", cfg.CronUTC, wfPath)
			return nil
		},
	}

	schedCmd.AddCommand(initSub, syncSub)
	return schedCmd
}

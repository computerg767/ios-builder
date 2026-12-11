# Scheduled iOS Builds Feature for `MobAI-App/ios-builder`

This guide walks you through setting up, testing, and using the **Scheduled iOS Builds** feature for [`MobAI-App/ios-builder`](https://github.com/MobAI-App/ios-builder).

It is designed for teams that want off-peak or recurring remote iOS builds—such as **3:00 AM** builds or **Thursday QA** builds before CI queues peak—configured either during `builder init` or anytime via `builder schedule` and `builder.schedule.json`.

---

## Features Included

- **Dedicated Schedule Config (`builder.schedule.json`)**: Stores your schedule cleanly in a standalone JSON file alongside `builder.schedule.schema.json` for editor validation and autocomplete.
- **Default & Custom Presets**: Defaults to **3:00 AM (`03:00`)** on **Thursdays (`thu`)** using the `preview` profile, while supporting `daily`, `weekdays`, `weekend`, or custom comma-separated days (`mon,wed,fri`).
- **`builder init` & `builder schedule` CLI Integration**: Supports both interactive prompts and non-interactive flags during `builder init` or `builder schedule init`, plus `builder schedule sync` to refresh UTC cron expressions and CI workflows.
- **DST-Aware Local-to-UTC Cron Conversion**: Converts local times and days into 5-field UTC cron expressions—handling day rollovers across midnight in UTC and detecting timezones with Daylight Saving Time shifts (such as `America/Toronto` or `America/Los_Angeles`).
- **Multi-Provider CI Workflow Generation**: Renders scheduled build configurations for **GitHub Actions** (`.github/workflows/ios-builder-scheduled.yml`), **Codemagic** (`codemagic.yaml`), and **Bitrise** (`bitrise.yml`).

---

## 1. Environment Setup (Fedora 45 & Go)

### Install Prerequisites on Fedora 45

Open a terminal and install Go, Git, and `unzip`:

```bash
sudo dnf install -y golang git unzip
go version
```

> **Note for Fedora Atomic (Silverblue / Kinoite):** Run the `dnf` command inside a `toolbox create && toolbox enter` container, or layer `golang` with `rpm-ostree install golang`.
>
> **Note for Go Module Downloads:** Fedora's Go package may default to `GOPROXY=direct` and `GOSUMDB=off`. If you pull external modules like `github.com/spf13/cobra` when building against upstream `ios-builder`, you can configure the standard Go proxy with:
> ```bash
> go env -w GOPROXY=https://proxy.golang.org,direct GOSUMDB=sum.golang.org
> ```

### Extract the Feature Bundle and Run Unit Tests

Unzip your feature archive (`ios-builder-schedule-feature-v5.zip`), initialize a module if one is not already present, and run the test suite:

```bash
unzip ios-builder-schedule-feature-v5.zip
cd ios-builder-schedule-feature-v5
([ -f go.mod ] || go mod init github.com/MobAI-App/ios-builder-schedule-preview)
go test -v ./internal/schedule/...
```

You should see passing tests for winter/summer timezone conversions, UTC day rollovers, and JSON save/load/render across `github`, `codemagic`, and `bitrise`.

---

## 2. Wiring Into a Local Clone of `MobAI-App/ios-builder`

To test the CLI commands end-to-end inside `MobAI-App/ios-builder`:

1. **Clone `MobAI-App/ios-builder`** into a workspace directory alongside the extracted feature folder:
   ```bash
   git clone https://github.com/MobAI-App/ios-builder.git
   ```
2. **Copy the feature files** into the repository:
   ```bash
   cp -r ios-builder-schedule-feature-v5/internal/schedule ios-builder/internal/
   cp ios-builder-schedule-feature-v5/builder.schedule.schema.json ios-builder/
   cp ios-builder-schedule-feature-v5/cmd/builder/schedule_cmd.go ios-builder/cmd/builder/
   ```
3. **Update the import path** in `ios-builder/cmd/builder/schedule_cmd.go` so it matches the upstream `go.mod` module path (for example, `github.com/MobAI-App/ios-builder/internal/schedule`).
4. **Register the flags and subcommand** in `ios-builder/cmd/builder/`:
   - Call `RegisterScheduleInitFlags` on your `init` Cobra command and call `ResolveInitSchedule` during `init` execution.
   - Add `NewScheduleCommand()` to the root Cobra command so `builder schedule init` and `builder schedule sync` are available.
5. **Build and run tests**:
   ```bash
   cd ios-builder
   go test ./...
   go build -o builder ./cmd/builder
   ```

---

## 3. Configuring Schedules

### Option A: During `builder init` or `builder schedule init` (Interactive or Flags)

Run interactively (defaults to prompting for schedule setup, `03:00`, `thu`, `America/Toronto`, `preview`, `github`, and `main`):

```bash
./builder schedule init
```

Or pass flags non-interactively with `--no-prompt`:

```bash
./builder schedule init \
  --schedule \
  --schedule-time "03:00" \
  --schedule-days "thu" \
  --schedule-tz "America/Toronto" \
  --schedule-profile "preview" \
  --schedule-provider "github" \
  --schedule-branch "main" \
  --no-prompt
```

### Option B: Edit `builder.schedule.json` Directly

Example `builder.schedule.json`:

```json
{
  "$schema": "./builder.schedule.schema.json",
  "enabled": true,
  "name": "thursday-qa-3am",
  "profile": "preview",
  "provider": "github",
  "branch": "main",
  "timezone": "America/Toronto",
  "days": [
    "thu"
  ],
  "time": "03:00",
  "cronUTC": "0 8 * * 4",
  "dstNotice": "America/Toronto observes Daylight Saving Time; run 'builder schedule sync' after clock changes to keep local trigger time exact."
}
```

After editing `builder.schedule.json`—or after Daylight Saving Time clock transitions—run:

```bash
./builder schedule sync
```

This recalculates `cronUTC` and re-renders the CI workflow file for your configured `provider` (`github`, `codemagic`, or `bitrise`).

---

## 4. Important Notes

- **UTC Cron & Daylight Saving Time**: Schedulers such as GitHub Actions evaluate `cron` expressions in **UTC**. If your timezone observes DST, a static UTC cron shifts by one hour when clocks change; running `builder schedule sync` updates `cronUTC` and rewrites the workflow file.
- **Manual vs. Scheduled Builds**: Ad-hoc `builder ios build` commands continue to work independently (including snapshot/dispatch workflows), while generated scheduled workflows allow both scheduled runs and manual `workflow_dispatch` triggers where supported.
- **Contributing Upstream**: If you want to propose this feature to `MobAI-App/ios-builder`, fork the repository, create a feature branch, copy in the schedule files and CLI wiring, run `go test ./...`, and open a Pull Request or share your branch with the maintainers.
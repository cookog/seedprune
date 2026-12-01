# seedprune — Flexible Auto-Removal for qBittorrent

A lightweight Go daemon that monitors torrents in qBittorrent and automatically
removes, pauses, or tags them based on user-defined YAML rules.

**No rules are hardcoded.** Define your own strategy: enforce ratio/seed-time rules,
trim slow seeders, enforce disk-space thresholds, tag torrents for review,
or any combination — all expressed in a simple YAML config.

## Quick Start

### 1. Install

**Docker image (recommended):**

```bash
docker pull ghcr.io/cookog/seedprune:latest
```

**go install** (Go ≥ 1.24):

```bash
go install github.com/cookog/seedprune/cmd/seedprune@latest
```

**From source** (development):

```bash
go build -o seedprune ./cmd/seedprune
```

### 2. Create your config

```bash
cp config.example.yml config.yml
# Edit config.yml — set qBittorrent URL/credentials, define your rules
```

### 3. Run

```bash
seedprune --config config.yml
# Dry run first to see what would happen:
seedprune --config config.yml --dry-run
```

### 4. Docker

```bash
docker run --rm \
  -v "$PWD/config.yml:/config/config.yml:ro" \
  ghcr.io/cookog/seedprune:latest
```

### 5. Docker Compose

```yaml
services:
  seedprune:
    build: .
    restart: unless-stopped
    volumes:
      - ./config.yml:/config/config.yml:ro
    environment:
      - TZ=UTC
```

### Secrets via environment variables

Any `$VAR` or `${VAR}` reference in the config file is substituted from the
environment before it is parsed, so credentials don't have to live in the file:

```yaml
qbit:
  url: "http://localhost:8080"
  username: "admin"
  password: "${QBIT_PASSWORD}"
```

```bash
QBIT_PASSWORD=adminadmin go run ./cmd/seedprune --config config.yml
```

A reference to an **unset** variable is a load error (the tool exits before
doing anything). A variable that is set but empty expands to an empty string;
required fields like `qbit.password` are then rejected by validation.

## How It Works

```
┌──────────┐     ┌─────────────┐     ┌──────────┐
│ qBittorrent │────▶│  Rule Engine │────▶│ Actions  │
│   WebUI API  │     │  (filters →  │     │ remove   │
│              │     │  conditions  │     │ pause    │
│  /torrents/  │     │  → strategy) │     │ tag      │
│  /sync/      │     └─────────────┘     │ notify   │
└──────────────┘                         └──────────┘
                                               │
                                          ┌────▼─────┐
                                          │ Notifications │
                                          │ Discord/Gotify│
                                          │ Webhook       │
                                          └──────────────┘
```

1. **Fetch** — Pull all torrents and server state from qBittorrent
2. **Filter** — Narrow torrents by category, tracker, status, and tags
3. **Evaluate** — Check recursive AND/OR/NOT conditions (ratio, speed, age, etc.)
4. **Order** — Apply removal strategy when disk-space thresholds trigger
5. **Act** — Remove, pause, or tag torrents (once per run per torrent)
6. **Notify** — Send summary via Discord, Gotify, or custom webhook

## Configuration Reference

| Section | Key | Description |
|---|---|---|
| `qbit` | `url` | qBittorrent WebUI URL |
| `qbit` | `username` / `password` | WebUI credentials (optional if `bypass_auth: true`) |
| `qbit` | `bypass_auth` | Skip login when qBittorrent has bypass enabled |
| `qbit` | `timeout` | Request timeout (`30s`) |
| `qbit` | `retry` | Retry count on failure |
| `schedule` | `mode` | `once` or `daemon` |
| `schedule` | `interval` | Check interval in daemon mode (`15m`) |
| `schedule` | `run_on_start` | Run immediately on startup |
| `defaults` | `delete_data` | Whether to delete torrent data files |
| `defaults` | `dry_run` | Log actions without performing them |
| `notifications` | `discord` / `gotify` / `webhook` | Notification channels (all optional) |

### Notifications

Configure any combination of the three channels — seedprune sends the run summary to
each one. Test your setup with `seedprune --config config.yml --test-notify`.

```yaml
notifications:
  discord:
    webhook_url: "https://discord.com/api/webhooks/YOUR_WEBHOOK"
  gotify:
    url: "https://gotify.example.com"
    token: "${GOTIFY_TOKEN}"        # env var substitution works here too
  webhook:
    url: "https://my-hooks.example.com/seedprune"
    headers:                        # optional
      Authorization: "Bearer my-token"
```

### Rule Structure

Each rule has:

| Field | Required | Description |
|---|---|---|
| `name` | yes | Rule name — shown in logs and notifications |
| `description` | no | Free-form note describing what the rule does |
| `enabled` | no | `true`/`false` toggle (default `true`) — disable a rule without deleting it |
| `filters` | no | Narrow which torrents the rule applies to (see [Filters](#filters)) |
| `condition` | no | Recursive AND/OR/NOT tree of field comparisons or a `disk_space` check (see [Conditions](#conditions)) |
| `strategy` | no | Removal ordering — **only for disk-space rules** (see [Removal Strategies](#removal-strategies)) |
| `action` | yes | What to do: `remove`, `pause`, `tag`, or `notify_only` (see [Actions](#actions)) |

`filters` and `condition` are optional — if both are omitted the rule matches every
torrent, which is what you want for a global disk-space rule.

### Filters

All optional; omit a key to not filter on it. Each comes in a plain and an
`excluded_*` variant.

| Key | Meaning |
|---|---|
| `categories` | Category names |
| `trackers` | Tracker URL substrings (case-insensitive) |
| `status` | Torrent states (`uploading`, `pausedUP`, `stalledUP`, …) |
| `tags` | Tag names |

### Conditions

A `condition` is a recursive tree; each node sets exactly one of `all`, `any`, `not`,
or a leaf:

- **`all`** — AND, every child must be true
- **`any`** — OR, at least one child must be true
- **`not`** — negates its child
- **leaf** — `{ field, op, value }` or `{ disk_space: {…} }` (see [Disk-Space Condition](#disk-space-condition))

### Removal Strategies

Used only by rules whose condition includes a `disk_space` check — they order which
torrents are removed first once the disk threshold is crossed. **Default: `remove_largest`.**

| Strategy | Removes first |
|---|---|
| `remove_largest` | biggest torrents |
| `remove_smallest` | smallest torrents |
| `remove_oldest` | longest-added torrents |
| `remove_newest` | most recently added torrents |
| `remove_lowest_ratio` | worst share ratio |
| `remove_highest_ratio` | best share ratio |
| `remove_slowest` | slowest average upload speed |
| `remove_fastest` | fastest average upload speed |

### Disk-Space Condition

A `disk_space` leaf triggers the rule (and its `strategy`) when the checked path's free
space drops below a threshold. `path` is required; set either or both thresholds — the
condition triggers if **either** one is crossed.

```yaml
condition:
  disk_space:
    path: "/downloads"        # path to check (required)
    min_free_gb: 50            # trigger if less than 50 GiB free
    min_free_percent: 10.0     # trigger if less than 10% of the disk is free
```

### Actions

| `type` | Extra fields | Effect |
|---|---|---|
| `remove` | `delete_data: true` (optional) | Remove the torrent; also delete its data files if set — a per-action override of `defaults.delete_data` |
| `pause` | — | Pause the torrent |
| `tag` | `tag_with: "name"` (required) | Assign a tag |
| `notify_only` | — | Send a notification, take no other action |

### Available Fields

`ratio`, `seeding_time_hours`, `time_active_hours`, `added_hours`, `size_gb`,
`uploaded_gb`, `downloaded_gb`, `upload_speed_kbps`, `download_speed_kbps`,
`avg_upload_speed_kbps`, `avg_download_speed_kbps`, `progress`, `num_seeds`,
`num_leechs`, `num_complete`, `num_incomplete`, `last_activity_hours`

### Operators

`gt`, `gte`, `lt`, `lte`, `eq`, `neq`

## Example Rules

### Ratio / Seed-Time Minimums

```yaml
- name: "ratio-or-time"
  filters:
    categories: ["movies"]
    status: ["uploading", "stalledUP"]
  condition:
    any:
      - field: ratio
        op: gte
        value: 1.0
      - field: seeding_time_hours
        op: gte
        value: 336
  action:
    type: remove
```

### Keep Fast Seeders, Remove Slow Ones

```yaml
- name: "slow-seeder-removal"
  filters:
    status: ["uploading", "stalledUP"]
  condition:
    all:
      - field: ratio
        op: gte
        value: 1.0
      - field: avg_upload_speed_kbps
        op: lt
        value: 50
      - field: seeding_time_hours
        op: gte
        value: 48
  action:
    type: remove
```

### Disk Space Emergency

```yaml
- name: "disk-saver"
  filters:
    status: ["uploading", "stalledUP", "pausedUP"]
  condition:
    disk_space:
      path: "/downloads"
      min_free_percent: 15.0
  strategy: remove_largest
  action:
    type: remove
    delete_data: true
```

### Tag for Manual Review

```yaml
- name: "flag-need-review"
  filters:
    categories: ["movies"]
  condition:
    field: num_leechs
    op: lt
    value: 1
  action:
    type: tag
    tag_with: "review"
```

## CLI Flags

| Flag | Default | Description |
|---|---|---|
| `--version` | `false` | Print version information and exit |
| `--config` | `$SEEDPRUNE_CONFIG` or `config.yml` | Path to YAML config file |
| `--dry-run` | from config | Log actions without performing them |
| `--view` | `false` | Print the parsed configuration (with defaults applied) and exit |
| `--test-notify` | `false` | Send a test message to all notifiers and exit |

## Directory Structure

```
.
├── cmd/seedprune/main.go        # Entry point
├── internal/
│   ├── config/                 # YAML parsing, validation, defaults
│   ├── engine/                 # Rule evaluation, conditions, disk-space
│   ├── notify/                 # Discord, Gotify, webhook notifiers
│   ├── qbittorrent/            # QBittorrent API client and types
│   ├── scheduler/              # Run loop (once or daemon)
│   └── version/                # Build version (--version flag)
├── Dockerfile
├── docker-compose.yml
├── config.example.yml
├── go.mod
├── LICENSE
└── README.md
```

## Building from Source

```bash
go mod tidy
go build -o seedprune ./cmd/seedprune

# Or the container (dev image — releases are published to GHCR automatically)
docker build -t seedprune .
```

## Releases

Releases use semantic versioning (`vX.Y.Z`). Pushing a tag builds and tests
the code, publishes a Docker image to [GHCR](https://ghcr.io/cookog/seedprune)
(tagged `vX.Y.Z`, `X.Y.Z`, and `latest`), and creates a GitHub release. The
version is stamped into the binary — check it with `seedprune --version`.

## License

MIT — see [LICENSE](LICENSE)

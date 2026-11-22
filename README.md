# garmin-go-mcp

An MCP server, written in Go with the official [MCP Go SDK](https://github.com/modelcontextprotocol/go-sdk), that gives an AI assistant read-only access to your own Garmin Connect data through Garmin's official [Personal API](https://developer.garmin.com/gc-developer-program/personal/personal-api/).

It uses a Personal API key, not your Garmin password.

## Setup

1. Create a key at [connect.garmin.com/app/settings/personalApiToken](https://connect.garmin.com/app/settings/personalApiToken). Pick an expiry (30 days to one year). Garmin shows the key only once.
2. Build and save the key:

   ```bash
   go build -o garmin-go-mcp .
   ./garmin-go-mcp login      # paste the key (input is hidden); it is checked before saving
   ./garmin-go-mcp status     # checks the saved key works
   ```

   You can also pipe it in: `pbpaste | ./garmin-go-mcp login`.

3. Register the server with Claude Code:

   ```bash
   claude mcp add garmin -- "$(pwd)/garmin-go-mcp"
   ```

The key is saved to `~/.config/garmin/connect-personal-api-key` (owner-only), the same file Garmin's own `gc-personal` CLI reads. The server exchanges it for an access token valid up to 24 hours and renews the token itself; tokens are kept in memory only.

When the key expires (Garmin emails about a week before), create a new one and run `login` again. No restart is needed.

## Logging out

```bash
./garmin-go-mcp logout
```

This deletes the saved key. To revoke it at Garmin, which also invalidates every token issued from it, delete the key on the [Personal API key page](https://connect.garmin.com/app/settings/personalApiToken).

## Tools

| Tool | Returns |
|---|---|
| `list_activities` | Recent activities with summary stats; filter by type, sub-type and date |
| `get_activity` | Full details for one activity |
| `get_activity_workouts` | Workouts associated with an activity |
| `get_activity_types` | Type keys for `list_activities` filters |
| `get_daily_summaries` | Steps, calories, intensity minutes, resting HR, stress, Body Battery per day |
| `get_sleep` | One night's sleep detail |
| `get_sleep_summaries` | Sleep per night over a range |
| `get_heart_rate` | Resting, min and max heart rate for a day |
| `get_hrv` / `get_hrv_summaries` | Overnight HRV for a night, or per night over a range |
| `get_stress` | Daily stress over a range |
| `get_steps` | Daily steps over a range |
| `get_body_battery` | Body Battery per day over a range |
| `get_spo2` | Pulse ox and acclimation for a day |
| `get_weight` | Weight and body composition over a range |
| `get_vo2max` | VO2 max per day over a range |
| `get_fitness_age` | Fitness age |
| `get_heart_rate_zones` | Configured heart rate zones |
| `get_profile_settings` | Profile settings and units |

Dates are `YYYY-MM-DD` and default to today; ranges default to the last 7 days and span at most 92 days. Nested arrays longer than 100 items (per-minute time series) are left out of results to keep them small.

The Personal API also has hydration, food log, weight goal and menstrual cycle endpoints that this server doesn't expose yet. See the [Swagger reference](https://developer.garmin.com/gc-developer-program/personal/swagger-docs/) for the full list.

## Configuration

| Variable | Purpose |
|---|---|
| `GARMIN_PERSONAL_API_KEY` | The key itself; overrides the key file |
| `GARMIN_PERSONAL_API_KEY_FILE` | Key file location |
| `GARMIN_PERSONAL_API_BASE_URL` | API host; default `https://personal.connectapi.garmin.com` |

## Development

```bash
go test ./...
```

Tests run against a fake Personal API and need no key or network.

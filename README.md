# garmin-go-mcp: Garmin Connect MCP server in Go

Ask Claude, Cursor or any MCP client about your own Garmin data: sleep, HRV, Body Battery, stress, steps, heart rate, VO2 max, weight and activities. `garmin-go-mcp` is a read-only [Model Context Protocol](https://modelcontextprotocol.io) server that talks to Garmin's official [Personal API](https://developer.garmin.com/gc-developer-program/personal/personal-api/), built with the official [MCP Go SDK](https://github.com/modelcontextprotocol/go-sdk).

- **Official API, no password.** It uses a Garmin Personal API key that you create and can revoke, not your Garmin password, and no scraping.
- **Read-only.** All 19 tools only read data, and every tool is marked read-only for your MCP client.
- **One small binary.** No Python or Node runtime to install. Works on macOS, Linux and Windows.
- **Private by default.** Your key stays on your machine, and data goes only between your computer and Garmin.

## Quickstart

1. Create a Personal API key at [connect.garmin.com/app/settings/personalApiToken](https://connect.garmin.com/app/settings/personalApiToken). Pick an expiry (30 days to one year). Garmin shows the key only once.
2. Install and save the key (needs Go 1.26 or later):

   ```bash
   go install github.com/peiyee/garmin-go-mcp@latest
   garmin-go-mcp login      # paste the key (input is hidden); it is checked before saving
   garmin-go-mcp status     # checks the saved key works
   ```

   You can also pipe it in: `pbpaste | garmin-go-mcp login`.

3. Add the server to your MCP client.

   **Claude Code**

   ```bash
   claude mcp add garmin -- "$(go env GOPATH)/bin/garmin-go-mcp"
   ```

   **Claude Desktop, Cursor and other clients** (`claude_desktop_config.json`, `.cursor/mcp.json`, and similar)

   ```json
   {
     "mcpServers": {
       "garmin": {
         "command": "/full/path/to/garmin-go-mcp"
       }
     }
   }
   ```

   Run `echo "$(go env GOPATH)/bin/garmin-go-mcp"` to get the full path.

To build from source instead: `git clone https://github.com/peiyee/garmin-go-mcp && cd garmin-go-mcp && go build -o garmin-go-mcp .`

## Example prompts

- "How did I sleep this week, and how does my HRV compare with last week?"
- "Summarise my runs from the last 30 days: distance, pace and heart rate."
- "Was my Body Battery lower on days after hard workouts?"
- "Show my resting heart rate and stress trend for the past month."
- "What's my VO2 max and fitness age, and how have they changed?"
- "Plot my weight and body fat over the last 90 days."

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

## How the key is stored

The key is saved to `~/.config/garmin/connect-personal-api-key` (owner-only), the same file Garmin's own `gc-personal` CLI reads. The server exchanges it for an access token valid up to 24 hours and renews the token itself; tokens are kept in memory only.

When the key expires (Garmin emails about a week before), create a new one and run `login` again. No restart is needed.

### Logging out

```bash
garmin-go-mcp logout
```

This deletes the saved key. To revoke it at Garmin, which also invalidates every token issued from it, delete the key on the [Personal API key page](https://connect.garmin.com/app/settings/personalApiToken).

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

<!-- After Glama lists the server, add its badge and link here, e.g.:
## Try it on Glama
Browse the tools, check the quality score and test the server in MCP Inspector on [Glama](GLAMA_LISTING_URL).
-->

## License

MIT. See [LICENSE](LICENSE).

---

Not affiliated with or endorsed by Garmin. Garmin and Garmin Connect are trademarks of Garmin Ltd. or its subsidiaries.

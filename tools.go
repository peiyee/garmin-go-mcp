package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/peiyee/garmin-go-mcp/internal/garmin"
)

const (
	// maxArrayItems caps nested arrays in tool output. Garmin embeds
	// per-minute time series (heart rate, stress, sleep movement) that would
	// flood the model's context; the summaries around them carry the useful
	// numbers.
	maxArrayItems = 100
	// maxRangeDays keeps a range's per-day array under maxArrayItems.
	maxRangeDays = 92
)

type dateArgs struct {
	Date string `json:"date,omitempty" jsonschema:"Calendar date as YYYY-MM-DD. Defaults to today."`
}

type rangeArgs struct {
	StartDate string `json:"start_date,omitempty" jsonschema:"First day as YYYY-MM-DD. Defaults to 6 days before end_date (a 7-day range)."`
	EndDate   string `json:"end_date,omitempty" jsonschema:"Last day as YYYY-MM-DD, inclusive. Defaults to today. Ranges can span at most 92 days."`
}

type noArgs struct{}

type listActivitiesArgs struct {
	Limit           int    `json:"limit,omitempty" jsonschema:"How many activities to return, 1-50. Defaults to 10."`
	Start           int    `json:"start,omitempty" jsonschema:"Offset for paging; 0 is the most recent activity."`
	ActivityType    string `json:"activity_type,omitempty" jsonschema:"Parent type key, e.g. running, cycling, swimming. See get_activity_types."`
	ActivitySubType string `json:"activity_sub_type,omitempty" jsonschema:"Child type key under activity_type, e.g. trail_running. See get_activity_types."`
	StartDate       string `json:"start_date,omitempty" jsonschema:"Only activities on or after this date (YYYY-MM-DD)."`
	EndDate         string `json:"end_date,omitempty" jsonschema:"Only activities on or before this date (YYYY-MM-DD)."`
}

type activityArgs struct {
	ActivityID int64 `json:"activity_id" jsonschema:"Activity id from list_activities."`
}

func registerTools(s *mcp.Server, c *garmin.Client) {
	// Activities
	mcp.AddTool(s, tool("list_activities",
		"List recorded activities, newest first, with summary stats (distance in metres, durations in seconds, speed in m/s)."),
		func(ctx context.Context, _ *mcp.CallToolRequest, a listActivitiesArgs) (*mcp.CallToolResult, any, error) {
			return listActivities(ctx, c, a)
		})
	addActivityTool(s, c, "get_activity",
		"Full summary and details for one activity.", "")
	addActivityTool(s, c, "get_activity_workouts",
		"Workouts associated with one activity, e.g. the planned workout steps it followed.", "/workouts")
	addPlainTool(s, c, "get_activity_types",
		"Activity type keys (parent types and their sub-types) accepted by list_activities' filters.",
		"/activity-service/activity/activityTypes/simple")

	// Daily health
	addRangeTool(s, c, "get_daily_summaries",
		"Daily summaries per day over a range: steps, calories, distance, floors, intensity minutes, resting heart rate, stress and Body Battery.",
		func(start, end string) (string, url.Values) {
			return "/usersummary-service/v2/dailysummaries", url.Values{"startDate": {start}, "endDate": {end}}
		})
	addDateTool(s, c, "get_sleep",
		"Detailed sleep for one night (the date the night ends): duration, sleep stages and sleep score.",
		func(date string) (string, url.Values) {
			return "/sleep-service/sleep/dailySleep", url.Values{"date": {date}}
		})
	addRangeTool(s, c, "get_sleep_summaries",
		"Sleep summaries per night over a range. Use for trends; use get_sleep for one night's detail.",
		func(start, end string) (string, url.Values) {
			return "/sleep-service/sleep/dailySleepSummariesByDate", url.Values{"startDate": {start}, "endDate": {end}}
		})
	addDateTool(s, c, "get_heart_rate",
		"Heart rate for one day: resting, minimum and maximum.",
		func(date string) (string, url.Values) {
			return "/wellness-service/wellness/dailyHeartRate", url.Values{"date": {date}}
		})
	addDateTool(s, c, "get_hrv",
		"Overnight heart rate variability (HRV) summary and readings for one night.",
		func(date string) (string, url.Values) { return "/hrv-service/hrv/" + date, nil })
	addRangeTool(s, c, "get_hrv_summaries",
		"Overnight HRV summaries per night over a range, with baseline and status.",
		func(start, end string) (string, url.Values) {
			return "/hrv-service/hrv/daily/" + start + "/" + end, nil
		})
	addRangeTool(s, c, "get_stress",
		"Daily stress statistics per day over a range.",
		func(start, end string) (string, url.Values) {
			return "/usersummary-service/stats/stress/daily/" + start + "/" + end, nil
		})
	addRangeTool(s, c, "get_steps",
		"Daily step counts and step goals per day over a range.",
		func(start, end string) (string, url.Values) {
			return "/usersummary-service/stats/steps/daily/" + start + "/" + end, nil
		})
	addRangeTool(s, c, "get_body_battery",
		"Body Battery per day over a range: charged, drained, highest and lowest values.",
		func(start, end string) (string, url.Values) {
			return "/wellness-service/wellness/bodyBattery/reports/daily", url.Values{"startDate": {start}, "endDate": {end}}
		})
	addDateTool(s, c, "get_spo2",
		"Pulse ox (SpO2) and altitude acclimation for one day.",
		func(date string) (string, url.Values) {
			return "/wellness-service/wellness/daily/spo2acclimation/" + date, nil
		})
	addRangeTool(s, c, "get_weight",
		"Weight and body composition measurements over a range.",
		func(start, end string) (string, url.Values) {
			return "/weight-service/weight/range/" + start + "/" + end, url.Values{"includeAll": {"true"}}
		})

	// Fitness
	addRangeTool(s, c, "get_vo2max",
		"VO2 max estimates per day over a range.",
		func(start, end string) (string, url.Values) {
			return "/metrics-service/metrics/maxmet/daily/" + start + "/" + end, nil
		})
	addDateTool(s, c, "get_fitness_age",
		"Fitness age as of a date, with the factors behind it.",
		func(date string) (string, url.Values) { return "/fitnessage-service/fitnessage/v2/" + date, nil })
	addPlainTool(s, c, "get_heart_rate_zones",
		"The user's configured heart rate zones.",
		"/biometric-service/heartRateZones/v2")
	addPlainTool(s, c, "get_profile_settings",
		"The user's profile settings: units, measurements such as height and weight, and preferences.",
		"/userprofile-service/userprofile/settings")
}

func tool(name, description string) *mcp.Tool {
	return &mcp.Tool{
		Name:        name,
		Description: description,
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true},
	}
}

func addPlainTool(s *mcp.Server, c *garmin.Client, name, description, path string) {
	mcp.AddTool(s, tool(name, description),
		func(ctx context.Context, _ *mcp.CallToolRequest, _ noArgs) (*mcp.CallToolResult, any, error) {
			return fetch(ctx, c, path, nil)
		})
}

func addActivityTool(s *mcp.Server, c *garmin.Client, name, description, suffix string) {
	mcp.AddTool(s, tool(name, description),
		func(ctx context.Context, _ *mcp.CallToolRequest, a activityArgs) (*mcp.CallToolResult, any, error) {
			if a.ActivityID <= 0 {
				return nil, nil, fmt.Errorf("activity_id must be a positive integer")
			}
			return fetch(ctx, c, "/activity-service/activity/"+strconv.FormatInt(a.ActivityID, 10)+suffix, nil)
		})
}

func addDateTool(s *mcp.Server, c *garmin.Client, name, description string,
	endpoint func(date string) (string, url.Values)) {
	mcp.AddTool(s, tool(name, description),
		func(ctx context.Context, _ *mcp.CallToolRequest, a dateArgs) (*mcp.CallToolResult, any, error) {
			d, err := parseDate(a.Date, today())
			if err != nil {
				return nil, nil, err
			}
			path, query := endpoint(d.Format(time.DateOnly))
			return fetch(ctx, c, path, query)
		})
}

func addRangeTool(s *mcp.Server, c *garmin.Client, name, description string,
	endpoint func(start, end string) (string, url.Values)) {
	mcp.AddTool(s, tool(name, description),
		func(ctx context.Context, _ *mcp.CallToolRequest, a rangeArgs) (*mcp.CallToolResult, any, error) {
			start, end, err := parseRange(a)
			if err != nil {
				return nil, nil, err
			}
			path, query := endpoint(start, end)
			return fetch(ctx, c, path, query)
		})
}

func today() time.Time {
	y, m, d := time.Now().Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// parseDate validates a YYYY-MM-DD string. Dates go into URL paths, so
// anything that is not a real date is rejected.
func parseDate(s string, fallback time.Time) (time.Time, error) {
	if s == "" {
		return fallback, nil
	}
	d, err := time.Parse(time.DateOnly, s)
	if err != nil {
		return time.Time{}, fmt.Errorf("invalid date %q: use YYYY-MM-DD", s)
	}
	return d, nil
}

func parseRange(a rangeArgs) (string, string, error) {
	end, err := parseDate(a.EndDate, today())
	if err != nil {
		return "", "", err
	}
	start, err := parseDate(a.StartDate, end.AddDate(0, 0, -6))
	if err != nil {
		return "", "", err
	}
	if start.After(end) {
		return "", "", fmt.Errorf("start_date %s is after end_date %s", start.Format(time.DateOnly), end.Format(time.DateOnly))
	}
	if days := int(end.Sub(start).Hours()/24) + 1; days > maxRangeDays {
		return "", "", fmt.Errorf("range is %d days; the maximum is %d, so split it into smaller ranges", days, maxRangeDays)
	}
	return start.Format(time.DateOnly), end.Format(time.DateOnly), nil
}

func fetch(ctx context.Context, c *garmin.Client, path string, query url.Values) (*mcp.CallToolResult, any, error) {
	v, err := getJSON(ctx, c, path, query)
	if err != nil {
		return nil, nil, err
	}
	if list, ok := v.([]any); ok {
		// Keep a top-level list (one entry per day) whole; prune inside it.
		for i, e := range list {
			list[i] = prune(e)
		}
		return jsonResult(list)
	}
	return jsonResult(prune(v))
}

func getJSON(ctx context.Context, c *garmin.Client, path string, query url.Values) (any, error) {
	raw, err := c.Get(ctx, path, query)
	if err != nil {
		return nil, err
	}
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		return nil, fmt.Errorf("Garmin returned invalid JSON: %w", err)
	}
	return v, nil
}

func jsonResult(v any) (*mcp.CallToolResult, any, error) {
	if v == nil {
		return textResult("No data for this request."), nil, nil
	}
	b, err := json.Marshal(v)
	if err != nil {
		return nil, nil, err
	}
	return textResult(string(b)), nil, nil
}

func textResult(s string) *mcp.CallToolResult {
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: s}}}
}

// prune drops nulls and replaces arrays longer than maxArrayItems with a note.
func prune(v any) any {
	switch t := v.(type) {
	case map[string]any:
		for k, e := range t {
			if e == nil {
				delete(t, k)
				continue
			}
			t[k] = prune(e)
		}
	case []any:
		if len(t) > maxArrayItems {
			return fmt.Sprintf("[%d items omitted]", len(t))
		}
		for i, e := range t {
			t[i] = prune(e)
		}
	}
	return v
}

// activityFields are the keys kept from each activity in list_activities;
// full activity objects have well over 100 fields.
var activityFields = []string{
	"activityId", "activityName", "startTimeLocal", "locationName",
	"distance", "duration", "movingDuration", "elevationGain", "elevationLoss",
	"averageSpeed", "maxSpeed", "averageHR", "maxHR", "calories",
	"averageRunningCadenceInStepsPerMinute", "averageBikingCadenceInRevPerMinute",
	"avgPower", "normPower", "aerobicTrainingEffect", "anaerobicTrainingEffect",
	"trainingEffectLabel", "activityTrainingLoad", "vO2MaxValue", "steps",
}

func listActivities(ctx context.Context, c *garmin.Client, a listActivitiesArgs) (*mcp.CallToolResult, any, error) {
	if a.Limit == 0 {
		a.Limit = 10
	}
	if a.Limit < 1 || a.Limit > 50 {
		return nil, nil, fmt.Errorf("limit must be between 1 and 50")
	}
	if a.Start < 0 {
		return nil, nil, fmt.Errorf("start must not be negative")
	}
	if a.ActivitySubType != "" && a.ActivityType == "" {
		return nil, nil, fmt.Errorf("activity_sub_type needs activity_type as well")
	}
	q := url.Values{"start": {strconv.Itoa(a.Start)}, "limit": {strconv.Itoa(a.Limit)}}
	for key, val := range map[string]string{
		"activityType": a.ActivityType, "activitySubType": a.ActivitySubType,
	} {
		if val != "" {
			q.Set(key, val)
		}
	}
	for key, val := range map[string]string{"startDate": a.StartDate, "endDate": a.EndDate} {
		if val == "" {
			continue
		}
		if _, err := parseDate(val, time.Time{}); err != nil {
			return nil, nil, err
		}
		q.Set(key, val)
	}

	v, err := getJSON(ctx, c, "/activitylist-service/activities/search/activities", q)
	if err != nil {
		return nil, nil, err
	}
	list, ok := v.([]any)
	if !ok {
		return jsonResult(prune(v)) // unexpected shape: pass it through
	}
	out := make([]any, 0, len(list))
	for _, e := range list {
		act, ok := e.(map[string]any)
		if !ok {
			out = append(out, prune(e))
			continue
		}
		row := map[string]any{}
		for _, k := range activityFields {
			if v, ok := act[k]; ok && v != nil {
				row[k] = v
			}
		}
		switch t := act["activityType"].(type) {
		case map[string]any:
			row["activityType"] = t["typeKey"]
		case string:
			row["activityType"] = t
		}
		if len(row) <= 1 {
			// None of the expected fields: the shape differs from what this
			// server knows, so return the activity rather than an empty row.
			out = append(out, prune(act))
			continue
		}
		out = append(out, row)
	}
	return jsonResult(out)
}

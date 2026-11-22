package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/peiyee/garmin-go-mcp/internal/garmin"
)

// connect starts the MCP server in memory against a fake Personal API and
// returns a client session plus the request URIs the fake API saw.
func connect(t *testing.T) (*mcp.ClientSession, *[]string) {
	t.Helper()
	var seen []string
	mux := http.NewServeMux()
	mux.HandleFunc("POST /personalapitoken-service/personal-api/personal-api-key/token", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "token")
	})
	mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		seen = append(seen, r.URL.RequestURI())
		if r.URL.Path == "/activitylist-service/activities/search/activities" {
			fmt.Fprint(w, `[{"activityId":1,"activityName":"Morning Run","distance":5000,"activityType":{"typeKey":"running"},"splitSummaries":[1,2,3],"ownerId":9}]`)
			return
		}
		hr := make([]int, 500)
		b, _ := json.Marshal(map[string]any{"restingHeartRate": 50, "heartRateValues": hr, "empty": nil})
		w.Write(b)
	})
	api := httptest.NewServer(mux)
	t.Cleanup(api.Close)

	t.Setenv(garmin.KeyEnvVar, "test-key")
	c := garmin.NewClient(filepath.Join(t.TempDir(), "key"))
	c.BaseURL = api.URL

	server := mcp.NewServer(&mcp.Implementation{Name: "garmin-go-mcp", Version: version}, nil)
	registerTools(server, c)
	st, ct := mcp.NewInMemoryTransports()
	ctx := context.Background()
	if _, err := server.Connect(ctx, st, nil); err != nil {
		t.Fatal(err)
	}
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "0"}, nil).Connect(ctx, ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cs.Close() })
	return cs, &seen
}

func call(t *testing.T, cs *mcp.ClientSession, name string, args map[string]any) (string, bool) {
	t.Helper()
	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		t.Fatal(err)
	}
	return res.Content[0].(*mcp.TextContent).Text, res.IsError
}

func TestListActivitiesTrimsFields(t *testing.T) {
	cs, seen := connect(t)
	out, isErr := call(t, cs, "list_activities", map[string]any{"limit": 5, "activity_type": "running"})
	if isErr {
		t.Fatal(out)
	}
	want := `[{"activityId":1,"activityName":"Morning Run","activityType":"running","distance":5000}]`
	if out != want {
		t.Fatalf("got %s\nwant %s", out, want)
	}
	if got := (*seen)[0]; !strings.Contains(got, "activityType=running") || !strings.Contains(got, "limit=5") {
		t.Fatalf("request %s", got)
	}
}

func TestLongArraysArePruned(t *testing.T) {
	cs, _ := connect(t)
	out, isErr := call(t, cs, "get_heart_rate", map[string]any{"date": "2026-11-20"})
	if isErr {
		t.Fatal(out)
	}
	if out != `{"heartRateValues":"[500 items omitted]","restingHeartRate":50}` {
		t.Fatalf("got %s", out)
	}
}

func TestRangeTools(t *testing.T) {
	cs, seen := connect(t)
	if out, isErr := call(t, cs, "get_stress", map[string]any{"start_date": "2026-11-01", "end_date": "2026-11-07"}); isErr {
		t.Fatal(out)
	}
	if got := (*seen)[0]; got != "/usersummary-service/stats/stress/daily/2026-11-01/2026-11-07" {
		t.Fatalf("request %s", got)
	}

	for _, args := range []map[string]any{
		{"start_date": "2026-11-08", "end_date": "2026-11-07"},
		{"start_date": "2026-01-01", "end_date": "2026-11-07"},
		{"start_date": "../../x"},
	} {
		if out, isErr := call(t, cs, "get_stress", args); !isErr {
			t.Fatalf("%v: expected an error, got %s", args, out)
		}
	}
	if len(*seen) != 1 {
		t.Fatalf("invalid ranges reached the API: %v", *seen)
	}
}

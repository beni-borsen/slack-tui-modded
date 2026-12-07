package main

import (
	"testing"
	"time"

	"github.com/magnusdalkvist/slack-tui/internal/backend"
)

func TestParseReadArgs(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	r, err := parseReadArgs([]string{"#uptime-robot", "--since", "1699990000.000100", "--limit", "20", "--json"}, now)
	if err != nil {
		t.Fatal(err)
	}
	if r.target != "#uptime-robot" || r.since != "1699990000.000100" || r.limit != 20 || !r.json {
		t.Fatalf("got %+v", r)
	}

	r, err = parseReadArgs([]string{"#ops"}, now)
	if err != nil {
		t.Fatal(err)
	}
	if r.since != "1699913600.000000" || r.limit != 500 || r.json {
		t.Fatalf("default: got %+v", r)
	}

	r, err = parseReadArgs([]string{"--since", "90m", "#ops"}, now)
	if err != nil || r.since != "1699994600.000000" {
		t.Fatalf("duration: got %+v, %v", r, err)
	}

	for _, bad := range [][]string{
		{},
		{"ops"},
		{"#ops", "#other"},
		{"#ops", "--since"},
		{"#ops", "--since", "yesterday"},
		{"#ops", "--since", "-5m"},
		{"#ops", "--since", "12.ab"},
		{"#ops", "--limit", "0"},
		{"#ops", "--limit", "x"},
		{"#ops", "--bogus"},
	} {
		if _, err := parseReadArgs(bad, now); err == nil {
			t.Errorf("parseReadArgs(%q) accepted", bad)
		}
	}
}

func TestToReadMessage(t *testing.T) {
	m := backend.Message{TS: "1700000000.000200", ThreadTS: "1700000000.000200", BotName: "UptimeRobot", Text: "down"}
	got := toReadMessage(m, nil, "https://example.slack.com/", "C123")
	if got.ThreadTS != "" {
		t.Errorf("thread parent kept thread_ts %q", got.ThreadTS)
	}
	if got.Permalink != "https://example.slack.com/archives/C123/p1700000000000200" {
		t.Errorf("permalink %q", got.Permalink)
	}
	if got.BotName != "UptimeRobot" || got.Text != "down" {
		t.Errorf("got %+v", got)
	}
}

func TestCompareTS(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want int
	}{
		{"999999999.000001", "1000000000.000000", -1},
		{"1700000000.000200", "1700000000.000100", 1},
		{"1700000000.000100", "1700000000.000100", 0},
	} {
		if got := backend.CompareTS(c.a, c.b); got != c.want {
			t.Errorf("CompareTS(%s, %s) = %d, want %d", c.a, c.b, got, c.want)
		}
	}
}

package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/magnusdalkvist/slack-tui/internal/auth"
	"github.com/magnusdalkvist/slack-tui/internal/backend"
)

// readArgs is a parsed `slack read '#channel' [--since X] [--limit N] [--json]`.
type readArgs struct {
	target string
	since  string // Slack ts, exclusive
	limit  int
	json   bool
}

const readUsage = "usage: slack read '#channel' [--since <ts>|<duration>] [--limit N] [--json]"

// parseReadArgs reads the flags; --since takes a Slack ts ("1712345678.000200")
// or a Go duration back from now ("24h", "90m"). Without --since the last
// 24 hours are read.
func parseReadArgs(args []string, now time.Time) (readArgs, error) {
	r := readArgs{limit: 500}
	since := "24h"
	for i := 0; i < len(args); i++ {
		a := args[i]
		value := func() (string, error) {
			if i+1 >= len(args) {
				return "", fmt.Errorf("%s needs a value (%s)", a, readUsage)
			}
			i++
			return args[i], nil
		}
		switch {
		case a == "--json":
			r.json = true
		case a == "--since":
			v, err := value()
			if err != nil {
				return r, err
			}
			since = v
		case a == "--limit":
			v, err := value()
			if err != nil {
				return r, err
			}
			n, err := strconv.Atoi(v)
			if err != nil || n < 1 || n > 5000 {
				return r, fmt.Errorf("--limit %q: want a number from 1 to 5000", v)
			}
			r.limit = n
		case strings.HasPrefix(a, "#") && len(a) > 1 && r.target == "":
			r.target = a
		default:
			return r, fmt.Errorf("unexpected argument %q (%s)", a, readUsage)
		}
	}
	if r.target == "" {
		return r, errors.New("no channel (" + readUsage + ")")
	}
	ts, err := sinceTS(since, now)
	if err != nil {
		return r, err
	}
	r.since = ts
	return r, nil
}

// sinceTS turns a --since value into a Slack ts.
func sinceTS(v string, now time.Time) (string, error) {
	if d, err := time.ParseDuration(v); err == nil {
		if d <= 0 {
			return "", fmt.Errorf("--since %q: the duration must be positive", v)
		}
		t := now.Add(-d)
		return fmt.Sprintf("%d.%06d", t.Unix(), t.Nanosecond()/1000), nil
	}
	sec, frac, _ := strings.Cut(v, ".")
	if _, err := strconv.ParseUint(sec, 10, 64); err != nil || sec == "" {
		return "", fmt.Errorf("--since %q: want a Slack ts (1712345678.000200) or a duration (24h)", v)
	}
	if frac != "" {
		if _, err := strconv.ParseUint(frac, 10, 64); err != nil {
			return "", fmt.Errorf("--since %q: want a Slack ts (1712345678.000200) or a duration (24h)", v)
		}
	}
	return v, nil
}

// readOutput is the --json shape. Fields are only ever added.
type readOutput struct {
	ChannelID string        `json:"channel_id"`
	Channel   string        `json:"channel"` // without #
	Since     string        `json:"since"`
	Truncated bool          `json:"truncated"` // --limit cut the list; the oldest are kept
	Messages  []readMessage `json:"messages"`  // oldest first
}

type readMessage struct {
	TS         string `json:"ts"`
	ThreadTS   string `json:"thread_ts,omitempty"`
	User       string `json:"user,omitempty"`
	UserName   string `json:"user_name,omitempty"`
	BotID      string `json:"bot_id,omitempty"`
	BotName    string `json:"bot_name,omitempty"`
	SubType    string `json:"subtype,omitempty"`
	Text       string `json:"text"` // Slack mrkdwn; bot attachments appended as lines
	ReplyCount int    `json:"reply_count,omitempty"`
	Edited     bool   `json:"edited,omitempty"`
	Permalink  string `json:"permalink,omitempty"`
}

// readCmd prints a channel's top-level messages since a point. Read-only:
// it makes no call that changes anything (no join, no read marker).
func readCmd(args []string) error {
	r, err := parseReadArgs(args, time.Now())
	if err != nil {
		return err
	}
	tokens, err := auth.Load()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	c := backend.New(tokens)
	if err := c.Auth(ctx); err != nil {
		return err
	}
	convID, where, err := findChannel(ctx, c, r.target[1:])
	if err != nil {
		return err
	}
	msgs, truncated, err := c.SinceAll(ctx, convID, r.since, r.limit)
	if err != nil {
		return err
	}
	names, err := userNames(ctx, c, msgs)
	if err != nil {
		return err
	}
	out := readOutput{
		ChannelID: convID,
		Channel:   strings.TrimPrefix(where, "#"),
		Since:     r.since,
		Truncated: truncated,
		Messages:  make([]readMessage, 0, len(msgs)),
	}
	for _, m := range msgs {
		out.Messages = append(out.Messages, toReadMessage(m, names, c.TeamURL, convID))
	}
	if r.json {
		enc := json.NewEncoder(os.Stdout)
		enc.SetEscapeHTML(false)
		return enc.Encode(out)
	}
	for _, m := range out.Messages {
		who := m.UserName
		if who == "" {
			who = m.BotName
		}
		fmt.Printf("%s %s: %s\n", backend.TSTime(m.TS).Local().Format("2006-01-02 15:04"), who, m.Text)
	}
	if truncated {
		fmt.Fprintf(os.Stderr, "slack: only the oldest %d shown (--limit)\n", r.limit)
	}
	return nil
}

// userNames looks up the people who wrote msgs, one users.info each.
func userNames(ctx context.Context, c *backend.Client, msgs []backend.Message) (map[string]string, error) {
	names := map[string]string{}
	for _, m := range msgs {
		if m.User == "" {
			continue
		}
		if _, ok := names[m.User]; ok {
			continue
		}
		u, err := c.UserInfo(ctx, m.User)
		if err != nil {
			return nil, err
		}
		names[m.User] = u.Label()
	}
	return names, nil
}

func toReadMessage(m backend.Message, names map[string]string, teamURL, convID string) readMessage {
	out := readMessage{
		TS:         m.TS,
		User:       m.User,
		UserName:   names[m.User],
		BotID:      m.BotID,
		BotName:    m.BotName,
		SubType:    m.SubType,
		Text:       m.Text,
		ReplyCount: m.ReplyCount,
		Edited:     m.Edited,
	}
	if m.ThreadTS != m.TS {
		out.ThreadTS = m.ThreadTS
	}
	if teamURL != "" {
		out.Permalink = strings.TrimSuffix(teamURL, "/") + "/archives/" + convID + "/p" + strings.ReplaceAll(m.TS, ".", "")
	}
	return out
}

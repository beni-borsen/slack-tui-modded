package main

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/magnusdalkvist/slack-tui/internal/auth"
	"github.com/magnusdalkvist/slack-tui/internal/backend"
	"github.com/magnusdalkvist/slack-tui/internal/config"
	"github.com/magnusdalkvist/slack-tui/internal/tui"
)

// statusCmd handles `slack status [clear | <template> | :emoji: text] [expiry]`.
func statusCmd(args []string) error {
	arg := strings.TrimSpace(strings.Join(args, " "))
	var emoji, text string
	var expires time.Time
	clear := false
	switch strings.ToLower(arg) {
	case "":
	case "clear", "off", "none":
		clear = true
	default:
		cfg, err := config.Load()
		if err != nil {
			return fmt.Errorf("config %s: %w", config.Path(), err)
		}
		emoji, text, expires, err = tui.ParseStatus(cfg.Statuses, arg, time.Now())
		if err != nil {
			return err
		}
	}

	c, ctx, cancel, err := cliClient()
	if err != nil {
		return err
	}
	defer cancel()

	if arg == "" {
		if err := c.Auth(ctx); err != nil {
			return err
		}
		me, err := c.UserInfo(ctx, c.SelfID)
		if err != nil {
			return err
		}
		fmt.Println(describeStatus(me.StatusEmoji, me.StatusText, me.StatusExpires))
		return nil
	}
	if err := c.SetStatus(ctx, emoji, text, expires); err != nil {
		return err
	}
	if clear {
		fmt.Println("status cleared")
		return nil
	}
	var exp int64
	if !expires.IsZero() {
		exp = expires.Unix()
	}
	fmt.Println("status set:", describeStatus(emoji, text, exp))
	return nil
}

func describeStatus(emoji, text string, expires int64) string {
	s := strings.TrimSpace(emoji + " " + text)
	if s == "" {
		return "no status set"
	}
	if expires > 0 {
		t := time.Unix(expires, 0)
		layout := "15:04"
		if y, m, d := t.Date(); y != time.Now().Year() || m != time.Now().Month() || d != time.Now().Day() {
			layout = "Mon 2 Jan 15:04"
		}
		s += " (until " + t.Format(layout) + ")"
	}
	return s
}

// awayCmd handles `slack away` and `slack back`.
func awayCmd(away bool) error {
	c, ctx, cancel, err := cliClient()
	if err != nil {
		return err
	}
	defer cancel()
	if err := c.SetAway(ctx, away); err != nil {
		return err
	}
	if away {
		fmt.Println("shown as away")
	} else {
		fmt.Println("back: Slack decides your presence again")
	}
	return nil
}

func cliClient() (*backend.Client, context.Context, context.CancelFunc, error) {
	tokens, err := auth.Load()
	if err != nil {
		return nil, nil, nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	return backend.New(tokens), ctx, cancel, nil
}

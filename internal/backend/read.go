package backend

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/slack-go/slack"
)

// maxPages bounds SinceAll (200 messages a page).
const maxPages = 50

// SinceAll returns top-level channel messages newer than after (exclusive),
// oldest first, following the history cursor until there are none left or
// max is reached. truncated is true when max cut the list; the kept
// messages are then the oldest ones, so a caller resuming from the last ts
// it got misses nothing.
func (c *Client) SinceAll(ctx context.Context, id, after string, max int) (msgs []Message, truncated bool, err error) {
	cursor := ""
	for page := 0; ; page++ {
		if page >= maxPages {
			return nil, false, fmt.Errorf("conversations.history: more than %d pages since %s, use a later --since", maxPages, after)
		}
		var r *slack.GetConversationHistoryResponse
		err := retry(ctx, func() (err error) {
			r, err = c.api.GetConversationHistoryContext(ctx, &slack.GetConversationHistoryParameters{
				ChannelID: id, Oldest: after, Limit: 200, Cursor: cursor,
			})
			return err
		})
		if err != nil {
			return nil, false, fmt.Errorf("conversations.history: %w", err)
		}
		for _, m := range r.Messages {
			msgs = append(msgs, fromMsg(m.Msg))
		}
		cursor = r.ResponseMetaData.NextCursor
		if !r.HasMore || cursor == "" {
			break
		}
	}
	// Pages come newest first.
	slices.SortFunc(msgs, func(a, b Message) int { return CompareTS(a.TS, b.TS) })
	if max > 0 && len(msgs) > max {
		return msgs[:max], true, nil
	}
	return msgs, false, nil
}

// CompareTS orders Slack timestamps ("1712345678.000200") numerically.
func CompareTS(a, b string) int {
	ai, af, _ := strings.Cut(a, ".")
	bi, bf, _ := strings.Cut(b, ".")
	if c := cmp.Compare(len(ai), len(bi)); c != 0 {
		return c
	}
	if c := cmp.Compare(ai, bi); c != 0 {
		return c
	}
	return cmp.Compare(af, bf)
}

// Purpose: Admit ordered Swarm deliveries and acknowledge only committed groups.
// Pattern: Bounded inbox drain with a durable recipient cursor.
// Usage: The execution owner supplies the context transaction at a decision boundary.
// Related: internal/agent/run/channel.go, internal/storage/sqlite/channel.go.
package channel

import (
	"context"
	"strconv"

	"github.com/keonho-kim/meca/internal/agent/board"
)

type CursorReader interface {
	ChannelCursor(context.Context) (int64, error)
}

// Never advance past a message whose context write failed. The local journal
// commits the receive cursor in the same transaction as the admitted text.
func (c *Client) Receive(ctx context.Context, reader CursorReader, save func([]board.Delivery) error) error {
	in := c.Inbox
	g := c.Group
	g.mu.Lock()
	initial, through, after := in.initial, in.latest, in.cursor
	g.mu.Unlock()
	if initial {
		pos, err := reader.ChannelCursor(ctx)
		if err != nil {
			return err
		}
		after = pos
	}
	var instruction int64
	var batch []board.Delivery
	size := 0
	for {
		d, err := c.Store.NextDelivery(ctx, c.Session, after)
		if err != nil {
			return err
		}
		if d.Sequence == 0 {
			break
		}
		if d.Urgent {
			instruction = d.Sequence
		}
		batch = append(batch, d)
		size += len(d.Text)
		if len(batch) >= 32 || size >= 64<<10 {
			if err = save(batch); err != nil {
				return err
			}
			batch = nil
			size = 0
		}
		after = d.Sequence
		if through > 0 && after >= through {
			break
		}
	}
	if len(batch) > 0 {
		if err := save(batch); err != nil {
			return err
		}
	}
	g.mu.Lock()
	in.cursor, in.initial = after, false
	if instruction > 0 && c.Task > 0 {
		if g.received == nil {
			g.received = make(map[int]map[string]string)
		}
		if g.received[c.Task] == nil {
			g.received[c.Task] = make(map[string]string)
		}
		g.received[c.Task][c.Name] = board.RefPrefix + strconv.FormatInt(instruction, 10)
	}
	if in.latest <= after {
		select {
		case <-in.ready:
			in.ready = make(chan struct{})
		default:
		}
	}
	g.mu.Unlock()
	return nil
}

// Purpose: Exercise message addressing, late joins and receipt ownership across task retries.
// Pattern: In-memory delivery store with explicit recipient checks.
// Usage: go test -race ./internal/agent/channel -run TestDelivery.
// Related: internal/agent/channel/client.go, internal/agent/channel/delivery.go.
package channel

import (
	"context"
	"slices"
	"testing"

	"github.com/keonho-kim/meca/internal/agent/board"
)

type recipientStore struct {
	board.Store
	bound, sent []string
	sequence    int64
}

func (s *recipientStore) BindRecipient(_ context.Context, key, session string) error {
	s.bound = append(s.bound, key+"="+session)
	return nil
}

func (s *recipientStore) Send(_ context.Context, _ board.Post, ids []string, _ bool) (int64, error) {
	s.sent = slices.Sorted(slices.Values(ids))
	s.sequence++
	return s.sequence, nil
}

func (*recipientStore) ChannelCursor(context.Context) (int64, error) { return 0, nil }

func (s *recipientStore) NextDelivery(_ context.Context, _ string, after int64) (board.Delivery, error) {
	if after < s.sequence {
		return board.Delivery{Sequence: s.sequence, Urgent: true}, nil
	}
	return board.Delivery{}, nil
}

func TestDeliveryLateReceiptDoesNotCrossAttempts(t *testing.T) {
	ctx := t.Context()
	store, group := &recipientStore{sequence: 1}, &Group{}
	base := Client{Actor: Actor{Task: 91, Branch: "team"}, Store: store, Group: group}
	join := func(session string) *Client {
		group.Queue(91)
		client, err := base.Join(ctx, session, "Mina")
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(client.Close)
		return client
	}
	old := join("old")
	var next *Client
	err := old.Receive(ctx, store, func([]board.Delivery) error {
		old.Close()
		group.Finish(91)
		next = join("next")
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, seen := next.Members(91); len(seen) != 0 {
		t.Fatal("received an older attempt's receipt", seen)
	}
	store.sequence++
	if err := next.Receive(ctx, store, func([]board.Delivery) error { return nil }); err != nil {
		t.Fatal(err)
	}
	names, seen := next.Members(91)
	if len(names) != 1 || seen["Mina"] != "b2" {
		t.Fatal(names, seen)
	}
	names[0] = "other"
	seen["Mina"] = "other"
	if !next.Seal() || group.Finish(91)["Mina"] != "b2" {
		t.Fatal("caller changed task-owned receipt")
	}
}

func TestDeliveryAddressesAcrossMembershipChanges(t *testing.T) {
	ctx := t.Context()
	store, group := &recipientStore{}, &Group{}
	join := func(task int, name, session string) *Client {
		client := Client{Actor: Actor{Task: task, Branch: "team"}, Group: group, Store: store}
		peer, err := client.Join(ctx, session, name)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(peer.Close)
		return peer
	}
	parent, source := join(0, "Ren", "root"), join(7, "Hana", "producer")
	group.Queue(42)
	group.Queue(901)
	first := join(42, "Mina", "one")
	r, err := source.Share(ctx, "evidence", "ready", 42)
	if err != nil || r.Count != 1 || !slices.Equal(store.sent, []string{"one", "task/42"}) {
		t.Fatal("missing durable address for later team members", r, store.sent, err)
	}
	join(42, "Aiko", "two")
	if !slices.Equal(store.bound, []string{"task/42=one", "task/42=two"}) {
		t.Fatal("team lost its queued address", store.bound)
	}
	if names, _ := parent.Members(42); !slices.Equal(names, []string{"Aiko", "Mina"}) {
		t.Fatal("incorrect live roster", names)
	}
	r, err = parent.Send(ctx, "mixed", []string{"Mina", "42", "all", "901"}, "update")
	if err != nil || r.Count != 4 || !slices.Equal(store.sent, []string{"one", "producer", "task/901", "two"}) {
		t.Fatal("overlapping addresses duplicated or skipped a recipient", r, store.sent, err)
	}
	if bad, err := parent.Send(ctx, "absent", []string{"Mina", "absent"}, "stop"); err != nil || bad.Status != "unavailable" || store.sequence != 2 {
		t.Fatal("partial delivery", bad, err)
	}
	join(901, "Mina", "another")
	first.Close()
	r, err = parent.Send(ctx, "rejoin", []string{"Mina", "42"}, "review")
	if err != nil || r.Count != 2 || !slices.Equal(store.sent, []string{"another", "two"}) {
		t.Fatal("old inbox remained addressable or removed its replacement", r, store.sent, err)
	}
}

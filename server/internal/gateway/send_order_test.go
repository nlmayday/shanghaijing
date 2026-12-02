package gateway

import (
	"sync"
	"testing"

	"google.golang.org/protobuf/proto"

	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// World pushes that arrive while the enter is still in progress (the world
// publishes tick updates as soon as the character is joined) wait behind the
// initial snapshot: the snapshot is the first world envelope the client gets.
func TestWorldPushesDuringEnterQueueBehindSnapshot(t *testing.T) {
	c := &conn{out: make(chan []byte, 16), done: make(chan struct{})}
	c.holdWorldPushes()
	if !c.sendWorld(&pb.Envelope{Payload: &pb.Envelope_WorldTickUpdate{WorldTickUpdate: &pb.WorldTickUpdate{}}}) {
		t.Fatal("a held push was refused")
	}
	if len(c.out) != 0 {
		t.Fatalf("%d envelopes queued before the snapshot", len(c.out))
	}
	c.send(&pb.Envelope{Payload: &pb.Envelope_WorldSnapshot{WorldSnapshot: &pb.WorldSnapshot{MapId: "w01"}}})
	c.releaseWorldPushes(true)
	if !c.sendWorld(&pb.Envelope{Payload: &pb.Envelope_WorldTickUpdate{WorldTickUpdate: &pb.WorldTickUpdate{}}}) {
		t.Fatal("a push after the release was refused")
	}
	var kinds []string
	var seqs []uint64
	for len(c.out) > 0 {
		var env pb.Envelope
		if err := proto.Unmarshal(<-c.out, &env); err != nil {
			t.Fatal(err)
		}
		kinds = append(kinds, map[bool]string{true: "snapshot", false: "update"}[env.GetWorldSnapshot() != nil])
		seqs = append(seqs, env.GetSeq())
	}
	if len(kinds) != 3 || kinds[0] != "snapshot" || kinds[1] != "update" || kinds[2] != "update" || seqs[0] != 1 || seqs[1] != 2 || seqs[2] != 3 {
		t.Fatalf("queued %v with seqs %v, want snapshot then the two updates in order", kinds, seqs)
	}
}

// A failed enter drops what was held: nothing of that attempt reaches the
// client.
func TestFailedEnterDropsHeldWorldPushes(t *testing.T) {
	c := &conn{out: make(chan []byte, 16), done: make(chan struct{})}
	c.holdWorldPushes()
	c.sendWorld(&pb.Envelope{})
	c.releaseWorldPushes(false)
	if len(c.out) != 0 {
		t.Fatalf("%d envelopes queued after a failed enter", len(c.out))
	}
}

// Envelopes leave the queue in the order of their downstream seq even when
// several goroutines send at once (the conn's own goroutine and the world's
// downlink): the seq is assigned and the envelope queued under one lock.
func TestSendQueuesInSeqOrder(t *testing.T) {
	const senders, each = 8, 500
	c := &conn{out: make(chan []byte, senders*each), done: make(chan struct{})}
	var wg sync.WaitGroup
	for range senders {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range each {
				c.send(&pb.Envelope{})
			}
		}()
	}
	wg.Wait()
	close(c.out)
	var last uint64
	for b := range c.out {
		var env pb.Envelope
		if err := proto.Unmarshal(b, &env); err != nil {
			t.Fatal(err)
		}
		if env.GetSeq() != last+1 {
			t.Fatalf("queued seq %d after %d: out of order", env.GetSeq(), last)
		}
		last = env.GetSeq()
	}
	if last != senders*each {
		t.Fatalf("%d envelopes queued, want %d", last, senders*each)
	}
}

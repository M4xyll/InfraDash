package notifications

import (
	"context"
	"hash/fnv"
	"log/slog"
	"runtime/debug"
	"sync/atomic"
	"time"

	"github.com/infradash/infradash/internal/server/events"
)

// Dispatcher tuning (see the package documentation).
const (
	workerCount    = 4
	queueCapacity  = 1000 // total, split evenly between workers
	busBuffer      = 256
	flushInterval  = time.Second
	dampingWindow  = 60 * time.Second
	burstThreshold = 10
	burstWindow    = 10 * time.Second
)

// job is one message to deliver to one channel.
type job struct {
	ch  *runtimeChannel
	msg *Message
}

// dispatcher turns bus events into deliveries. A single loop goroutine owns
// the damper and the aggregator; deliveries run on workerCount workers.
// Each channel is pinned to one worker so its messages keep their order
// ("down" is never overtaken by the following "up").
type dispatcher struct {
	log       *slog.Logger
	channels  func(ctx context.Context) ([]*runtimeChannel, error)
	translate func(ctx context.Context, ev events.Event) (*Message, bool)
	deliver   func(ctx context.Context, j job)
	now       func() time.Time

	damper *damper
	burst  *aggregator
	queues []chan job

	dropped atomic.Uint64
}

func newDispatcher(log *slog.Logger, now func() time.Time) *dispatcher {
	d := &dispatcher{
		log:    log,
		now:    now,
		damper: newDamper(dampingWindow),
		burst:  newAggregator(burstThreshold, burstWindow),
		queues: make([]chan job, workerCount),
	}
	for i := range d.queues {
		d.queues[i] = make(chan job, queueCapacity/workerCount)
	}
	return d
}

// start launches the workers and the event loop; all stop with ctx.
func (d *dispatcher) start(ctx context.Context, sub <-chan events.Event, onStop func()) {
	for _, q := range d.queues {
		go d.worker(ctx, q)
	}
	go func() {
		if onStop != nil {
			defer onStop()
		}
		d.loop(ctx, sub)
	}()
}

func (d *dispatcher) loop(ctx context.Context, sub <-chan events.Event) {
	ticker := time.NewTicker(flushInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case ev, ok := <-sub:
			if !ok {
				return
			}
			d.guard("handle event", func() { d.handle(ctx, ev) })
		case <-ticker.C:
			d.guard("flush", func() { d.flush(ctx) })
		}
	}
}

// guard runs fn and survives its panics, so one bad event cannot stop
// notifications for the lifetime of the process.
func (d *dispatcher) guard(what string, fn func()) {
	defer func() {
		if r := recover(); r != nil {
			d.log.Error("notifications: panic recovered", "in", what, "panic", r, "stack", string(debug.Stack()))
		}
	}()
	fn()
}

// handle routes one bus event to the subscribed channels.
func (d *dispatcher) handle(ctx context.Context, ev events.Event) {
	tctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	msg, ok := d.translate(tctx, ev)
	if !ok {
		return
	}
	chans, err := d.channels(tctx)
	if err != nil {
		if ctx.Err() == nil {
			d.log.Warn("notifications: cannot load channels", "event", msg.Event, "err", err)
		}
		return
	}
	now := d.now()
	for _, ch := range chans {
		if ch.subscribed(msg.Event) && d.damper.admit(ch.ID, msg, now) {
			d.route(ch, msg, now)
		}
	}
}

// route passes an admitted message through burst aggregation.
func (d *dispatcher) route(ch *runtimeChannel, msg *Message, now time.Time) {
	if out := d.burst.add(ch.ID, msg, now); out != nil {
		d.enqueue(job{ch: ch, msg: out})
	}
}

// flush releases damped messages and burst summaries that are due.
func (d *dispatcher) flush(ctx context.Context) {
	now := d.now()
	released := d.damper.flush(now)
	var index map[string]*runtimeChannel
	lookup := func(id string) *runtimeChannel {
		if index == nil {
			lctx, cancel := context.WithTimeout(ctx, 5*time.Second)
			defer cancel()
			chans, err := d.channels(lctx)
			if err != nil {
				d.log.Warn("notifications: cannot load channels", "err", err)
				chans = nil
			}
			index = byID(chans)
		}
		return index[id]
	}
	for _, cm := range released {
		// The channel may have been deleted, disabled or unsubscribed meanwhile.
		if ch := lookup(cm.channelID); ch != nil && ch.subscribed(cm.msg.Event) {
			d.route(ch, cm.msg, now)
		}
	}
	for _, cm := range d.burst.flush(now) {
		if ch := lookup(cm.channelID); ch != nil {
			d.enqueue(job{ch: ch, msg: cm.msg})
		}
	}
}

// enqueue never blocks the loop: when the channel's queue is full the
// message is dropped and logged.
func (d *dispatcher) enqueue(j job) {
	h := fnv.New32a()
	_, _ = h.Write([]byte(j.ch.ID))
	select {
	case d.queues[h.Sum32()%uint32(len(d.queues))] <- j:
	default:
		if n := d.dropped.Add(1); n == 1 || n%100 == 0 {
			d.log.Warn("notifications: delivery queue full, dropping message",
				"channel_id", j.ch.ID, "event", j.msg.Event, "dropped_total", n)
		}
	}
}

func (d *dispatcher) worker(ctx context.Context, q <-chan job) {
	for {
		select {
		case <-ctx.Done():
			return
		case j := <-q:
			d.guard("deliver", func() { d.deliver(ctx, j) })
		}
	}
}

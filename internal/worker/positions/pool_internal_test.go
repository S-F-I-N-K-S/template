package positions

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"go.opentelemetry.io/otel/trace"
	"go.uber.org/mock/gomock"
)

type testMocks struct {
	lister  *Mocklister
	pusher  *Mockpusher
	metrics *Mockmetrics
	log     *Mocklogger
	clock   *Mockclock
}

func newTestPool(t *testing.T) (*Pool, *testMocks) {
	t.Helper()
	ctrl := gomock.NewController(t)
	m := &testMocks{
		lister:  NewMocklister(ctrl),
		pusher:  NewMockpusher(ctrl),
		metrics: NewMockmetrics(ctrl),
		log:     NewMocklogger(ctrl),
		clock:   NewMockclock(ctrl),
	}
	p := New(
		Config{Workers: 1, QueueSize: 1, RequestTimeout: time.Second},
		m.lister, m.pusher, m.metrics, m.log, m.clock,
		&noopTicker{ch: make(chan time.Time, 1)}, nil,
	)
	return p, m
}

type noopTicker struct{ ch chan time.Time }

func (t *noopTicker) C() <-chan time.Time { return t.ch }
func (t *noopTicker) Stop()               {}

func TestEnqueue_Dedup(t *testing.T) {
	p, m := newTestPool(t)
	tripID, driverID := uuid.New(), uuid.New()

	m.metrics.EXPECT().StaleCheck(gomock.Any(), resultQueued)
	m.metrics.EXPECT().QueueSize(gomock.Any(), int64(1))
	p.enqueue(context.Background(), StaleTrip{TripID: tripID, DriverID: driverID}, trace.Link{})

	m.metrics.EXPECT().StaleCheck(gomock.Any(), resultDuplicate)
	p.enqueue(context.Background(), StaleTrip{TripID: tripID, DriverID: driverID}, trace.Link{})

	if len(p.queue) != 1 {
		t.Errorf("queue len = %d, want 1 (дубликат не должен был попасть в канал)", len(p.queue))
	}
}

func TestEnqueue_QueueFull_Dropped(t *testing.T) {
	p, m := newTestPool(t) // QueueSize: 1
	a, b := uuid.New(), uuid.New()

	m.metrics.EXPECT().StaleCheck(gomock.Any(), resultQueued)
	m.metrics.EXPECT().QueueSize(gomock.Any(), int64(1))
	p.enqueue(context.Background(), StaleTrip{TripID: a, DriverID: uuid.New()}, trace.Link{})

	m.metrics.EXPECT().StaleCheck(gomock.Any(), resultDropped)
	m.metrics.EXPECT().PositionRequestDropped(gomock.Any())
	m.log.EXPECT().WarnCtx(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any())
	p.enqueue(context.Background(), StaleTrip{TripID: b, DriverID: uuid.New()}, trace.Link{})

	if _, stillMarked := p.queued[b]; stillMarked {
		t.Error("dropped trip should not stay marked as queued")
	}
}

func TestProcess_CancelledBeforeDequeue_SkipsPush(t *testing.T) {
	p, m := newTestPool(t)
	tripID, driverID := uuid.New(), uuid.New()

	m.metrics.EXPECT().StaleCheck(gomock.Any(), resultQueued)
	m.metrics.EXPECT().QueueSize(gomock.Any(), int64(1))
	p.enqueue(context.Background(), StaleTrip{TripID: tripID, DriverID: driverID}, trace.Link{})
	tsk := <-p.queue

	p.Cancel(tripID)

	p.process(context.Background(), tsk)
}

func TestProcess_NotCancelled_CallsPush(t *testing.T) {
	p, m := newTestPool(t)
	tripID, driverID := uuid.New(), uuid.New()

	m.metrics.EXPECT().StaleCheck(gomock.Any(), resultQueued)
	m.metrics.EXPECT().QueueSize(gomock.Any(), int64(1))
	p.enqueue(context.Background(), StaleTrip{TripID: tripID, DriverID: driverID}, trace.Link{})

	m.clock.EXPECT().Now().Return(time.Now()).AnyTimes()
	m.metrics.EXPECT().WorkersActive(gomock.Any(), int64(1))
	m.pusher.EXPECT().RequestPosition(gomock.Any(), driverID, tripID).Return(nil)
	m.metrics.EXPECT().PositionRequestResult(gomock.Any(), resultSuccess, gomock.Any())
	m.log.EXPECT().InfoCtx(gomock.Any(), "position request sent", gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any())
	m.metrics.EXPECT().WorkersActive(gomock.Any(), int64(0))

	p.process(context.Background(), <-p.queue)

	if _, stillQueued := p.queued[tripID]; stillQueued {
		t.Error("trip should be unmarked after processing")
	}
}

func TestProcess_OldGenerationIsSkippedAfterRequeue(t *testing.T) {
	p, m := newTestPool(t)
	tripID, driverID := uuid.New(), uuid.New()

	m.metrics.EXPECT().StaleCheck(gomock.Any(), resultQueued).Times(2)
	m.metrics.EXPECT().QueueSize(gomock.Any(), gomock.Any()).Times(2)

	p.enqueue(context.Background(), StaleTrip{TripID: tripID, DriverID: driverID}, trace.Link{})
	oldTask := <-p.queue // "взяли" воркером W1

	p.Cancel(tripID) // пришла координата, но last_position_at не продвинула

	p.enqueue(context.Background(), StaleTrip{TripID: tripID, DriverID: driverID}, trace.Link{})
	newTask := <-p.queue // поездка снова устарела, поставили заново, "взяли" W2

	if oldTask.seq == newTask.seq {
		t.Fatalf("old and new tasks must have different seq, got %d == %d", oldTask.seq, newTask.seq)
	}

	p.process(context.Background(), oldTask)
	if cur, ok := p.queued[tripID]; !ok || cur != newTask.seq {
		t.Fatalf("processing the old (superseded) task must not touch the newer task's claim: queued[tripID] = %v, %v, want %d, true",
			cur, ok, newTask.seq)
	}

	m.clock.EXPECT().Now().Return(time.Now()).AnyTimes()
	m.metrics.EXPECT().WorkersActive(gomock.Any(), int64(1))
	m.metrics.EXPECT().WorkersActive(gomock.Any(), int64(0))
	m.pusher.EXPECT().RequestPosition(gomock.Any(), driverID, tripID).Return(nil)
	m.metrics.EXPECT().PositionRequestResult(gomock.Any(), resultSuccess, gomock.Any())
	m.log.EXPECT().InfoCtx(gomock.Any(), "position request sent", gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any())

	p.process(context.Background(), newTask)
	if _, stillQueued := p.queued[tripID]; stillQueued {
		t.Error("new task's own completion should have cleared its own claim")
	}
}

func TestProcess_PushError_StillUnmarksTrip(t *testing.T) {
	p, m := newTestPool(t)
	tripID, driverID := uuid.New(), uuid.New()

	m.metrics.EXPECT().StaleCheck(gomock.Any(), resultQueued)
	m.metrics.EXPECT().QueueSize(gomock.Any(), int64(1))
	p.enqueue(context.Background(), StaleTrip{TripID: tripID, DriverID: driverID}, trace.Link{})

	pushErr := errors.New("push service unavailable")
	m.clock.EXPECT().Now().Return(time.Now()).AnyTimes()
	m.metrics.EXPECT().WorkersActive(gomock.Any(), int64(1))
	m.pusher.EXPECT().RequestPosition(gomock.Any(), driverID, tripID).Return(pushErr)
	m.metrics.EXPECT().PositionRequestResult(gomock.Any(), resultError, gomock.Any())
	m.log.EXPECT().WarnCtx(gomock.Any(), "push service request failed", gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any())
	m.metrics.EXPECT().WorkersActive(gomock.Any(), int64(0))

	p.process(context.Background(), <-p.queue)

	if _, stillQueued := p.queued[tripID]; stillQueued {
		t.Error("trip should be unmarked even after a failed push, so it can be retried on a later tick")
	}
}

package positions

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
	"go.opentelemetry.io/otel/trace/noop"
)

const (
	resultDuplicate = "duplicate"
	resultQueued    = "queued"
	resultDropped   = "dropped"
	resultSuccess   = "success"
	resultError     = "error"
)

type Config struct {
	CheckInterval  time.Duration
	StaleAfter     time.Duration
	Workers        int
	QueueSize      int
	RequestTimeout time.Duration
}

type task struct {
	tripID   uuid.UUID
	driverID uuid.UUID
	seq      uint64
	scanLink trace.Link
}

type Pool struct {
	cfg    Config
	scan   lister
	push   pusher
	m      metrics
	log    logger
	clk    clock
	ticker Ticker
	tracer trace.Tracer

	queue chan task

	mu      sync.Mutex
	queued  map[uuid.UUID]uint64
	nextSeq uint64

	activeWorkers atomic.Int64

	wg       sync.WaitGroup
	stopScan chan struct{}
	scanDone chan struct{}

	cancel     context.CancelFunc
	scanCancel context.CancelFunc
}

func New(cfg Config, scan lister, push pusher, m metrics, log logger, clk clock, ticker Ticker, tracer trace.Tracer) *Pool {
	if tracer == nil {
		tracer = noop.NewTracerProvider().Tracer("positions")
	}
	return &Pool{
		cfg:      cfg,
		scan:     scan,
		push:     push,
		m:        m,
		log:      log,
		clk:      clk,
		ticker:   ticker,
		tracer:   tracer,
		queue:    make(chan task, cfg.QueueSize),
		queued:   make(map[uuid.UUID]uint64, cfg.QueueSize),
		stopScan: make(chan struct{}),
		scanDone: make(chan struct{}),
	}
}

func (p *Pool) Start() {
	rootCtx, cancel := context.WithCancel(context.Background())
	p.cancel = cancel

	scanCtx, scanCancel := context.WithCancel(rootCtx)
	p.scanCancel = scanCancel

	for range p.cfg.Workers {
		p.wg.Add(1)
		go p.runWorker(rootCtx)
	}
	go p.runScanner(scanCtx)
}

func (p *Pool) Stop(ctx context.Context) error {
	close(p.stopScan)
	if p.scanCancel != nil {
		p.scanCancel()
	}

	var errs []error
	select {
	case <-p.scanDone:
	case <-ctx.Done():
		errs = append(errs, fmt.Errorf("stop scanner: %w", ctx.Err()))
	}
	p.ticker.Stop()

	workersDone := make(chan struct{})
	go func() {
		p.wg.Wait()
		close(workersDone)
	}()

	select {
	case <-workersDone:
	case <-ctx.Done():
		errs = append(errs, fmt.Errorf("stop workers: %w", ctx.Err()))
	}

	if p.cancel != nil {
		p.cancel()
	}
	return errors.Join(errs...)
}

func (p *Pool) Cancel(tripID uuid.UUID) {
	p.mu.Lock()
	defer p.mu.Unlock()
	delete(p.queued, tripID)
}

func (p *Pool) runScanner(ctx context.Context) {
	defer close(p.scanDone)
	defer close(p.queue)
	for {
		select {
		case <-p.stopScan:
			return
		case <-ctx.Done():
			return
		case <-p.ticker.C():
			p.tick(ctx)
		}
	}
}

func (p *Pool) tick(ctx context.Context) {
	ctx, span := p.tracer.Start(ctx, "positions.scan_tick")
	defer span.End()

	trips, err := p.scan.ListStaleActive(ctx, p.cfg.StaleAfter, p.clk.Now())
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		p.log.ErrorCtx(ctx, "stale trips scan failed", "err", err)
		return
	}
	span.SetAttributes(attribute.Int("positions.stale_trips_count", len(trips)))

	scanLink := trace.LinkFromContext(ctx)
	for _, t := range trips {
		p.enqueue(ctx, t, scanLink)
	}
}

func (p *Pool) enqueue(ctx context.Context, t StaleTrip, scanLink trace.Link) {
	p.mu.Lock()
	if _, ok := p.queued[t.TripID]; ok {
		p.mu.Unlock()
		p.m.StaleCheck(ctx, resultDuplicate)
		return
	}

	p.nextSeq++
	seq := p.nextSeq
	p.queued[t.TripID] = seq

	select {
	case p.queue <- task{tripID: t.TripID, driverID: t.DriverID, seq: seq, scanLink: scanLink}:
		queueLen := len(p.queue)
		p.mu.Unlock()
		p.m.StaleCheck(ctx, resultQueued)
		p.m.QueueSize(ctx, int64(queueLen))
	default:
		delete(p.queued, t.TripID)
		p.mu.Unlock()
		p.m.StaleCheck(ctx, resultDropped)
		p.m.PositionRequestDropped(ctx)
		p.log.WarnCtx(ctx, "position request queue is full, dropping stale check",
			"trip_id", t.TripID, "driver_id", t.DriverID)
	}
}

func (p *Pool) runWorker(ctx context.Context) {
	defer p.wg.Done()
	for {
		select {
		case <-ctx.Done():
			return
		case t, ok := <-p.queue:
			if !ok {
				return
			}
			p.m.QueueSize(ctx, int64(len(p.queue)))
			p.process(ctx, t)
		}
	}
}

func (p *Pool) process(ctx context.Context, t task) {
	p.mu.Lock()
	curSeq, stillQueued := p.queued[t.tripID]
	p.mu.Unlock()
	if !stillQueued || curSeq != t.seq {
		return
	}

	ctx, span := p.tracer.Start(ctx, "positions.process_task", trace.WithLinks(t.scanLink))
	defer span.End()
	span.SetAttributes(
		attribute.String("positions.trip_id", t.tripID.String()),
		attribute.String("positions.driver_id", t.driverID.String()),
	)

	p.m.WorkersActive(ctx, p.activeWorkers.Add(1))
	defer func() {
		p.m.WorkersActive(ctx, p.activeWorkers.Add(-1))
	}()

	reqCtx, cancel := context.WithTimeout(ctx, p.cfg.RequestTimeout)
	defer cancel()

	start := p.clk.Now()
	pushErr := p.push.RequestPosition(reqCtx, t.driverID, t.tripID)
	elapsed := p.clk.Now().Sub(start).Seconds()

	p.mu.Lock()
	if cur, ok := p.queued[t.tripID]; ok && cur == t.seq {
		delete(p.queued, t.tripID)
	}
	p.mu.Unlock()

	if pushErr != nil {
		span.RecordError(pushErr)
		span.SetStatus(codes.Error, pushErr.Error())
		p.m.PositionRequestResult(ctx, resultError, elapsed)
		p.log.WarnCtx(ctx, "push service request failed",
			"trip_id", t.tripID, "driver_id", t.driverID, "err", pushErr)
		return
	}
	p.m.PositionRequestResult(ctx, resultSuccess, elapsed)
	p.log.InfoCtx(ctx, "position request sent", "trip_id", t.tripID, "driver_id", t.driverID)
}

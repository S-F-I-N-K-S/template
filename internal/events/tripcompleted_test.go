package events_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"

	domaintrip "github.com/S-F-I-N-K-S/template/internal/domain/trip"
	"github.com/S-F-I-N-K-S/template/internal/events"
	"github.com/S-F-I-N-K-S/template/internal/infra/kafka"
)

const tripCompletedEventType = "trip.completed"

type discardLogger struct{}

func (discardLogger) ErrorCtx(context.Context, string, ...any) {}

type fakeProducer struct {
	got kafka.Message
	err error
}

func (f *fakeProducer) Publish(_ context.Context, msg kafka.Message) error {
	f.got = msg
	return f.err
}

type fakeMetrics struct {
	eventTypes []string
	results    []string
}

func (m *fakeMetrics) EventPublished(_ context.Context, eventType, result string) {
	m.eventTypes = append(m.eventTypes, eventType)
	m.results = append(m.results, result)
}

type fixedGen struct{ id uuid.UUID }

func (g fixedGen) New() uuid.UUID { return g.id }

func sampleTrip() domaintrip.Trip {
	started := time.Date(2026, 10, 27, 12, 0, 0, 0, time.UTC)
	finished := started.Add(20 * time.Minute)
	return domaintrip.Trip{
		ID:         uuid.New(),
		UserID:     uuid.New(),
		DriverID:   uuid.New(),
		Price:      1450,
		StartedAt:  started,
		FinishedAt: &finished,
	}
}

func TestTripCompleted_Success(t *testing.T) {
	trip := sampleTrip()
	eventID := uuid.New()
	producer := &fakeProducer{}
	m := &fakeMetrics{}

	pub := events.NewTripEvents(producer, "trip.events.v1", fixedGen{eventID}, time.Second, m, discardLogger{})
	pub.TripCompleted(context.Background(), trip)

	if producer.got.Topic != "trip.events.v1" {
		t.Errorf("topic = %q, want trip.events.v1", producer.got.Topic)
	}
	if string(producer.got.Key) != trip.ID.String() {
		t.Errorf("key = %q, want %q", producer.got.Key, trip.ID.String())
	}
	if producer.got.Headers["event_type"] != tripCompletedEventType {
		t.Errorf("event_type header = %q", producer.got.Headers["event_type"])
	}
	if producer.got.Headers["event_id"] != eventID.String() {
		t.Errorf("event_id header = %q, want %q", producer.got.Headers["event_id"], eventID.String())
	}
	if producer.got.Headers["content-type"] != "application/json" {
		t.Errorf("content-type header = %q", producer.got.Headers["content-type"])
	}

	var body map[string]any
	if err := json.Unmarshal(producer.got.Value, &body); err != nil {
		t.Fatalf("payload is not valid JSON: %v", err)
	}
	if body["trip_id"] != trip.ID.String() {
		t.Errorf("trip_id = %v, want %v", body["trip_id"], trip.ID)
	}
	if body["event_type"] != tripCompletedEventType {
		t.Errorf("event_type = %v", body["event_type"])
	}

	if len(m.results) != 1 || m.results[0] != "ok" {
		t.Errorf("metrics = %v, want [ok]", m.results)
	}
	if len(m.eventTypes) != 1 || m.eventTypes[0] != tripCompletedEventType {
		t.Errorf("event types = %v, want [%s]", m.eventTypes, tripCompletedEventType)
	}
}

func TestTripCompleted_PublishError_DoesNotPanic(t *testing.T) {
	trip := sampleTrip()
	producer := &fakeProducer{err: context.DeadlineExceeded}
	m := &fakeMetrics{}

	pub := events.NewTripEvents(producer, "trip.events.v1", fixedGen{uuid.New()}, time.Second, m, discardLogger{})
	pub.TripCompleted(context.Background(), trip) // must not panic, must not return anything

	if len(m.results) != 1 || m.results[0] != "error" {
		t.Errorf("metrics = %v, want [error]", m.results)
	}
}

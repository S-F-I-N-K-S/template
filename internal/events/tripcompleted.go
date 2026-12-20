package events

import (
	"context"
	"encoding/json"
	"time"

	"github.com/google/uuid"

	domaintrip "github.com/S-F-I-N-K-S/template/internal/domain/trip"
	"github.com/S-F-I-N-K-S/template/internal/infra/kafka"
)

type tripCompletedEvent struct {
	EventID    uuid.UUID `json:"event_id"`
	EventType  string    `json:"event_type"`
	TripID     uuid.UUID `json:"trip_id"`
	UserID     uuid.UUID `json:"user_id"`
	DriverID   uuid.UUID `json:"driver_id"`
	Price      int64     `json:"price"`
	StartedAt  time.Time `json:"started_at"`
	FinishedAt time.Time `json:"finished_at"`
	OccurredAt time.Time `json:"occurred_at"`
}

const eventTypeTripCompleted = "trip.completed"

type producer interface {
	Publish(ctx context.Context, msg kafka.Message) error
}

type metrics interface {
	EventPublished(ctx context.Context, eventType, result string)
}

type logger interface {
	ErrorCtx(ctx context.Context, msg string, args ...any)
}

type idGenerator interface {
	New() uuid.UUID
}

type TripEvents struct {
	producer       producer
	topic          string
	gen            idGenerator
	publishTimeout time.Duration
	m              metrics
	log            logger
}

func NewTripEvents(producer producer, topic string, gen idGenerator, publishTimeout time.Duration,
	m metrics, log logger,
) *TripEvents {
	return &TripEvents{producer: producer, topic: topic, gen: gen, publishTimeout: publishTimeout, m: m, log: log}
}

func (e *TripEvents) TripCompleted(ctx context.Context, t domaintrip.Trip) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), e.publishTimeout)
	defer cancel()

	finishedAt := t.FinishedAt
	var finishedAtVal time.Time
	if finishedAt != nil {
		finishedAtVal = *finishedAt
	}

	eventID := e.gen.New()
	body := tripCompletedEvent{
		EventID:    eventID,
		EventType:  eventTypeTripCompleted,
		TripID:     t.ID,
		UserID:     t.UserID,
		DriverID:   t.DriverID,
		Price:      t.Price,
		StartedAt:  t.StartedAt,
		FinishedAt: finishedAtVal,
		OccurredAt: time.Now().UTC(),
	}

	payload, err := json.Marshal(body)
	if err != nil {
		e.log.ErrorCtx(ctx, "marshal trip completed event failed", "trip_id", t.ID, "err", err)
		e.m.EventPublished(ctx, eventTypeTripCompleted, "error")
		return
	}

	err = e.producer.Publish(ctx, kafka.Message{
		Topic: e.topic,
		Key:   []byte(t.ID.String()),
		Headers: map[string]string{
			"event_type":   eventTypeTripCompleted,
			"event_id":     eventID.String(),
			"content-type": "application/json",
		},
		Value: payload,
	})
	if err != nil {
		e.log.ErrorCtx(ctx, "publish trip completed event failed", "trip_id", t.ID, "event_id", eventID, "err", err)
		e.m.EventPublished(ctx, eventTypeTripCompleted, "error")
		return
	}

	e.m.EventPublished(ctx, eventTypeTripCompleted, "ok")
}

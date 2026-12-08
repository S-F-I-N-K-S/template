package tripcommands_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/S-F-I-N-K-S/template/internal/consumer/tripcommands"
	domaintrip "github.com/S-F-I-N-K-S/template/internal/domain/trip"
	"github.com/S-F-I-N-K-S/template/internal/infra/kafka"
	"github.com/S-F-I-N-K-S/template/internal/model"
)

type discardLogger struct{}

func (discardLogger) InfoCtx(context.Context, string, ...any)  {}
func (discardLogger) ErrorCtx(context.Context, string, ...any) {}

type fakeTx struct{}

func (fakeTx) Do(ctx context.Context, fn func(context.Context) error) error { return fn(ctx) }

type fakeCommands struct {
	existing map[uuid.UUID]uuid.UUID
	inserted map[uuid.UUID]uuid.UUID
}

func newFakeCommands() *fakeCommands {
	return &fakeCommands{existing: map[uuid.UUID]uuid.UUID{}, inserted: map[uuid.UUID]uuid.UUID{}}
}

func (f *fakeCommands) Exists(_ context.Context, commandID uuid.UUID) (uuid.UUID, bool, error) {
	tripID, ok := f.existing[commandID]
	return tripID, ok, nil
}

func (f *fakeCommands) Insert(_ context.Context, commandID, tripID uuid.UUID) error {
	f.inserted[commandID] = tripID
	return nil
}

type fakeCreate struct {
	gotIn model.CreateTripInput
	trip  domaintrip.Trip
	err   error
}

func (f *fakeCreate) Execute(_ context.Context, in model.CreateTripInput) (domaintrip.Trip, error) {
	f.gotIn = in
	return f.trip, f.err
}

type fakeMetrics struct{ results []string }

func (m *fakeMetrics) CommandConsumed(_ context.Context, result string) {
	m.results = append(m.results, result)
}

func validCommandJSON(commandID uuid.UUID) []byte {
	return []byte(`{
		"command_id": "` + commandID.String() + `",
		"user_id": "11111111-1111-1111-1111-111111111111",
		"driver_id": "22222222-2222-2222-2222-222222222222",
		"start_point": {"latitude": 55.75, "longitude": 37.62},
		"end_point": {"latitude": 59.94, "longitude": 30.31},
		"price": 1450,
		"issued_at": "2026-10-27T12:00:00Z"
	}`)
}

func TestHandle_Created(t *testing.T) {
	commandID := uuid.New()
	trip := domaintrip.Trip{ID: uuid.New()}
	cmds := newFakeCommands()
	create := &fakeCreate{trip: trip}
	m := &fakeMetrics{}

	h := tripcommands.NewHandler(fakeTx{}, cmds, create, m, discardLogger{})
	err := h.Handle(context.Background(), kafka.ConsumedMessage{Value: validCommandJSON(commandID)})
	if err != nil {
		t.Fatalf("Handle() err = %v, want nil", err)
	}
	if create.gotIn.DriverID.String() != "22222222-2222-2222-2222-222222222222" {
		t.Errorf("DriverID = %v", create.gotIn.DriverID)
	}
	if cmds.inserted[commandID] != trip.ID {
		t.Errorf("processed_commands not recorded for %v", commandID)
	}
	if len(m.results) != 1 || m.results[0] != "created" {
		t.Errorf("metrics = %v, want [created]", m.results)
	}
}

func TestHandle_Duplicate(t *testing.T) {
	commandID := uuid.New()
	existingTripID := uuid.New()
	cmds := newFakeCommands()
	cmds.existing[commandID] = existingTripID
	create := &fakeCreate{}
	m := &fakeMetrics{}

	h := tripcommands.NewHandler(fakeTx{}, cmds, create, m, discardLogger{})
	err := h.Handle(context.Background(), kafka.ConsumedMessage{Value: validCommandJSON(commandID)})
	if err != nil {
		t.Fatalf("Handle() err = %v, want nil", err)
	}
	if create.gotIn != (model.CreateTripInput{}) {
		t.Error("create usecase should not be called for a duplicate command")
	}
	if len(m.results) != 1 || m.results[0] != "duplicate" {
		t.Errorf("metrics = %v, want [duplicate]", m.results)
	}
}

func TestHandle_Conflict_GoesToDLQ(t *testing.T) {
	commandID := uuid.New()
	cmds := newFakeCommands()
	create := &fakeCreate{err: domaintrip.ErrDriverBusy}
	m := &fakeMetrics{}

	h := tripcommands.NewHandler(fakeTx{}, cmds, create, m, discardLogger{})
	err := h.Handle(context.Background(), kafka.ConsumedMessage{Value: validCommandJSON(commandID)})
	if err == nil {
		t.Fatal("Handle() err = nil, want error (so generic consumer sends it to DLQ)")
	}
	if !errors.Is(err, domaintrip.ErrDriverBusy) {
		t.Errorf("err = %v, want wrapping ErrDriverBusy", err)
	}
	if len(m.results) != 1 || m.results[0] != "conflict" {
		t.Errorf("metrics = %v, want [conflict]", m.results)
	}
}

func TestHandle_InvalidJSON_GoesToDLQ(t *testing.T) {
	cmds := newFakeCommands()
	create := &fakeCreate{}
	m := &fakeMetrics{}

	h := tripcommands.NewHandler(fakeTx{}, cmds, create, m, discardLogger{})
	err := h.Handle(context.Background(), kafka.ConsumedMessage{Value: []byte("not json")})
	if err == nil {
		t.Fatal("Handle() err = nil, want error")
	}
	if len(m.results) != 1 || m.results[0] != "invalid" {
		t.Errorf("metrics = %v, want [invalid]", m.results)
	}
}

func TestHandle_MissingCommandID_GoesToDLQ(t *testing.T) {
	cmds := newFakeCommands()
	create := &fakeCreate{}
	m := &fakeMetrics{}

	h := tripcommands.NewHandler(fakeTx{}, cmds, create, m, discardLogger{})
	body := []byte(`{"user_id":"11111111-1111-1111-1111-111111111111","issued_at":"` + time.Now().Format(time.RFC3339) + `"}`)
	err := h.Handle(context.Background(), kafka.ConsumedMessage{Value: body})
	if err == nil {
		t.Fatal("Handle() err = nil, want error")
	}
	if len(m.results) != 1 || m.results[0] != "invalid" {
		t.Errorf("metrics = %v, want [invalid]", m.results)
	}
}

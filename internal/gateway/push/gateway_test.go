package push_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	. "github.com/S-F-I-N-K-S/template/internal/gateway/push"
	pushv1 "github.com/S-F-I-N-K-S/template/internal/generated/push/v1"
)

type stubClient struct {
	resp *pushv1.SendPushResponse
	err  error

	gotReq *pushv1.SendPushRequest
}

func (s *stubClient) SendPush(_ context.Context, in *pushv1.SendPushRequest, _ ...grpc.CallOption) (*pushv1.SendPushResponse, error) {
	s.gotReq = in
	if s.err != nil {
		return nil, s.err
	}
	return s.resp, nil
}

type noopMetrics struct{ results []string }

func (m *noopMetrics) PushRequested(_ context.Context, result string) {
	m.results = append(m.results, result)
}

type noopLogger struct{}

func (noopLogger) ErrorCtx(context.Context, string, ...any) {}

func TestRequestPosition_Success(t *testing.T) {
	driverID, tripID := uuid.New(), uuid.New()
	cl := &stubClient{resp: &pushv1.SendPushResponse{MessageId: "m1"}}
	m := &noopMetrics{}

	gw := New(cl, time.Second, nil, m, noopLogger{})
	if err := gw.RequestPosition(context.Background(), driverID, tripID); err != nil {
		t.Fatalf("RequestPosition() = %v, want nil", err)
	}

	if cl.gotReq.GetRecipientId() != driverID.String() {
		t.Errorf("RecipientId = %q, want %q", cl.gotReq.GetRecipientId(), driverID.String())
	}
	if cl.gotReq.GetKind() != pushv1.PushKind_PUSH_KIND_REQUEST_POSITION {
		t.Errorf("Kind = %v, want PUSH_KIND_REQUEST_POSITION", cl.gotReq.GetKind())
	}
	if cl.gotReq.GetData()["trip_id"] != tripID.String() {
		t.Errorf("Data[trip_id] = %q, want %q", cl.gotReq.GetData()["trip_id"], tripID.String())
	}
	if len(m.results) != 1 || m.results[0] != "success" {
		t.Errorf("metrics results = %v, want [success]", m.results)
	}
}

func TestRequestPosition_Unavailable(t *testing.T) {
	cl := &stubClient{err: status.Error(codes.Unavailable, "down")}
	m := &noopMetrics{}

	gw := New(cl, time.Second, nil, m, noopLogger{})
	err := gw.RequestPosition(context.Background(), uuid.New(), uuid.New())
	if !errors.Is(err, ErrUnavailable) {
		t.Fatalf("err = %v, want ErrUnavailable", err)
	}
	if len(m.results) != 1 || m.results[0] != "unavailable" {
		t.Errorf("metrics results = %v, want [unavailable]", m.results)
	}
}

func TestRequestPosition_DeadlineExceeded(t *testing.T) {
	cl := &stubClient{err: status.Error(codes.DeadlineExceeded, "timeout")}
	m := &noopMetrics{}

	gw := New(cl, time.Second, nil, m, noopLogger{})
	err := gw.RequestPosition(context.Background(), uuid.New(), uuid.New())
	if !errors.Is(err, ErrUnavailable) {
		t.Fatalf("err = %v, want ErrUnavailable", err)
	}
	if len(m.results) != 1 || m.results[0] != "deadline_exceeded" {
		t.Errorf("metrics results = %v, want [deadline_exceeded]", m.results)
	}
}

func TestRequestPosition_ResourceExhausted(t *testing.T) {
	cl := &stubClient{err: status.Error(codes.ResourceExhausted, "busy")}
	m := &noopMetrics{}

	gw := New(cl, time.Second, nil, m, noopLogger{})
	err := gw.RequestPosition(context.Background(), uuid.New(), uuid.New())
	if !errors.Is(err, ErrUnavailable) {
		t.Fatalf("err = %v, want ErrUnavailable", err)
	}
	if len(m.results) != 1 || m.results[0] != "resource_exhausted" {
		t.Errorf("metrics results = %v, want [resource_exhausted]", m.results)
	}
}

func TestRequestPosition_Rejected(t *testing.T) {
	cl := &stubClient{err: status.Error(codes.InvalidArgument, "bad request")}
	m := &noopMetrics{}

	gw := New(cl, time.Second, nil, m, noopLogger{})
	err := gw.RequestPosition(context.Background(), uuid.New(), uuid.New())
	if !errors.Is(err, ErrRejected) {
		t.Fatalf("err = %v, want ErrRejected", err)
	}
	if len(m.results) != 1 || m.results[0] != "rejected" {
		t.Errorf("metrics results = %v, want [rejected]", m.results)
	}
}

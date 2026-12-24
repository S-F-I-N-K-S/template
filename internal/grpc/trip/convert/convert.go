package convert

import (
	"time"

	"github.com/google/uuid"
	"google.golang.org/protobuf/types/known/timestamppb"

	domainposition "github.com/S-F-I-N-K-S/template/internal/domain/position"
	domaintrip "github.com/S-F-I-N-K-S/template/internal/domain/trip"
	tripv1 "github.com/S-F-I-N-K-S/template/internal/generated/trip/v1"
)

func ParseUUID(field, value string) (uuid.UUID, error) {
	id, err := uuid.Parse(value)
	if err != nil {
		return uuid.Nil, &domaintrip.ValidationError{Field: field, Reason: "must be a valid UUID"}
	}
	if id == uuid.Nil {
		return uuid.Nil, &domaintrip.ValidationError{Field: field, Reason: "is required"}
	}
	return id, nil
}

func Coordinates(c *tripv1.Coordinates) domaintrip.Coordinates {
	if c == nil {
		return domaintrip.Coordinates{}
	}
	return domaintrip.Coordinates{Latitude: c.GetLatitude(), Longitude: c.GetLongitude()}
}

func ProtoCoordinates(c domaintrip.Coordinates) *tripv1.Coordinates {
	return &tripv1.Coordinates{Latitude: c.Latitude, Longitude: c.Longitude}
}

func Status(s domaintrip.Status) tripv1.TripStatus {
	switch s {
	case domaintrip.StatusActive:
		return tripv1.TripStatus_TRIP_STATUS_ACTIVE
	case domaintrip.StatusCompleted:
		return tripv1.TripStatus_TRIP_STATUS_COMPLETED
	default:
		return tripv1.TripStatus_TRIP_STATUS_UNSPECIFIED
	}
}

func Timestamp(t time.Time) *timestamppb.Timestamp {
	if t.IsZero() {
		return nil
	}
	return timestamppb.New(t)
}

func TimestampPtr(t *time.Time) *timestamppb.Timestamp {
	if t == nil {
		return nil
	}
	return Timestamp(*t)
}

func Trip(t domaintrip.Trip) *tripv1.Trip {
	return &tripv1.Trip{
		Id:             t.ID.String(),
		UserId:         t.UserID.String(),
		DriverId:       t.DriverID.String(),
		StartPoint:     ProtoCoordinates(t.StartPoint),
		EndPoint:       ProtoCoordinates(t.EndPoint),
		Price:          t.Price,
		Status:         Status(t.Status),
		StartedAt:      Timestamp(t.StartedAt),
		FinishedAt:     TimestampPtr(t.FinishedAt),
		LastPositionAt: TimestampPtr(t.LastPositionAt),
	}
}

func Position(p domainposition.Position) *tripv1.Position {
	return &tripv1.Position{
		Id:          p.ID,
		TripId:      p.TripID.String(),
		Coordinates: ProtoCoordinates(p.Coordinates),
		RecordedAt:  Timestamp(p.RecordedAt),
	}
}

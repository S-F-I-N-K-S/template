package container

import (
	"context"
	"errors"
	"fmt"
	"net"
	stdhttp "net/http"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	grpchealth "google.golang.org/grpc/health"
	healthv1 "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/reflection"

	"github.com/S-F-I-N-K-S/template/internal/config"
	"github.com/S-F-I-N-K-S/template/internal/consumer/tripcommands"
	"github.com/S-F-I-N-K-S/template/internal/events"
	pushgw "github.com/S-F-I-N-K-S/template/internal/gateway/push"
	pushv1 "github.com/S-F-I-N-K-S/template/internal/generated/push/v1"
	tripv1 "github.com/S-F-I-N-K-S/template/internal/generated/trip/v1"
	grpcinterceptor "github.com/S-F-I-N-K-S/template/internal/grpc/interceptor"
	grpctrip "github.com/S-F-I-N-K-S/template/internal/grpc/trip"
	grpcaddposition "github.com/S-F-I-N-K-S/template/internal/grpc/trip/addposition"
	grpccreate "github.com/S-F-I-N-K-S/template/internal/grpc/trip/create"
	grpcfinish "github.com/S-F-I-N-K-S/template/internal/grpc/trip/finish"
	grpcget "github.com/S-F-I-N-K-S/template/internal/grpc/trip/get"
	grpclistpositions "github.com/S-F-I-N-K-S/template/internal/grpc/trip/listpositions"
	httpapi "github.com/S-F-I-N-K-S/template/internal/http"
	"github.com/S-F-I-N-K-S/template/internal/http/domainerror"
	"github.com/S-F-I-N-K-S/template/internal/http/health"
	"github.com/S-F-I-N-K-S/template/internal/http/trip/create"
	chandlers "github.com/S-F-I-N-K-S/template/internal/http/trip/finish"
	gethandler "github.com/S-F-I-N-K-S/template/internal/http/trip/get"
	positionlisthandler "github.com/S-F-I-N-K-S/template/internal/http/trip/position/list"
	positionsavehandler "github.com/S-F-I-N-K-S/template/internal/http/trip/position/save"
	"github.com/S-F-I-N-K-S/template/internal/infra/kafka"
	"github.com/S-F-I-N-K-S/template/internal/infra/postgres"
	"github.com/S-F-I-N-K-S/template/internal/infra/telemetry"
	"github.com/S-F-I-N-K-S/template/internal/infra/transaction"
	repoposition "github.com/S-F-I-N-K-S/template/internal/repository/position"
	repoprocessedcommand "github.com/S-F-I-N-K-S/template/internal/repository/processedcommand"
	repostrip "github.com/S-F-I-N-K-S/template/internal/repository/trip"
	ucCreate "github.com/S-F-I-N-K-S/template/internal/usecase/trip/create"
	ucFinish "github.com/S-F-I-N-K-S/template/internal/usecase/trip/finish"
	ucGet "github.com/S-F-I-N-K-S/template/internal/usecase/trip/get"
	ucPositionList "github.com/S-F-I-N-K-S/template/internal/usecase/trip/position/list"
	ucPositionSave "github.com/S-F-I-N-K-S/template/internal/usecase/trip/position/save"
	workerpositions "github.com/S-F-I-N-K-S/template/internal/worker/positions"
)

type Container struct {
	server     *stdhttp.Server
	grpcServer *grpc.Server
	grpcLis    net.Listener
	pool       *pgxpool.Pool
	telemetry  *telemetry.Telemetry
	workers    *workerpositions.Pool
	pushConn   *grpc.ClientConn
	pushClient *pushgw.Gateway

	producerClient *kafka.Producer
	consumer       *kafka.Consumer
	lagGauge       *kafka.LagGauge

	log *telemetry.Logger

	consumerCancel context.CancelFunc
	consumerDone   chan struct{}
	lagDone        chan struct{}
}

func New(ctx context.Context, cfg *config.Config) (*Container, error) {
	tm, err := telemetry.Setup(ctx, telemetry.Config{
		ServiceName:    "tripgo",
		ServiceVersion: cfg.ServiceVersion,
		LogLevel:       cfg.LogLevel,
	})
	if err != nil {
		return nil, err
	}

	log := tm.Logger
	log.Info("starting service", "http_addr", cfg.HTTPAddr, "grpc_addr", cfg.GRPCAddr, "version", cfg.ServiceVersion)

	pool, err := postgres.NewPool(ctx, cfg, tm.TracerProvider, tm.MeterProvider)
	if err != nil {
		_ = tm.Shutdown(context.Background())
		return nil, err
	}

	txm := transaction.New(pool)
	trips := repostrip.NewRepository(pool, cfg.DatabaseQueryTimeout)
	history := repostrip.NewHistoryRepository(pool, cfg.DatabaseQueryTimeout)
	positionsRepo := repoposition.NewRepository(pool, cfg.DatabaseQueryTimeout)
	processedCommands := repoprocessedcommand.NewRepository(pool, cfg.DatabaseQueryTimeout)

	meter := tm.MeterProvider.Meter("tripgo")
	tripMetrics, err := telemetry.NewTripMetrics(meter)
	if err != nil {
		return nil, shutdownOnErr(tm, pool, err)
	}
	httpMetrics, err := telemetry.NewHTTPInstruments(meter)
	if err != nil {
		return nil, shutdownOnErr(tm, pool, err)
	}
	grpcMetrics, err := telemetry.NewGRPCInstruments(meter)
	if err != nil {
		return nil, shutdownOnErr(tm, pool, err)
	}
	positionMetrics, err := telemetry.NewPositionMetrics(meter)
	if err != nil {
		return nil, shutdownOnErr(tm, pool, err)
	}
	workerMetrics, err := telemetry.NewWorkerMetrics(meter)
	if err != nil {
		return nil, shutdownOnErr(tm, pool, err)
	}
	pushMetrics, err := telemetry.NewPushMetrics(meter)
	if err != nil {
		return nil, shutdownOnErr(tm, pool, err)
	}
	eventMetrics, err := telemetry.NewEventMetrics(meter)
	if err != nil {
		return nil, shutdownOnErr(tm, pool, err)
	}
	commandMetrics, err := telemetry.NewCommandMetrics(meter)
	if err != nil {
		return nil, shutdownOnErr(tm, pool, err)
	}
	messagingMetrics, err := telemetry.NewMessagingMetrics(meter)
	if err != nil {
		return nil, shutdownOnErr(tm, pool, err)
	}

	errs := domainerror.NewWriter(log)

	pushConn, err := grpc.NewClient(cfg.PushGRPCAddr,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithChainUnaryInterceptor(grpcinterceptor.ClientMetrics(grpcMetrics)),
	)
	if err != nil {
		return nil, shutdownOnErr(tm, pool, fmt.Errorf("dial push service: %w", err))
	}
	pushClient := pushgw.New(pushv1.NewPushServiceClient(pushConn), cfg.PushRequestTimeout,
		tm.TracerProvider.Tracer("tripgo/gateway/push"), pushMetrics, log)

	workerPool := workerpositions.New(
		workerpositions.Config{
			CheckInterval:  cfg.PositionCheckInterval,
			StaleAfter:     cfg.PositionStaleAfter,
			Workers:        cfg.PositionWorkers,
			QueueSize:      cfg.PositionQueueSize,
			RequestTimeout: cfg.PushRequestTimeout,
		},
		staleTripLister{trips: trips},
		pushClient,
		workerMetrics,
		log,
		systemClock{},
		workerpositions.NewTicker(cfg.PositionCheckInterval),
		tm.TracerProvider.Tracer("tripgo/worker/positions"),
	)

	producerClient, err := kafka.NewProducerClient(cfg.BrokerBrokers)
	if err != nil {
		return nil, shutdownOnErr(tm, pool, err)
	}
	producer := kafka.NewProducer(producerClient, messagingMetrics)
	tripEvents := events.NewTripEvents(producer, cfg.TripEventsTopic, uuidGen{}, cfg.EventPublishTimeout, eventMetrics, log)

	createUC := ucCreate.New(txm, trips, history, systemClock{}, uuidGen{}, tripMetrics, log)
	getUC := ucGet.New(trips, log)
	finishUC := ucFinish.New(txm, trips, history, systemClock{}, tripMetrics, tripEvents, log)
	savePositionUC := ucPositionSave.New(txm, trips, positionsRepo, workerPool, systemClock{}, positionMetrics, log)
	listPositionUC := ucPositionList.New(trips, positionsRepo, log)

	dlqSink := kafka.NewDLQSink(producer, cfg.TripCommandsDLQTopic)
	consumerClient, err := kafka.NewConsumerClient(cfg.BrokerBrokers, cfg.ConsumerGroup, cfg.TripCommandsTopic)
	if err != nil {
		return nil, shutdownOnErr(tm, pool, err)
	}
	commandHandler := tripcommands.NewHandler(txm, processedCommands, createUC, commandMetrics, log)
	consumer := kafka.NewConsumer(consumerClient, commandHandler, dlqSink, commandMetrics, cfg.ShutdownTimeout, log)

	lagGauge, err := kafka.NewLagGauge(cfg.BrokerBrokers, cfg.ConsumerGroup, []string{cfg.TripCommandsTopic},
		cfg.ConsumerLagInterval, commandMetrics.ConsumerLag, log)
	if err != nil {
		return nil, shutdownOnErr(tm, pool, err)
	}

	router := httpapi.NewRouter(httpapi.Deps{
		Create:       create.New(createUC, errs),
		Get:          gethandler.New(getUC, errs),
		Finish:       chandlers.New(finishUC, errs),
		SavePosition: positionsavehandler.New(savePositionUC, errs),
		ListPosition: positionlisthandler.New(listPositionUC, errs),
		Health:       health.New(poolPinger{pool: pool}),
		Errs:         errs,
		Logger:       log,
		Metrics:      httpMetrics,
		Tracer:       tm.TracerProvider,
	})

	grpcLis, err := net.Listen("tcp", cfg.GRPCAddr)
	if err != nil {
		return nil, shutdownOnErr(tm, pool, fmt.Errorf("listen grpc: %w", err))
	}
	grpcServer := grpc.NewServer(
		grpc.StatsHandler(otelgrpc.NewServerHandler()),
		grpc.ChainUnaryInterceptor(
			grpcinterceptor.Recover(log),
			grpcinterceptor.Logging(log),
			grpcinterceptor.Metrics(grpcMetrics),
		),
	)
	tripServer := grpctrip.NewServer(
		grpccreate.New(createUC, log),
		grpcget.New(getUC, log),
		grpcfinish.New(finishUC, log),
		grpcaddposition.New(savePositionUC, log),
		grpclistpositions.New(listPositionUC, log),
	)
	tripv1.RegisterTripServiceServer(grpcServer, tripServer)

	healthServer := grpchealth.NewServer()
	healthServer.SetServingStatus("", healthv1.HealthCheckResponse_SERVING)
	healthServer.SetServingStatus("tripgo.trip.v1.TripService", healthv1.HealthCheckResponse_SERVING)
	healthv1.RegisterHealthServer(grpcServer, healthServer)
	reflection.Register(grpcServer)

	workerPool.Start()

	consumerCtx, consumerCancel := context.WithCancel(context.Background())
	consumerDone := make(chan struct{})
	go func() {
		defer close(consumerDone)
		if err := consumer.Run(consumerCtx); err != nil && !errors.Is(err, context.Canceled) {
			log.ErrorCtx(consumerCtx, "trip commands consumer stopped", "err", err)
		}
	}()

	lagDone := make(chan struct{})
	go func() {
		defer close(lagDone)
		lagGauge.Run(consumerCtx)
	}()

	go func() {
		if err := grpcServer.Serve(grpcLis); err != nil && !errors.Is(err, grpc.ErrServerStopped) {
			log.ErrorCtx(context.Background(), "grpc server stopped", "err", err)
		}
	}()

	return &Container{
		server: &stdhttp.Server{
			Addr:              cfg.HTTPAddr,
			Handler:           router,
			ReadTimeout:       cfg.HTTPReadTimeout,
			ReadHeaderTimeout: cfg.HTTPReadHeaderTimeout,
			WriteTimeout:      cfg.HTTPWriteTimeout,
			IdleTimeout:       cfg.HTTPIdleTimeout,
		},
		grpcServer:     grpcServer,
		grpcLis:        grpcLis,
		pool:           pool,
		telemetry:      tm,
		workers:        workerPool,
		pushConn:       pushConn,
		pushClient:     pushClient,
		producerClient: producer,
		consumer:       consumer,
		lagGauge:       lagGauge,
		log:            log,
		consumerCancel: consumerCancel,
		consumerDone:   consumerDone,
		lagDone:        lagDone,
	}, nil
}

func (c *Container) Run() error {
	if err := c.server.ListenAndServe(); !errors.Is(err, stdhttp.ErrServerClosed) {
		return err
	}
	return nil
}

func (c *Container) Shutdown(ctx context.Context) error {
	var errs []error
	if err := c.server.Shutdown(ctx); err != nil {
		errs = append(errs, err)
	}

	stopped := make(chan struct{})
	go func() {
		c.grpcServer.GracefulStop()
		close(stopped)
	}()
	select {
	case <-stopped:
	case <-ctx.Done():
		c.grpcServer.Stop()
	}

	if err := c.workers.Stop(ctx); err != nil {
		errs = append(errs, err)
	}

	c.consumerCancel()
	select {
	case <-c.consumerDone:
	case <-ctx.Done():
		c.log.ErrorCtx(ctx, "shutdown timed out waiting for trip commands consumer to drain")
	}
	select {
	case <-c.lagDone:
	case <-ctx.Done():
	}
	c.consumer.Close()
	c.lagGauge.Close()
	c.producerClient.Close()

	if err := c.pushConn.Close(); err != nil {
		errs = append(errs, err)
	}

	c.pool.Close()
	if err := c.telemetry.Shutdown(ctx); err != nil {
		errs = append(errs, err)
	}
	return errors.Join(errs...)
}

func shutdownOnErr(tm *telemetry.Telemetry, pool *pgxpool.Pool, err error) error {
	_ = tm.Shutdown(context.Background())
	pool.Close()
	return err
}

type systemClock struct{}

func (systemClock) Now() time.Time { return time.Now() }

type uuidGen struct{}

func (uuidGen) New() uuid.UUID { return uuid.New() }

type poolPinger struct {
	pool interface {
		Ping(ctx context.Context) error
	}
}

func (p poolPinger) Ping(ctx context.Context) error { return p.pool.Ping(ctx) }

type staleTripLister struct {
	trips *repostrip.Repository
}

func (s staleTripLister) ListStaleActive(
	ctx context.Context, staleAfter time.Duration, now time.Time,
) ([]workerpositions.StaleTrip, error) {
	rows, err := s.trips.ListStaleActive(ctx, staleAfter, now)
	if err != nil {
		return nil, err
	}
	out := make([]workerpositions.StaleTrip, 0, len(rows))
	for _, r := range rows {
		out = append(out, workerpositions.StaleTrip{TripID: r.TripID, DriverID: r.DriverID})
	}
	return out, nil
}

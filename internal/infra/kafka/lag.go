package kafka

import (
	"context"
	"time"

	"github.com/twmb/franz-go/pkg/kadm"
	"github.com/twmb/franz-go/pkg/kgo"
)

type LagGauge struct {
	admin  *kadm.Client
	group  string
	topics []string
	period time.Duration
	report func(ctx context.Context, lag int64)
	log    logger
}

func NewLagGauge(brokers []string, group string, topics []string, period time.Duration,
	report func(ctx context.Context, lag int64), log logger,
) (*LagGauge, error) {
	cl, err := kgo.NewClient(kgo.SeedBrokers(brokers...))
	if err != nil {
		return nil, err
	}
	return &LagGauge{
		admin:  kadm.NewClient(cl),
		group:  group,
		topics: topics,
		period: period,
		report: report,
		log:    log,
	}, nil
}

func (g *LagGauge) Run(ctx context.Context) {
	ticker := time.NewTicker(g.period)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			g.reportOnce(ctx)
		}
	}
}

func (g *LagGauge) reportOnce(ctx context.Context) {
	committed, err := g.admin.FetchOffsets(ctx, g.group)
	if err != nil {
		g.log.ErrorCtx(ctx, "lag gauge: fetch committed offsets failed", "group", g.group, "err", err)
		return
	}
	end, err := g.admin.ListEndOffsets(ctx, g.topics...)
	if err != nil {
		g.log.ErrorCtx(ctx, "lag gauge: list end offsets failed", "group", g.group, "err", err)
		return
	}

	var total int64
	for _, topic := range g.topics {
		for partition, committedOffset := range committed[topic] {
			if committedOffset.Err != nil {
				continue
			}
			endOffset, ok := end[topic][partition]
			if !ok || endOffset.Err != nil {
				continue
			}
			if d := endOffset.Offset - committedOffset.At; d > 0 {
				total += d
			}
		}
	}

	g.report(ctx, total)
}

func (g *LagGauge) Close() {
	g.admin.Close()
}

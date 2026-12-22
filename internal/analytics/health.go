package analytics

import (
	"context"
	"errors"
)

type Pinger interface {
	Ping(ctx context.Context) error
}

type Health struct {
	pinger Pinger
}

func NewHealth(pinger Pinger) *Health {
	return &Health{pinger: pinger}
}

func (h *Health) Check(ctx context.Context) error {
	if h == nil || h.pinger == nil {
		return errors.New("health check dependency is not configured")
	}
	return h.pinger.Ping(ctx)
}

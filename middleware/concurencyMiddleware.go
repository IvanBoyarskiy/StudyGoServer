package middleware

import (
	"StudyGoServer/internal/httpresponse"
	"errors"
	"net/http"

	"github.com/prometheus/client_golang/prometheus"
)

var (
	concurrencyActive = prometheus.NewGauge(
		prometheus.GaugeOpts{
			Name: "studygo_concurrency_active",
			Help: "Количество активных операций Concurrency Limiter",
		},
	)

	concurrencyRejected = prometheus.NewCounter(
		prometheus.CounterOpts{
			Name: "studygo_concurrency_rejected_total",
			Help: "Количество запросов, отклонённых Concurrency Limiter",
		},
	)
)

func init() {
	prometheus.MustRegister(
		concurrencyActive,
		concurrencyRejected,
	)
}

type ConcurrencyLimiter struct {
	semaphore chan struct{}
}

func NewConcurrencyLimiter(maxConcurrent int) (*ConcurrencyLimiter, error) {
	if maxConcurrent <= 0 {
		return nil, errors.New("maxConcurrent must be greater than zero")
	}

	return &ConcurrencyLimiter{
		semaphore: make(chan struct{}, maxConcurrent),
	}, nil
}

func (l *ConcurrencyLimiter) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case l.semaphore <- struct{}{}:
			concurrencyActive.Inc()

			defer func() {
				concurrencyActive.Dec()
				<-l.semaphore
			}()

			next.ServeHTTP(w, r)

		default:
			concurrencyRejected.Inc()

			httpresponse.WriteError(
				w,
				http.StatusServiceUnavailable,
				"concurrency_limit_exceeded",
				"Сервер временно перегружен",
			)
		}
	})
}

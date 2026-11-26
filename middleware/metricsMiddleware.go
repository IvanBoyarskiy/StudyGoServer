package middleware

import (
	"context"
	"net/http"
	"strconv"
	"time"

	"github.com/prometheus/client_golang/prometheus"
)

var (
	httpRequestCounter = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "http_request_total",
		Help: "Общее количество запросов",
	}, []string{"method", "endpoint", "status"})

	httpRequestAborted = prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Name: "http_request_aborted_total",
			Help: "Количество аварийно прерванных HTTP-запросов",
		},
		[]string{"method", "endpoint"},
	)

	httpRequestDuration = prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "http_request_duration_seconds",
		Help:    "Время выполнения запроса в секундах",
		Buckets: []float64{.005, .01, .025, .05, .1, .25, .5, 1, 2.5, 5, 10},
	}, []string{"method", "endpoint"})
)

func init() {
	prometheus.MustRegister(httpRequestCounter)
	prometheus.MustRegister(httpRequestDuration)
	prometheus.MustRegister(httpRequestAborted)
}

func MetricsMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()

		rw := &responseWriter{ResponseWriter: w, statusCode: http.StatusOK}

		defer func() {
			duration := time.Since(start).Seconds()
			status := strconv.Itoa(rw.statusCode)

			endpoint := r.Pattern
			if endpoint == "" {
				endpoint = "unmatched"
			}

			panicValue := recover()

			switch {
			case panicValue == http.ErrAbortHandler:
				httpRequestAborted.WithLabelValues(
					r.Method, endpoint,
				).Inc()

				status = "aborted"

			case r.Context().Err() == context.Canceled && !rw.wroteHeader:
				status = "canceled"
			}

			httpRequestCounter.WithLabelValues(
				r.Method, endpoint, status,
			).Inc()

			httpRequestDuration.WithLabelValues(
				r.Method, endpoint,
			).Observe(duration)

			if panicValue != nil {
				panic(panicValue)
			}
		}()

		next.ServeHTTP(rw, r)

	})
}

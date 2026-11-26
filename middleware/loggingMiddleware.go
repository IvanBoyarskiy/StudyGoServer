package middleware

import (
	"context"
	"log/slog"
	"net/http"
	"strconv"
	"time"
)

func LoggingMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()

		rw := &responseWriter{
			ResponseWriter: w,
			statusCode:     http.StatusOK,
		}

		defer func() {
			duration := time.Since(start).Seconds()

			endpoint := r.Pattern
			if endpoint == "" {
				endpoint = "unmatched"
			}

			status := strconv.Itoa(rw.statusCode)
			panicValue := recover()

			switch {
			case panicValue == http.ErrAbortHandler:
				status = "aborted"

			case r.Context().Err() == context.Canceled && !rw.wroteHeader:
				status = "canceled"
			}

			slog.Info("HTTP-запрос завершён",
				"request_id", GetRequestID(r.Context()),
				"method", r.Method,
				"route", endpoint,
				"status", status,
				"duration_ms", duration*1000,
			)

			if panicValue != nil {
				panic(panicValue)
			}
		}()

		next.ServeHTTP(rw, r)
	})
}

package middleware

import (
	"StudyGoServer/internal/httpresponse"
	"log/slog"
	"net/http"
	"runtime/debug"
)

type recoveryWriter struct {
	http.ResponseWriter
	wroteHeader bool
}

func (rw *recoveryWriter) WriteHeader(code int) {
	if rw.wroteHeader {
		return
	}
	rw.wroteHeader = true
	rw.ResponseWriter.WriteHeader(code)
}
func (rw *recoveryWriter) Write(b []byte) (int, error) {
	if !rw.wroteHeader {
		rw.WriteHeader(http.StatusOK)
	}

	return rw.ResponseWriter.Write(b)
}

func RecoveryMiddleware(next http.Handler) http.Handler {

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rw := &recoveryWriter{
			ResponseWriter: w,
		}
		defer func() {
			if err := recover(); err != nil {
				stack := debug.Stack()
				reqID := GetRequestID(r.Context())
				slog.Error("Паника в обработчике",
					"request_id", reqID,
					"method", r.Method,
					"path", r.URL.Path,
					"error", err,
					"stack", string(stack),
				)

				if rw.wroteHeader {
					panic(http.ErrAbortHandler)
				}
				httpresponse.WriteError(
					rw,
					http.StatusInternalServerError,
					"internal_error",
					"Внутренняя ошибка сервера",
				)
			}
		}()
		next.ServeHTTP(rw, r)
	})
}

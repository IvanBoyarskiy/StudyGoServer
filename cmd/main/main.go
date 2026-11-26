package main

import (
	appconfig "StudyGoServer/internal/config"
	"StudyGoServer/internal/httpresponse"
	middlewares "StudyGoServer/middleware"
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"

	"syscall"

	"golang.org/x/time/rate"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

var (
	httpRateLimitRejected = prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Name: "studygo_rate_limit_rejected_total",
			Help: "Количество HTTP-запросов, отклонённых Rate Limiter",
		},
		[]string{"limiter"},
	)
)

func init() {
	prometheus.MustRegister(httpRateLimitRejected)
}

func notFoundHandler(w http.ResponseWriter, r *http.Request) {
	httpresponse.WriteError(
		w,
		http.StatusNotFound,
		"not_found",
		"Запрашиваемый ресурс не найден",
	)
}

func methodNotAllowedHandler(allowed string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Allow", allowed)

		httpresponse.WriteError(
			w,
			http.StatusMethodNotAllowed,
			"method_not_allowed",
			"HTTP-метод не поддерживается",
		)
	}
}

func healthHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	w.Write([]byte(`{"status":"UP"}`))
}

func readyHandler(w http.ResponseWriter, r *http.Request) {
	// TODO: Добавить проверку: if !db.Ping() { return 503 }
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	w.Write([]byte(`{"status":"READY"}`))
}

func loginHandler(w http.ResponseWriter, r *http.Request) {

	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	w.Write([]byte("OK"))
}

func mainHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/plain")
	w.WriteHeader(http.StatusOK)
	w.Write([]byte("OK"))
}

func main() {
	LogHandler := slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
		Level: slog.LevelInfo,
	})
	LogLogger := slog.New(LogHandler)
	slog.SetDefault(LogLogger)

	slog.Info("Подписка на сигналы SIGTERM и SIGINT...")
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGTERM, syscall.SIGINT)

	slog.Info("Получение настроек...")
	config, err_get_config := appconfig.Load()
	if err_get_config != nil {
		slog.Error("Ошибка получения настроек!", "error_type", err_get_config)
		os.Exit(1)
	}
	slog.Info("Настройки сервера получены!", "port", config.Server.Port, "host", config.Server.Host)

	slog.Info("Создание лимита токенов...")
	IPlimiter, err_limiter := middlewares.NewLimiter(
		config.IPLimits.Cache,
		rate.Limit(config.IPLimits.Rate),
		config.IPLimits.Burst,
	)
	if err_limiter != nil {
		slog.Error("Ошибка при создании лимита токенов для HTTP-запросов", "error_type", err_limiter)
		os.Exit(1)
	}

	slog.Info("Настройки IP лимитера получены!", "burst", config.IPLimits.Burst, "cache", config.IPLimits.Cache, "rate", config.IPLimits.Rate)

	Authlimiter, err_auth_limiter := middlewares.NewLimiter(
		config.AuthLimits.Cache,
		rate.Limit(config.AuthLimits.Rate),
		config.AuthLimits.Burst,
	)
	if err_auth_limiter != nil {
		slog.Error("Ошибка при создании лимита токенов аутентификации", "error_type", err_auth_limiter)
		os.Exit(1)
	}
	slog.Info("Настройки Auth лимитера получены!", "burst", config.AuthLimits.Burst, "cache", config.AuthLimits.Cache, "rate", config.AuthLimits.Rate)
	slog.Info("Создание метрик отклоненных запросов...")
	onIPReject := func() {
		httpRateLimitRejected.WithLabelValues("ip").Inc()
	}

	onAuthReject := func() {
		httpRateLimitRejected.WithLabelValues("auth").Inc()
	}

	slog.Info("Создание мультиплексора...")
	mux := http.NewServeMux()

	mux.Handle("GET /{$}", IPlimiter.Middleware(http.HandlerFunc(mainHandler), middlewares.IPKey, onIPReject))
	mux.Handle("POST /login", IPlimiter.Middleware(Authlimiter.Middleware(http.HandlerFunc(loginHandler), middlewares.IPKey, onAuthReject), middlewares.IPKey, onIPReject))

	mux.Handle("GET /metrics", promhttp.Handler())
	mux.HandleFunc("GET /healthz", healthHandler)
	mux.HandleFunc("GET /readyz", readyHandler)

	mux.HandleFunc("/{$}", methodNotAllowedHandler("GET, HEAD"))
	mux.HandleFunc("/login", methodNotAllowedHandler("POST"))
	mux.HandleFunc("/metrics", methodNotAllowedHandler("GET, HEAD"))
	mux.HandleFunc("/healthz", methodNotAllowedHandler("GET, HEAD"))
	mux.HandleFunc("/readyz", methodNotAllowedHandler("GET, HEAD"))

	mux.HandleFunc("/", notFoundHandler)

	slog.Info("Создание защищенного мультиплексора...")
	protectedMux := middlewares.RequestIDMiddleware(
		middlewares.SecurityHeadersMiddleware(
			middlewares.LoggingMiddleware(
				middlewares.MetricsMiddleware(
					middlewares.RecoveryMiddleware(mux),
				),
			),
		),
	)

	slog.Info("Создание структуры сервера...")
	server := &http.Server{
		Addr:              config.Server.Host + config.Server.Port,
		Handler:           protectedMux,
		ReadTimeout:       config.Server.ReadTimeout,
		ReadHeaderTimeout: config.Server.ReadHeaderTimeout,
		WriteTimeout:      config.Server.WriteTimeout,
		IdleTimeout:       config.Server.IdleTimeout,
	}
	slog.Info(
		"Настройки HTTP-таймаутов получены",
		"read_timeout", config.Server.ReadTimeout.String(),
		"read_header_timeout", config.Server.ReadHeaderTimeout.String(),
		"write_timeout", config.Server.WriteTimeout.String(),
		"idle_timeout", config.Server.IdleTimeout.String(),
		"shutdown_timeout", config.Server.ShutdownTimeout.String(),
	)

	listener, err := net.Listen("tcp", server.Addr)
	if err != nil {
		slog.Error(
			"Не удалось открыть TCP-порт",
			"addr", server.Addr,
			"error", err,
		)
		return
	}

	serverDone := make(chan error, 1)

	go func() {
		slog.Info("Запуск HTTP-сервера...")
		serverDone <- server.Serve(listener)
	}()

	serverDoneRead := false

	select {
	case sig := <-stop:
		slog.Info(
			"Получен сигнал завершения...",
			"signal", sig.String(),
		)

	case err := <-serverDone:
		serverDoneRead = true

		if !errors.Is(err, http.ErrServerClosed) {
			slog.Error(
				"HTTP-сервер завершился с ошибкой",
				"error", err,
			)
		}
	}

	signal.Stop(stop)

	slog.Info("Завершение работы...")
	ctx, cancel := context.WithTimeout(
		context.Background(),
		config.Server.ShutdownTimeout,
	)
	defer cancel()

	if err := server.Shutdown(ctx); err != nil {
		slog.Error(
			"Graceful Shutdown не завершился в установленный срок",
			"error", err,
		)

		slog.Warn("Принудительное закрытие HTTP-соединений...")

		if closeErr := server.Close(); closeErr != nil {
			slog.Error(
				"Ошибка принудительного закрытия HTTP-сервера",
				"error", closeErr,
			)
		}
	}
	if !serverDoneRead {
		err := <-serverDone

		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			slog.Error(
				"Ошибка завершения HTTP-сервера",
				"error", err,
			)
		}
	}

	slog.Info("Сервер закончил работу.")

}

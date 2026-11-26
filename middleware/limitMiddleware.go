package middleware

import (
	"StudyGoServer/internal/httpresponse"
	"fmt"
	"math"
	"net"
	"net/http"
	"net/netip"
	"sync"

	lru "github.com/hashicorp/golang-lru/v2"
	"golang.org/x/time/rate"
)

type Limiter struct {
	mu    sync.Mutex
	burst int
	rate  rate.Limit
	cache *lru.Cache[string, *rate.Limiter]
}
type KeyFunc func(r *http.Request) (string, error)

func IPKey(r *http.Request) (string, error) {
	ip, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return "", fmt.Errorf("Ошибка разделения IP адреса: %w", err)
	}
	addr, err := netip.ParseAddr(ip)
	if err != nil {
		return "", fmt.Errorf("Ошибка получения IP адреса: %w", err)
	}
	return "ip:" + addr.Unmap().String(), nil

}

func NewLimiter(cache int, r rate.Limit, burst int) (*Limiter, error) {
	if cache <= 0 || r <= 0 || burst <= 0 || math.IsNaN(float64(r)) || math.IsInf(float64(r), 0) {
		return nil, fmt.Errorf(
			"некорректные параметры Rate Limiter: cache=%d, rate=%v, burst=%d",
			cache, r, burst,
		)
	}

	cache_var, err := lru.New[string, *rate.Limiter](cache)
	if err != nil {
		return nil, err
	}
	return &Limiter{
		cache: cache_var,
		rate:  r,
		burst: burst,
	}, nil
}

func (l *Limiter) getLimiter(key string) *rate.Limiter {
	l.mu.Lock()
	defer l.mu.Unlock()
	if limiter, ok := l.cache.Get(key); ok {
		return limiter
	}

	limiter := rate.NewLimiter(l.rate, l.burst)
	l.cache.Add(key, limiter)
	return limiter
}

func (l *Limiter) Middleware(next http.Handler, getKey KeyFunc, onReject func()) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key, err := getKey(r)
		if err != nil {
			httpresponse.WriteError(
				w,
				http.StatusBadRequest,
				"invalid_client_identifier",
				"Не удалось определить идентификатор клиента",
			)
			return
		}

		if key == "" {
			httpresponse.WriteError(
				w,
				http.StatusBadRequest,
				"invalid_client_identifier",
				"Идентификатор клиента не может быть пустым",
			)
			return
		}
		limiter := l.getLimiter(key)
		if !limiter.Allow() {

			if onReject != nil {
				onReject()
			}

			retryAfter := math.Max(1, math.Ceil((1-limiter.Tokens())/float64(l.rate)))
			w.Header().Set("Retry-After", fmt.Sprintf("%.0f", retryAfter))
			w.Header().Set("X-RateLimit-Limit", fmt.Sprintf("%d", l.burst))
			w.Header().Set("X-RateLimit-Remaining", "0")
			httpresponse.WriteError(
				w,
				http.StatusTooManyRequests,
				"rate_limit_exceeded",
				"Превышен лимит запросов",
			)
			return
		}

		remaining := int(limiter.Tokens())
		if remaining < 0 {
			remaining = 0
		}
		w.Header().Set("X-RateLimit-Limit", fmt.Sprintf("%d", l.burst))
		w.Header().Set("X-RateLimit-Remaining", fmt.Sprintf("%d", remaining))

		next.ServeHTTP(w, r)

	})
}

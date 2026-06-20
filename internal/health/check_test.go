package health

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"cicd/internal/config"
)

func TestCheck_HTTP_Success(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(200)
	}))
	defer server.Close()

	cfg := config.HealthConfig{
		Type:     "http",
		URL:      server.URL,
		Interval: config.Duration(100 * time.Millisecond),
		Timeout:  config.Duration(5 * time.Second),
	}

	err := Check(context.Background(), cfg)
	if err != nil {
		t.Fatalf("expected success, got %v", err)
	}
}

func TestCheck_HTTP_Failure(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(500)
	}))
	defer server.Close()

	cfg := config.HealthConfig{
		Type:     "http",
		URL:      server.URL,
		Interval: config.Duration(50 * time.Millisecond),
		Timeout:  config.Duration(300 * time.Millisecond),
	}

	err := Check(context.Background(), cfg)
	if err == nil {
		t.Fatal("expected error for 500 status, got nil")
	}
}

func TestCheck_TCP_Success(t *testing.T) {
	// 用 httptest server 的地址做 TCP 检查
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer server.Close()

	cfg := config.HealthConfig{
		Type:     "tcp",
		URL:      server.Listener.Addr().String(),
		Interval: config.Duration(100 * time.Millisecond),
		Timeout:  config.Duration(3 * time.Second),
	}

	err := Check(context.Background(), cfg)
	if err != nil {
		t.Fatalf("expected success, got %v", err)
	}
}

func TestCheck_TCP_Failure(t *testing.T) {
	cfg := config.HealthConfig{
		Type:     "tcp",
		URL:      "127.0.0.1:1", // 不会被占用的端口
		Interval: config.Duration(50 * time.Millisecond),
		Timeout:  config.Duration(200 * time.Millisecond),
	}

	err := Check(context.Background(), cfg)
	if err == nil {
		t.Fatal("expected error for unreachable tcp, got nil")
	}
}

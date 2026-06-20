package health

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"time"

	"cicd/internal/config"
)

// Check 执行健康检查
func Check(ctx context.Context, cfg config.HealthConfig) error {
	checkType := cfg.Type
	if checkType == "" {
		checkType = "http"
	}

	// 默认值（config.Duration → time.Duration）
	interval := time.Duration(cfg.Interval)
	if interval == 0 {
		interval = 2 * time.Second
	}
	timeout := time.Duration(cfg.Timeout)
	if timeout == 0 {
		timeout = 30 * time.Second
	}

	// initial delay
	if cfg.InitialDelay > 0 {
		select {
		case <-time.After(time.Duration(cfg.InitialDelay)):
		case <-ctx.Done():
			return ctx.Err()
		}
	}

	deadline := time.Now().Add(timeout)
	retries := cfg.Retries
	attempt := 0

	for {
		attempt++
		if time.Now().After(deadline) {
			return fmt.Errorf("health check timeout after %s (%d attempts)", timeout, attempt-1)
		}
		if retries > 0 && attempt > retries {
			return fmt.Errorf("health check failed after %d retries", retries)
		}

		var err error
		if checkType == "tcp" {
			err = checkTCP(cfg.URL)
		} else {
			err = checkHTTP(cfg.URL)
		}

		if err == nil {
			return nil // 成功
		}

		// 等待下次重试
		select {
		case <-time.After(interval):
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

func checkHTTP(url string) error {
	client := &http.Client{Timeout: 5 * time.Second}
	resp, err := client.Get(url)
	if err != nil {
		return fmt.Errorf("http get: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 200 && resp.StatusCode < 400 {
		return nil
	}
	return fmt.Errorf("http status %d", resp.StatusCode)
}

func checkTCP(addr string) error {
	conn, err := net.DialTimeout("tcp", addr, 5*time.Second)
	if err != nil {
		return fmt.Errorf("tcp dial: %w", err)
	}
	conn.Close()
	return nil
}

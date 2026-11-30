package middleware

import (
	"testing"
	"time"
)

func TestLoginLimitAndTrustedPeer(t *testing.T) {
	limiter := NewLimiter("127.0.0.1")
	now := time.Now()
	for i := 0; i < 5; i++ {
		if !limiter.Allow("127.0.0.1:1234", "192.0.2.1", now) {
			t.Fatal("five attempts should be allowed")
		}
	}
	if limiter.Allow("127.0.0.1:2222", "192.0.2.1", now) {
		t.Fatal("port change bypassed limiter")
	}
	if !limiter.Allow("127.0.0.1:2222", "192.0.2.2", now) {
		t.Fatal("trusted separate client blocked")
	}
	if !limiter.Allow("127.0.0.1:2222", "192.0.2.1", now.Add(time.Minute)) {
		t.Fatal("window did not expire")
	}
	for i := 0; i < 5; i++ {
		if !limiter.Allow("198.51.100.1:9876", "192.0.2.4", now) {
			t.Fatal("non-proxy client blocked")
		}
	}
	if limiter.Allow("198.51.100.1:9876", "192.0.2.5", now) {
		t.Fatal("untrusted X-Real-IP bypassed limiter")
	}
}

package config

import (
	"testing"
	"time"
)

func TestMetaConfigurationIsOptionalForWebIntake(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://fixture/tuntashq_test")
	t.Setenv("HOST", "127.0.0.1")
	t.Setenv("PORT", "3000")
	t.Setenv("PORTAL_ORIGIN", "http://localhost:5173")
	t.Setenv("NODE_ENV", "development")
	t.Setenv("TRUSTED_PROXY_IP", "")
	t.Setenv("META_APP_SECRET", "")
	t.Setenv("META_VERIFY_TOKEN", "")
	t.Setenv("META_PHONE_NUMBER_ID", "")
	t.Setenv("META_ACCESS_TOKEN", "")
	t.Setenv("META_GRAPH_VERSION", "")
	t.Setenv("META_MAX_FUTURE_SKEW_SECONDS", "")

	cfg, err := Load()
	if err != nil || cfg.Meta.SenderID != "" || cfg.MetaWarning != "" {
		t.Fatal("a web-only configuration should load without a Meta warning")
	}

	t.Setenv("META_PHONE_NUMBER_ID", "1234")
	cfg, err = Load()
	if err != nil || cfg.Meta.SenderID != "" || cfg.MetaWarning == "" {
		t.Fatal("an incomplete configuration should only disable Meta")
	}

	t.Setenv("META_APP_SECRET", "test-secret")
	t.Setenv("META_VERIFY_TOKEN", "test-verification")
	t.Setenv("META_ACCESS_TOKEN", "test-token")
	t.Setenv("META_GRAPH_VERSION", "v23.0")
	cfg, err = Load()
	if err != nil || cfg.Meta.SenderID != "1234" || cfg.Meta.Skew != time.Minute || cfg.MetaWarning != "" {
		t.Fatal("a complete configuration should enable Meta")
	}
}

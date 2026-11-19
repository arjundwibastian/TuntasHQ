package config

import (
	"strings"
	"testing"
)

func TestDefaultsAndInvalidConfigurationDoesNotExposeSecrets(t *testing.T) {
	e := Env{"DATABASE_URL": "postgres://synthetic@localhost/tuntashq_test", "META_APP_SECRET": "synthetic-app-secret", "META_VERIFY_TOKEN": "synthetic-verify-token", "META_PHONE_NUMBER_ID": "123", "META_ACCESS_TOKEN": "synthetic-access", "META_GRAPH_VERSION": "v25.0"}
	c, err := Load(e)
	if err != nil || c.Port != 3000 || c.PortalOrigin != "http://localhost:5173" || c.MaxFutureSkew != 60 {
		t.Fatalf("config defaults: %v", err)
	}
	for key, value := range map[string]string{"PORT": "0", "PORTAL_ORIGIN": "http://localhost:5173/", "NODE_ENV": "unknown", "META_MAX_FUTURE_SKEW_SECONDS": "121", "META_PHONE_NUMBER_ID": "synthetic-secret-invalid"} {
		t.Run(key, func(t *testing.T) {
			copy := Env{}
			for k, v := range e {
				copy[k] = v
			}
			copy[key] = value
			if _, err := Load(copy); err == nil || strings.Contains(err.Error(), value) {
				t.Fatal("invalid config accepted or value leaked")
			}
		})
	}
	e["NODE_ENV"] = "production"
	if _, err = Load(e); err == nil {
		t.Fatal("production accepted HTTP origin")
	}
}

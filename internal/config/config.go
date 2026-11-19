package config

import (
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"

	"github.com/joho/godotenv"

	"tuntashq/internal/validate"
)

type Env map[string]string

func ReadEnv(path string) (Env, error) {
	values := Env{}
	for _, entry := range os.Environ() {
		key, value, _ := strings.Cut(entry, "=")
		values[key] = value
	}
	file, err := godotenv.Read(path)
	if err != nil && !os.IsNotExist(err) {
		return nil, fmt.Errorf("invalid environment file")
	}
	for key, value := range file {
		if _, exists := values[key]; !exists {
			values[key] = value
		}
	}
	return values, nil
}
func (e Env) value(key, def string) string {
	if value, exists := e[key]; exists {
		return value
	}
	return def
}

type Config struct {
	DatabaseURL, Environment, Host, PortalOrigin, LogLevel           string
	Port                                                             int
	AppSecret, VerifyToken, PhoneNumberID, AccessToken, GraphVersion string
	MaxFutureSkew                                                    int
}

func DatabaseURL(e Env) (string, error) {
	value := e["DATABASE_URL"]
	u, err := url.Parse(value)
	if err != nil || u.Host == "" || (u.Scheme != "postgres" && u.Scheme != "postgresql") {
		return "", fmt.Errorf("invalid configuration: DATABASE_URL")
	}
	return value, nil
}
func Load(e Env) (Config, error) {
	c := Config{Environment: e.value("NODE_ENV", "development"), Host: e.value("HOST", "127.0.0.1"), PortalOrigin: e.value("PORTAL_ORIGIN", "http://localhost:5173"), LogLevel: e.value("LOG_LEVEL", "info"), AppSecret: e["META_APP_SECRET"], VerifyToken: e["META_VERIFY_TOKEN"], PhoneNumberID: e["META_PHONE_NUMBER_ID"], AccessToken: e["META_ACCESS_TOKEN"], GraphVersion: e["META_GRAPH_VERSION"]}
	var err error
	c.DatabaseURL, err = DatabaseURL(e)
	if err != nil {
		return c, err
	}
	c.Port, err = validate.Integer(e.value("PORT", "3000"), 1, 65535)
	if err != nil || c.Port < 1 || c.Port > 65535 {
		return c, fmt.Errorf("invalid configuration: PORT")
	}
	c.MaxFutureSkew, err = validate.Integer(e.value("META_MAX_FUTURE_SKEW_SECONDS", "60"), 0, 120)
	if err != nil || c.MaxFutureSkew < 0 || c.MaxFutureSkew > 120 {
		return c, fmt.Errorf("invalid configuration: META_MAX_FUTURE_SKEW_SECONDS")
	}
	if c.Environment != "development" && c.Environment != "test" && c.Environment != "production" {
		return c, fmt.Errorf("invalid configuration: NODE_ENV")
	}
	if c.Host == "" {
		return c, fmt.Errorf("invalid configuration: HOST")
	}
	if !regexp.MustCompile(`^(silent|error|warn|info|debug)$`).MatchString(c.LogLevel) {
		return c, fmt.Errorf("invalid configuration: LOG_LEVEL")
	}
	origin, err := url.Parse(c.PortalOrigin)
	if err != nil || origin.Host == "" || (origin.Scheme != "http" && origin.Scheme != "https") || origin.User != nil || origin.RawQuery != "" || origin.Fragment != "" || origin.Path != "" {
		return c, fmt.Errorf("invalid configuration: PORTAL_ORIGIN")
	}
	if c.Environment == "production" && origin.Scheme != "https" {
		return c, fmt.Errorf("invalid configuration: PORTAL_ORIGIN must use HTTPS in production")
	}
	if origin.String() != c.PortalOrigin || origin.Host != strings.ToLower(origin.Host) || origin.ForceQuery {
		return c, fmt.Errorf("invalid configuration: PORTAL_ORIGIN")
	}
	if port := origin.Port(); port != "" {
		number, err := strconv.Atoi(port)
		if err != nil || strconv.Itoa(number) != port || (origin.Scheme == "http" && number == 80) || (origin.Scheme == "https" && number == 443) {
			return c, fmt.Errorf("invalid configuration: PORTAL_ORIGIN")
		}
	}
	if validate.Length(c.AppSecret) < 16 {
		return c, fmt.Errorf("invalid configuration: META_APP_SECRET")
	}
	if validate.Length(c.VerifyToken) < 16 {
		return c, fmt.Errorf("invalid configuration: META_VERIFY_TOKEN")
	}
	if !regexp.MustCompile(`^\d+$`).MatchString(c.PhoneNumberID) {
		return c, fmt.Errorf("invalid configuration: META_PHONE_NUMBER_ID")
	}
	if c.AccessToken == "" {
		return c, fmt.Errorf("invalid configuration: META_ACCESS_TOKEN")
	}
	if !regexp.MustCompile(`^v\d+\.0$`).MatchString(c.GraphVersion) {
		return c, fmt.Errorf("invalid configuration: META_GRAPH_VERSION")
	}
	return c, nil
}
func (c Config) Address() string { return net.JoinHostPort(c.Host, strconv.Itoa(c.Port)) }
func Logger(level string) *slog.Logger {
	var target io.Writer = os.Stdout
	var severity slog.Level
	switch level {
	case "silent":
		target = io.Discard
	case "error":
		severity = slog.LevelError
	case "warn":
		severity = slog.LevelWarn
	case "debug":
		severity = slog.LevelDebug
	default:
		severity = slog.LevelInfo
	}
	sensitive := regexp.MustCompile(`(?i)password|token|authorization|secret|credential`)
	return slog.New(slog.NewJSONHandler(target, &slog.HandlerOptions{Level: severity, ReplaceAttr: func(_ []string, a slog.Attr) slog.Attr {
		if sensitive.MatchString(a.Key) {
			return slog.String(a.Key, "[REDACTED]")
		}
		return a
	}}))
}

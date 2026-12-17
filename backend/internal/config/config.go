package config

import (
	"errors"
	"net"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"time"

	"github.com/joho/godotenv"
)

type Meta struct {
	AppSecret, VerifyToken, SenderID, AccessToken, Version string
	Skew                                                   time.Duration
}
type Config struct {
	DatabaseURL, Address, Origin, TrustedProxy string
	Secure                                     bool
	Meta                                       Meta
	MetaWarning                                string
}

func Env() error {
	if err := godotenv.Load(); err != nil && !errors.Is(err, os.ErrNotExist) {
		return errors.New("cannot read local environment file")
	}
	return nil
}
func value(name, defaultValue string) string {
	if s := os.Getenv(name); s != "" {
		return s
	}
	return defaultValue
}
func Load() (Config, error) {
	if err := Env(); err != nil {
		return Config{}, err
	}
	c := Config{DatabaseURL: os.Getenv("DATABASE_URL"), Address: net.JoinHostPort(value("HOST", "127.0.0.1"), value("PORT", "3000")), Origin: value("PORTAL_ORIGIN", "http://localhost:5173"), Secure: os.Getenv("NODE_ENV") == "production"}
	if c.DatabaseURL == "" {
		return c, errors.New("DATABASE_URL is required")
	}
	c.TrustedProxy = os.Getenv("TRUSTED_PROXY_IP")
	if c.TrustedProxy != "" && net.ParseIP(c.TrustedProxy) == nil {
		return c, errors.New("invalid TRUSTED_PROXY_IP")
	}
	port, err := strconv.Atoi(value("PORT", "3000"))
	if err != nil || port < 1 || port > 65535 {
		return c, errors.New("invalid PORT")
	}
	origin, err := url.Parse(c.Origin)
	if err != nil || origin.Host == "" || origin.User != nil || c.Origin != origin.Scheme+"://"+origin.Host || (origin.Scheme != "https" && (origin.Scheme != "http" || c.Secure)) {
		return c, errors.New("PORTAL_ORIGIN must be an exact origin, using HTTPS in production")
	}
	c.Meta, c.MetaWarning = loadMeta()
	return c, nil
}

func loadMeta() (Meta, string) {
	m := Meta{
		AppSecret:   os.Getenv("META_APP_SECRET"),
		VerifyToken: os.Getenv("META_VERIFY_TOKEN"),
		SenderID:    os.Getenv("META_PHONE_NUMBER_ID"),
		AccessToken: os.Getenv("META_ACCESS_TOKEN"),
		Version:     os.Getenv("META_GRAPH_VERSION"),
	}
	if m == (Meta{}) {
		return m, ""
	}
	if m.AppSecret == "" || m.VerifyToken == "" || m.AccessToken == "" ||
		!regexp.MustCompile("^[0-9]+$").MatchString(m.SenderID) ||
		!regexp.MustCompile("^v[0-9]+[.][0-9]+$").MatchString(m.Version) {
		return Meta{}, "Meta requires an app secret, verification token, test sender ID, access token and Graph API version"
	}
	skew, err := strconv.Atoi(value("META_MAX_FUTURE_SKEW_SECONDS", "60"))
	if err != nil || skew < 0 || skew > 120 {
		return Meta{}, "invalid META_MAX_FUTURE_SKEW_SECONDS"
	}
	m.Skew = time.Duration(skew) * time.Second
	return m, ""
}

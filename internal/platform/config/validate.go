package config

import (
	"errors"
	"fmt"
	"net"
	"net/netip"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Ogni errore riporta le variabili coinvolte, senza ripetere i valori ricevuti:
// anche un errore di sintassi di una connessione può contenere credenziali.
type problems []error

func (p *problems) check(ok bool, names, key string) {
	if !ok {
		*p = append(*p, fmt.Errorf("%s: %w", names, invalid(key)))
	}
}

func (c Config) validate() error {
	var p problems
	p.check(validAddress(c.HTTPAddr, false), "REGIA_HTTP_ADDR", "address")
	p.check(c.Pprof == "" || validAddress(c.Pprof, true), "REGIA_PPROF", "loopback")
	p.check(c.LogFormat == "text" || c.LogFormat == "json", "REGIA_LOG_FORMAT", "log")
	p.check(c.SessionTTL > 0, "REGIA_SESSION_TTL", "positive")
	p.check(httpURL(c.SourceURL) != nil, "REGIA_SOURCE_URL", "url")
	p.check(c.Collab.BaseURL == "" || httpURL(c.Collab.BaseURL) != nil, "REGIA_BASE_URL", "url")
	p.check(c.PGTest.NoFsync == "0" || c.PGTest.NoFsync == "1", "REGIA_PG_TEST_NOFSYNC", "binary")
	p.check(c.Backup.Keep >= 0, "REGIA_BACKUP_KEEP", "non_negative")
	p.check(c.Backup.Passphrase == "" || len(c.Backup.Passphrase) >= MinPassphrase, "REGIA_BACKUP_PASSPHRASE", "passphrase")
	p.check((c.DatabaseURL == "") == (c.AppDatabaseURL == ""), "DATABASE_URL + REGIA_APP_DATABASE_URL", "pair")
	for _, dsn := range []struct{ name, value string }{{"DATABASE_URL", c.DatabaseURL}, {"REGIA_APP_DATABASE_URL", c.AppDatabaseURL}} {
		if dsn.value != "" {
			_, err := pgxpool.ParseConfig(dsn.value)
			p.check(err == nil, dsn.name, "dsn")
		}
	}
	return errors.Join(errors.Join(p...), c.validateTelemetry(), c.Database.validate(), c.Collab.validate(), c.OIDC.validate(), c.validateIntegrations())
}

func (c Collab) validate() error {
	var p problems
	p.check(c.MaxUploadMB >= 1 && c.MaxUploadMB <= 4096, "REGIA_MAX_UPLOAD_MB", "size")
	p.check(c.SMTPPort >= 1 && c.SMTPPort <= 65535, "REGIA_SMTP_PORT", "port")
	p.check(c.MailInterval == 0 || c.MailInterval >= 10*time.Second, "REGIA_MAIL_INTERVAL", "interval")
	p.check((c.SMTPHost == "") == (c.SMTPFrom == ""), "REGIA_SMTP_HOST + REGIA_SMTP_FROM", "pair")
	p.check(c.SMTPPassword == "" || c.SMTPUser != "", "REGIA_SMTP_PASSWORD + REGIA_SMTP_USER", "user")
	return errors.Join(p...)
}

func (o OIDC) validate() error {
	var p problems
	if !o.Enabled() {
		p.check(!o.Only && o.ClientID == "" && o.ClientSecret == "" && o.RedirectURL == "", "REGIA_OIDC_ONLY / REGIA_OIDC_CLIENT_ID / REGIA_OIDC_CLIENT_SECRET / REGIA_OIDC_REDIRECT_URL", "issuer")
	} else {
		p.check(httpURL(o.Issuer) != nil, "REGIA_OIDC_ISSUER", "url")
		p.check(o.ClientID != "", "REGIA_OIDC_CLIENT_ID", "required")
		p.check(httpURL(o.RedirectURL) != nil, "REGIA_OIDC_REDIRECT_URL", "url")
		p.check(slices.Contains(o.Scopes, "openid"), "REGIA_OIDC_SCOPES", "openid")
	}
	return errors.Join(p...)
}

func (c Config) validateIntegrations() error {
	var p problems
	if c.OCRURL != "" || c.OCRTenant != "" || c.OCRDir != "" {
		u := httpURL(c.OCRURL)
		p.check(u != nil && u.Scheme == "https" && u.Path == "" && u.RawQuery == "" && u.Fragment == "", "REGIA_OCR_URL", "origin")
		p.check(c.OCRTenant != "", "REGIA_OCR_TENANT", "required")
		p.check(c.OCRDir != "", "REGIA_OCR_DIR", "required")
	}
	if proxy := strings.TrimSpace(c.Connectors.Proxy); proxy != "" {
		// Anche il connettore ammette la forma host:porta per un proxy HTTP.
		if !strings.Contains(proxy, "://") {
			proxy = "http://" + proxy
		}
		u, err := url.Parse(proxy)
		p.check(err == nil && validHTTP(u) && (u.Path == "" || u.Path == "/") && u.RawQuery == "" && u.Fragment == "", "REGIA_CONNECTOR_PROXY", "proxy")
	}
	return errors.Join(p...)
}

func validAddress(addr string, loopback bool) bool {
	h, port, err := net.SplitHostPort(addr)
	return err == nil && validPort(port) && !strings.ContainsAny(h, " /\t\n") && (!loopback || net.ParseIP(h).IsLoopback())
}

func validPort(s string) bool {
	n, err := strconv.ParseUint(s, 10, 16)
	return err == nil && n > 0
}

func validHTTP(u *url.URL) bool {
	return (u.Scheme == "https" || u.Scheme == "http") && u.Hostname() != "" && !strings.HasSuffix(u.Host, ":") && (u.Port() == "" || validPort(u.Port()))
}

func httpURL(raw string) *url.URL {
	u, err := url.Parse(raw)
	if err != nil || !validHTTP(u) || u.User != nil {
		return nil
	}
	return u
}

func (c Config) validateTelemetry() error {
	var p problems
	if c.MetricsAddr != "" {
		addr, err := netip.ParseAddrPort(c.MetricsAddr)
		p.check(err == nil && addr.Addr() == netip.MustParseAddr("127.0.0.1") && addr.Port() > 0, "REGIA_METRICS_ADDR", "loopback")
	}
	for _, endpoint := range []struct{ name, raw string }{
		{"OTEL_EXPORTER_OTLP_ENDPOINT", c.OTLPEndpoint},
		{"OTEL_EXPORTER_OTLP_TRACES_ENDPOINT", c.OTLPTracesEndpoint},
	} {
		if endpoint.raw != "" {
			u, err := url.Parse(endpoint.raw)
			p.check(err == nil && validHTTP(u) && u.User == nil && u.RawQuery == "" && u.Fragment == "", endpoint.name, "url")
		}
	}
	return errors.Join(p...)
}

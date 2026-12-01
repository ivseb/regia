package main

import (
	"fmt"
	"log/slog"

	"regia/internal/modules/devsecops/connectors/outbound"
	sonarconn "regia/internal/modules/devsecops/connectors/sonar"
	"regia/internal/platform/config"
	"regia/internal/platform/db"
	"regia/internal/platform/secretbox"
)

// devsecopsSonar crea il connettore SonarQube (sola lettura) di DevSecOps. Il job periodico lo
// avvia serve.go. Il proxy in uscita è quello esplicito dell'operatore (REGIA_CONNECTOR_PROXY),
// mai HTTP_PROXY o HTTPS_PROXY.
func devsecopsSonar(d *db.DB, box *secretbox.Box, cfg config.Config, log *slog.Logger) (*sonarconn.Service, error) {
	proxy, err := outbound.ParseProxy(config.ConnectorProxy())
	if err != nil {
		return nil, fmt.Errorf("REGIA_CONNECTOR_PROXY: %w", err)
	}
	return sonarconn.New(sonarconn.Options{DB: d, Box: box, Dev: cfg.Dev, AllowPrivate: config.ConnectorAllowPrivate(), Proxy: proxy, Log: log}), nil
}

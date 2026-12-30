package main

import (
	"fmt"
	"time"

	"regia/internal/modules/devsecops/connectors/github/ghapi"
	"regia/internal/modules/devsecops/connectors/outbound"
	"regia/internal/platform/config"
	"regia/internal/platform/secretbox"
	"regia/internal/platform/webpush"
)

// browserPush crea il client che consegna gli avvisi ai servizi dei browser: solo indirizzi pubblici, e attraverso il proxy
// dell'operatore se c'è. La chiave nasce da quella applicativa, che è già nel backup della cartella dati.
func browserPush(cfg config.Config, box *secretbox.Box) (*webpush.Client, error) {
	proxy, err := outbound.ParseProxy(cfg.Connectors.Proxy)
	if err != nil {
		return nil, fmt.Errorf("REGIA_CONNECTOR_PROXY: %w", err)
	}
	base, err := ghapi.NewHTTPClient(ghapi.Public, "", 10*time.Second)
	if err != nil {
		return nil, err
	}
	client, err := outbound.Via(base, ghapi.Public, proxy, nil)
	if err != nil {
		return nil, err
	}
	return webpush.New(box.MAC(webpush.KeyPurpose, nil), cfg.Collab.BaseURL, client)
}

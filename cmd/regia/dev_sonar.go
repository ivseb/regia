//go:build devtools

package main

import (
	"context"
	"flag"
	"fmt"
	"net/http"
	"time"

	"regia/internal/devtools/fakesonar"
)

// cmdDevSonar avvia un finto SonarQube con dati inventati (regia dev fake-sonar), per provare il
// connettore DevSecOps senza un server vero.
func cmdDevSonar(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("dev fake-sonar", flag.ContinueOnError)
	addr := fs.String("addr", "127.0.0.1:8192", "indirizzo di ascolto")
	token := fs.String("token", "squ_finto_sviluppo", "token utente accettato")
	org := fs.String("organization", "", "chiave dell'organizzazione obbligatoria nell'elenco dei progetti, come su SonarQube Cloud")
	basic := fs.Bool("basic", false, "si comporta come SonarQube 9.x: il token entra solo come utente di Basic")
	regiaDemo := fs.Bool("regia-demo", false, "progetti con le chiavi dei servizi del tenant «demo» di Regia")
	if err := fs.Parse(args); err != nil {
		return err
	}
	s := fakesonar.New()
	s.AddToken(*token)
	s.Organization, s.BasicOnly = *org, *basic
	projects := "acme_catalogo-prodotti, acme_ordini-web, acme_strumenti-interni"
	if *regiaDemo {
		fakesonar.DemoRegia(s, time.Now())
		projects = "pagamenti-gateway, clienti-api, clienti-worker, area-clienti-web, app-mobile-bff, dwh-etl"
	} else {
		fakesonar.Demo(s, time.Now())
	}
	orgLine := "nessuna (SonarQube Server)"
	if *org != "" {
		orgLine = *org + " (obbligatoria nell'elenco dei progetti)"
	}
	fmt.Printf(`Finto SonarQube in ascolto su http://%s (dati inventati).

Per provarlo in Regia (serve --dev: la protezione SSRF accetta http e localhost):
  Indirizzo        http://%s
  Token            %s
  Organizzazione   %s
  Progetti         %s

Ctrl+C per fermarlo.
`, *addr, *addr, *token, orgLine, projects)
	srv := &http.Server{Addr: *addr, Handler: s.Handler(), ReadHeaderTimeout: 5 * time.Second}
	errCh := make(chan error, 1)
	go func() { errCh <- srv.ListenAndServe() }()
	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
		sctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return srv.Shutdown(sctx)
	}
}

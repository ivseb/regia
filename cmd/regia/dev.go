//go:build devtools

package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"regia/internal/devtools/fakegithub"
)

// cmdDev raccoglie gli strumenti di sviluppo (non compaiono nell'uso):
//
//	regia dev fake-github   un finto GitHub con dati di esempio, per provare il
//	                          connettore DevSecOps senza un GitHub vero
//	regia dev fake-servicenow un finto ServiceNow (incidenti, change, CMDB) con dati inventati
//	regia dev fake-alm        un finto ALM/Quality Center (test set, esecuzioni, difetti) con dati inventati
//	regia dev fake-sonar      un finto SonarQube (progetti, quality gate, metriche) con dati inventati
//	regia dev chiavi-precedenti gli elementi di alcuni tipi come nati prima della numerazione per tipo
func cmdDev(ctx context.Context, args []string) error {
	if len(args) > 0 {
		switch args[0] {
		case "demo":
			return cmdDevDemo(ctx, args[1:])
		case "fake-gitlab": // un finto GitLab: dev_gitlab.go
			return cmdDevGitLab(ctx, args[1:])
		case "fake-alm": // un finto ALM/Quality Center: dev_alm.go
			return cmdDevALM(ctx, args[1:])
		case "fake-sonar": // un finto SonarQube: dev_sonar.go
			return cmdDevSonar(ctx, args[1:])
		case "fake-servicenow": // un finto ServiceNow: dev_servicenow.go
			return cmdDevServiceNow(ctx, args[1:])
		case "chiavi-precedenti": // chiavi di prima della numerazione per tipo: dev_keys.go
			return cmdDevPreviousKeys(ctx, args[1:])
		case "scenari": // gli scenari DevSecOps d'esempio: dev_scenarios.go
			return cmdDevScenarios(ctx, args[1:])
		case "fake-github":
			return cmdDevGitHub(ctx, args[1:])
		}
	}
	return errors.New("uso: regia dev demo\n" +
		"     regia dev fake-github [--addr 127.0.0.1:8122] [--enterprise] [--write] [--key chiave.pem]\n" +
		"     regia dev fake-gitlab [--addr 127.0.0.1:8174] [--token glpat-…]\n" +
		"     regia dev fake-servicenow [--addr 127.0.0.1:8190] [--user …] [--password …] [--regia-demo]\n" +
		"     regia dev fake-alm [--addr 127.0.0.1:8191] [--legacy] [--client-id …] [--client-secret …] [--regia-demo]\n" +
		"     regia dev fake-sonar [--addr 127.0.0.1:8192] [--token …] [--organization …] [--basic] [--regia-demo]\n" +
		"     regia dev chiavi-precedenti [--data cartella] [--slug demo] [--types work_package,impact]\n" +
		"     regia dev scenari [--data cartella] [--slug esempio]")
}

// cmdDevGitHub avvia il finto GitHub; args sono gli argomenti dopo «fake-github».
func cmdDevGitHub(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("dev fake-github", flag.ContinueOnError)
	addr := fs.String("addr", "127.0.0.1:8122", "indirizzo di ascolto")
	enterprise := fs.Bool("enterprise", false, "si comporta come GitHub Enterprise Server (API sotto /api/v3)")
	keyOut := fs.String("key", "fake-github-app.pem", "dove scrivere la chiave privata della finta GitHub App")
	token := fs.String("token", "ghp_finto_sviluppo", "token personale accettato")
	write := fs.Bool("write", false, "la finta GitHub App ha anche i permessi facoltativi in scrittura (adozione guidata: pull request)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	s := fakegithub.New()
	s.PATs[*token] = true
	if *enterprise {
		s.BasePath = "/api/v3"
		s.Enterprise = "3.15.0"
	}
	fakegithub.Demo(s, time.Now())
	if *write {
		s.GrantWrite()
	}
	if err := os.MkdirAll(filepath.Dir(*keyOut), 0o700); err != nil {
		return err
	}
	if err := os.WriteFile(*keyOut, []byte(s.PrivateKeyPEM()), 0o600); err != nil {
		return err
	}
	base := "http://" + *addr + s.BasePath
	fmt.Printf(`Finto GitHub in ascolto su http://%s (dati inventati, organizzazione "esempio").

Per provarlo in Regia (serve --dev: la protezione SSRF accetta http e localhost):
  URL base        %s
  Organizzazione  esempio
  GitHub App      App ID %s, installation ID %s, chiave privata in %s
  oppure token    %s
  Repository GitOps  esempio/negozio-gitops (profilo "Template GitHub Actions + GitOps (Argo CD)")

Ctrl+C per fermarlo.
`, *addr, base, s.AppID, s.InstallationID, *keyOut, *token)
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

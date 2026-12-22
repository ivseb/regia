package vulns

import (
	"net/url"
	"strings"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/contract"
	"regia/internal/modules/devsecops/core"
	"regia/internal/modules/requirements"
)

// Ingestor: ogni metodo è idempotente (lo stesso oggetto ricevuto due volte non crea
// duplicati) e lavora nella transazione del tenant. I servizi si creano al primo dato,
// gli ambienti al primo utilizzo, i change al primo rilascio che li cita.

// SvcRef è un servizio risolto: id e applicazione associata (se c'è).
type SvcRef struct {
	ID    string
	AppID string
	Name  string
}

// CleanURL accetta solo link http(s) con host, al massimo 2000 byte; altrimenti dà la stringa
// vuota, perché il valore viene mostrato come collegamento.
func CleanURL(s string) string {
	s = core.Clip(s, 2000)
	if s == "" {
		return ""
	}
	u, err := url.Parse(s)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return "" // solo link http(s): l'interfaccia li mostra come collegamenti
	}
	return s
}

// ---------------------------------------------------------------------------
// Esiti dei controlli

var (
	modes = map[string]bool{"off": true, "warn": true, "block": true}
	// Outcomes porta i sinonimi degli esiti dei controlli (pass, success, error…) a quelli del
	// contratto: passed, failed, skipped, not_run.
	Outcomes = map[string]string{"passed": "passed", "pass": "passed", "success": "passed", "ok": "passed",
		"failed": "failed", "fail": "failed", "failure": "failed", "error": "failed",
		"skipped": "skipped", "skip": "skipped", "not_run": "not_run", "neutral": "not_run", "cancelled": "not_run"}
)

// NormChecks pulisce gli esiti: nomi in minuscolo, modalità e esiti nei valori del contratto.
func NormChecks(in []contract.CheckResult) ([]contract.CheckResult, error) {
	if len(in) > 200 {
		return nil, engine.InvalidCode("validation.devsecops.checks_too_many", "checks", "al massimo 200 controlli")
	}
	out := make([]contract.CheckResult, 0, len(in))
	for i, c := range in {
		c.Name = strings.ToLower(core.Clip(c.Name, 80))
		if c.Name == "" {
			// I parametri di traduzione sono una mappa per costruzione di engine.InvalidParams.
			return nil, engine.InvalidParams("validation.devsecops.check_unnamed", "checks", map[string]any{"row": i + 1}, "controllo %d senza nome", i+1)
		}
		c.Mode = strings.ToLower(strings.TrimSpace(c.Mode))
		if c.Mode == "" {
			c.Mode = "warn"
		}
		if !modes[c.Mode] {
			return nil, engine.InvalidValue("checks", "controllo %s: modalità non ammessa (off, warn, block)", c.Name)
		}
		o, ok := Outcomes[strings.ToLower(strings.TrimSpace(c.Outcome))]
		if !ok {
			return nil, engine.InvalidValue("checks", "controllo %s: esito non ammesso (passed, failed, skipped, not_run)", c.Name)
		}
		c.Outcome = o
		if c.DurationMS < 0 || c.DurationMS > 2592000000 {
			return nil, engine.InvalidValue("duration_ms", "durata non valida")
		}
		c.Summary, c.URL, c.Stage = core.Clip(c.Summary, 500), CleanURL(c.URL), core.Clip(strings.TrimSpace(c.Stage), 80)
		if c.Skip != nil {
			c.Skip.By, c.Skip.Reason = core.Clip(c.Skip.By, 120), core.Clip(c.Skip.Reason, 1000)
			if c.Skip.By == "" {
				c.Skip.By = "?"
			}
		}
		out = append(out, c)
	}
	return out, nil
}

// Short abbrevia un hash di commit ai primi 12 caratteri.
func Short(commit string) string {
	if len(commit) > 12 {
		return commit[:12]
	}
	return commit
}

// ---------------------------------------------------------------------------
// Rilasci

// Receipt è il riepilogo di un oggetto ricevuto (risposta dell'API di push).
type Receipt struct {
	Kind        string `json:"kind"`
	ID          string `json:"id"`
	Service     string `json:"service"`
	ServiceID   string `json:"service_id"`
	Application string `json:"application_id,omitempty"`
	Environment string `json:"environment,omitempty"`
	Production  bool   `json:"production,omitempty"`
	// Created: oggetto nuovo; Changed: false = identico a quello già ricevuto (nessun effetto).
	Created bool   `json:"created"`
	Changed bool   `json:"changed"`
	Summary string `json:"summary"`
	// Change collegato e richiesta di Regia trovata dal numero.
	Change  string `json:"change,omitempty"`
	Request string `json:"request,omitempty"`
	// Requisiti verificati automaticamente da questo rilascio.
	Verified []requirements.AutoVerified `json:"verified_requirements,omitempty"`
	// Conteggi di SBOM e report.
	Components int            `json:"components,omitempty"`
	Counts     map[string]int `json:"counts,omitempty"`
	Warnings   []string       `json:"warnings,omitempty"`
}

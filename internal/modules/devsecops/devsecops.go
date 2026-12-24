// Package devsecops collega a Regia ciò che le pipeline producono (fase 1):
// servizi associati alle applicazioni del catalogo, esiti dei controlli,
// rilasci con il numero di change, deploy per ambiente, SBOM e vulnerabilità. Regia non
// esegue pipeline né scansioni: riceve gli oggetti del contratto neutro (sottopacchetto
// contract) dall'API di push e dai connettori, e li trasforma in un pannello per asset, in
// fatti per le condizioni dei processi e in evidenze per i requisiti.
package devsecops

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/architecture"
	"regia/internal/modules/devsecops/contract"
	"regia/internal/modules/devsecops/core"
	"regia/internal/modules/devsecops/internal/coresql"
	"regia/internal/modules/requirements"
	"regia/internal/platform/modules"
)

// Il servizio riceve gli oggetti del contratto neutro dall'API di push e dai connettori.
var (
	_ contract.Ingestor                 = (*Service)(nil)
	_ contract.ServiceIngestor          = (*Service)(nil)
	_ contract.BranchIngestor           = (*Service)(nil)
	_ contract.CommitLogIngestor        = (*Service)(nil)
	_ contract.CommitIngestor           = (*Service)(nil)
	_ contract.DoraRecomputer           = (*Service)(nil)
	_ contract.WorkflowIngestor         = (*Service)(nil)
	_ contract.RenovateConfigIngestor   = (*Service)(nil)
	_ contract.DependencyUpdateIngestor = (*Service)(nil)
)

// Register collega il modulo al motore: fatti sull'applicazione e sulla richiesta. req può
// essere nil (niente verifica automatica dei requisiti).
func Register(eng *engine.Service, req *requirements.Service) *Service {
	s := newService()
	s.Eng, s.Req, s.Now = eng, req, time.Now
	eng.Facts(architecture.AppType, s.AppFacts, "production_critical_cves", "production_high_cves", "last_release_days", "services",
		"services_outside_pipeline", "late_steps", "ratification_denied", "runtime_out_of_support")
	eng.Facts(architecture.RequestType, s.RequestFacts)
	for _, typ := range []string{architecture.AppType, architecture.RequestType} {
		eng.FactModule(typ, modules.Devsecops, "change", "last_release", "last_release_days", "late_steps", "production_critical_cves",
			"production_high_cves", "production_releases", "ratification_denied", "released", "released_services", "releases",
			"runtime_out_of_support", "services", "services_outside_pipeline", "vuln_*", "sonar_*", "pipeline_adherence", "missing_controls*",
			"change_failure_rate", "lead_time_days", "mttr_hours", "release_frequency")
	}
	eng.DescribeFacts(architecture.AppType,
		engine.FactInfo{Key: "production_critical_cves", Name: "CVE critiche in produzione (da correggere, non in eccezione, sulla versione in produzione)", Kind: "number", Example: "0"},
		engine.FactInfo{Key: "production_high_cves", Name: "CVE alte in produzione (stessa definizione delle critiche)", Kind: "number", Example: "2"},
		engine.FactInfo{Key: "last_release_days", Name: "Giorni dall'ultimo rilascio in produzione", Kind: "number", Example: "12"},
		engine.FactInfo{Key: "services", Name: "Servizi (repository) dell'applicazione", Kind: "number", Example: "3"},
		engine.FactInfo{Key: "services_outside_pipeline", Name: "Servizi non ancora sulla pipeline", Kind: "number", Example: "1"},
		engine.FactInfo{Key: "late_steps", Name: "Tappe dei piani di rimedio in ritardo", Kind: "number", Example: "1"},
		engine.FactInfo{Key: "ratification_denied", Name: "Decisione non ratificata dall'organo", Kind: "bool", Example: "sì"},
		engine.FactInfo{Key: "runtime_out_of_support", Name: "Runtime fuori supporto in produzione", Kind: "bool", Values: []string{"sì", "no"}},
	)
	s.RegisterDoraFacts(eng, architecture.AppType)
	eng.DescribeFacts(architecture.RequestType,
		engine.FactInfo{Key: "releases", Name: "Rilasci collegati (numero di change)", Kind: "number", Example: "2"},
		engine.FactInfo{Key: "production_releases", Name: "Rilasci collegati in produzione", Kind: "number", Example: "1"},
		engine.FactInfo{Key: "released", Name: "Almeno un rilascio in produzione", Kind: "bool", Values: []string{"sì", "no"}},
		engine.FactInfo{Key: "last_release", Name: "Data dell'ultimo rilascio collegato", Kind: "date", Example: "2026-11-20"},
		engine.FactInfo{Key: "change", Name: "Numeri di change", Kind: "text", Example: "CHG0012345"},
		engine.FactInfo{Key: "released_services", Name: "Servizi rilasciati", Kind: "text", Example: "orders-api"},
	)
	eng.On(architecture.EventAppSLAChange, s.RecomputeDueForApp) // scadenze subito (vulnpolicy.go)
	s.RegisterVuln(eng)                                          // vulnerabilità governate (vulnfacts.go)
	s.RegisterPolicyFacts(eng)                                   // politica della pipeline (adherence.go, fase 3)
	s.RegisterSonarFacts(eng)                                    // qualità del codice dal connettore Sonar (sonarfacts.go)
	return s
}

// SaveSettings salva le impostazioni; i nomi degli ambienti di produzione valgono per gli
// ambienti creati da qui in poi (quelli esistenti si cambiano uno per uno).
func (s *Service) SaveSettings(ctx context.Context, tx pgx.Tx, actor engine.Actor, in core.Settings) (core.Settings, error) {
	if !core.CanConfigure(actor) {
		return core.Settings{}, engine.ErrForbidden
	}
	envs := normProductionEnvs(in.ProductionEnvs)
	if len(envs) == 0 {
		return core.Settings{}, engine.Required("production_envs", "serve almeno un nome di ambiente di produzione")
	}
	if in.StaleDays < 1 || in.StaleDays > 3650 {
		return core.Settings{}, engine.OutOfRange("stale_days", 1, 3650, "i giorni vanno da 1 a 3650")
	}
	field := strings.TrimSpace(in.ChangeField)
	if field != "" {
		ok, err := coresql.New(tx).CustomFieldExists(ctx, field)
		if err != nil {
			return core.Settings{}, err
		}
		if !ok {
			return core.Settings{}, engine.NotFound("change_field", "field", "campo personalizzato inesistente: %s", field)
		}
	}
	rts, err := normRuntimes(in.Runtimes)
	if err != nil {
		return core.Settings{}, err
	}
	raw, _ := json.Marshal(rts)
	if err := coresql.New(tx).SaveDevsecopsSettings(ctx, coresql.SaveDevsecopsSettingsParams{ProductionEnvs: envs, StaleDays: int32(in.StaleDays), // già limitato a 1-3650
		ChangeField: core.IngestOptional(field), Runtimes: raw, UpdatedBy: core.IngestOptional(actor.MemberID)}); err != nil {
		return core.Settings{}, err
	}
	if err := core.AuditDeployPayload(ctx, tx, actor, "devsecops.settings", "devsecops_settings", "",
		settingsAudit{ProductionEnvs: envs, StaleDays: in.StaleDays, ChangeField: field, Runtimes: len(rts)}); err != nil {
		return core.Settings{}, err
	}
	return core.LoadSettings(ctx, tx)
}

// normProductionEnvs normalizza i nomi degli ambienti di produzione, senza vuoti né doppioni.
func normProductionEnvs(in []string) []string {
	envs := []string{}
	for _, e := range in {
		e = core.NormEnv(e)
		if e != "" && !slices.Contains(envs, e) {
			envs = append(envs, e)
		}
	}
	return envs
}

// normRuntimes controlla e normalizza l'elenco dei runtime con la data di fine supporto; le righe vuote si saltano.
func normRuntimes(in []core.RuntimeEOL) ([]core.RuntimeEOL, error) {
	rts := []core.RuntimeEOL{}
	for i, r := range in {
		r.Name, r.Version, r.EndOfSupport = strings.ToLower(strings.TrimSpace(r.Name)), strings.TrimSpace(r.Version), strings.TrimSpace(r.EndOfSupport)
		if r.Name == "" && r.Version == "" && r.EndOfSupport == "" {
			continue
		}
		if r.Name == "" || r.Version == "" || len(r.Name) > 60 || len(r.Version) > 30 {
			// I parametri di traduzione sono una mappa per costruzione di engine.InvalidParams.
			return nil, engine.InvalidParams("validation.devsecops.runtime_incomplete", "runtimes", map[string]any{"row": i + 1}, "riga %d: servono nome e versione del runtime", i+1)
		}
		if _, err := time.Parse(time.DateOnly, r.EndOfSupport); err != nil {
			return nil, engine.DateInvalid("runtimes", "riga %d: data di fine supporto non valida (AAAA-MM-GG)", i+1)
		}
		rts = append(rts, r)
	}
	if len(rts) > 500 {
		return nil, engine.InvalidCode("validation.devsecops.runtimes_too_many", "runtimes", "al massimo 500 righe")
	}
	return rts, nil
}

type settingsAudit struct {
	ProductionEnvs []string `json:"production_envs"`
	StaleDays      int      `json:"stale_days"`
	ChangeField    string   `json:"change_field"`
	Runtimes       int      `json:"runtimes"`
}

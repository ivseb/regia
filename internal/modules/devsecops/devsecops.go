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
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/modules/architecture"
	"regia/internal/modules/devsecops/contract"
	"regia/internal/modules/devsecops/internal/coresql"
	"regia/internal/modules/grc"
	"regia/internal/modules/requirements"
	"regia/internal/platform/audit"
	"regia/internal/platform/rbac"
	"regia/internal/platform/sqlval"
)

// Permessi: l'invio dei dati è devsecops.write (ruolo "Pipeline"); la lettura è element.read;
// la configurazione (ambienti, giorni, associazioni, gate, SLA, politica, soglie DORA) è di
// devsecops.admin o
// dell'amministratore del tenant.
const (
	PermWrite = "devsecops.write"
	PermRead  = "element.read"
)

// Service tiene ciò che serve a ogni parte del modulo: il motore, i requisiti, l'orologio e i
// collegamenti del gate di rilascio.
type Service struct {
	Eng *engine.Service
	Req *requirements.Service
	Now func() time.Time
	// Gate di rilascio (gate_*.go): conformità per le evidenze automatiche e motore delle
	// approvazioni per gli override; si collegano con SetGate. PublicURL (REGIA_BASE_URL)
	// rende assoluti i link delle risposte del gate.
	GRC       *grc.Service
	Ap        *approval.Service
	PublicURL string
}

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

func newService() *Service { return &Service{} }

// Register collega il modulo al motore: fatti sull'applicazione e sulla richiesta. req può
// essere nil (niente verifica automatica dei requisiti).
func Register(eng *engine.Service, req *requirements.Service) *Service {
	s := newService()
	s.Eng, s.Req, s.Now = eng, req, time.Now
	eng.Facts(architecture.AppType, s.AppFacts)
	eng.Facts(architecture.RequestType, s.RequestFacts)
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

func (s *Service) NowUTC() time.Time { return s.Now().UTC() }

// CanConfigure: il responsabile DevSecOps (o l'amministratore) configura il modulo.
func CanConfigure(a engine.Actor) bool {
	return a.Has(rbac.DevsecopsAdmin) || a.Has(rbac.TenantAdmin)
}

// ---------------------------------------------------------------------------
// Impostazioni

// RuntimeEOL è la fine del supporto di un ciclo di un runtime (es. node 18 → 2025-04-30).
// Si confronta con i componenti della SBOM della versione in produzione: nome uguale (o
// alias noto) e versione uguale o che comincia con "<version>.".
type RuntimeEOL struct {
	Name         string `json:"name"`
	Version      string `json:"version"`
	EndOfSupport string `json:"end_of_support"` // AAAA-MM-GG
}

type Settings struct {
	ProductionEnvs []string     `json:"production_envs"`
	StaleDays      int          `json:"stale_days"`
	ChangeField    string       `json:"change_field"`
	Runtimes       []RuntimeEOL `json:"runtimes"`
	UpdatedAt      *time.Time   `json:"updated_at"`
	Default        bool         `json:"default"` // nessuna impostazione salvata: valgono i default
}

// DefaultRuntimes: cicli pubblici con la fine del supporto della comunità; il tenant li
// modifica da Configurazione → DevSecOps.
var DefaultRuntimes = []RuntimeEOL{
	{"node", "14", "2023-04-30"}, {"node", "16", "2023-09-11"}, {"node", "18", "2025-04-30"}, {"node", "20", "2026-04-30"},
	{"python", "3.7", "2023-06-27"}, {"python", "3.8", "2024-10-07"}, {"python", "3.9", "2025-10-31"},
	{"php", "8.0", "2023-11-26"}, {"php", "8.1", "2025-12-31"},
	{"dotnet", "6", "2024-11-12"}, {"dotnet", "7", "2024-05-14"},
}

func LoadSettings(ctx context.Context, tx pgx.Tx) (Settings, error) {
	st := Settings{ProductionEnvs: []string{"prod", "production"}, StaleDays: 30, Runtimes: slices.Clone(DefaultRuntimes), Default: true}
	row, err := coresql.New(tx).DevsecopsSettings(ctx)
	if errors.Is(err, pgx.ErrNoRows) {
		return st, nil
	}
	if err != nil {
		return st, err
	}
	st.ProductionEnvs, st.StaleDays, st.UpdatedAt = row.ProductionEnvs, int(row.StaleDays), &row.UpdatedAt
	st.Default = false
	st.ChangeField = sqlval.Deref(row.ChangeField)
	st.Runtimes = []RuntimeEOL{}
	if err := json.Unmarshal(row.Runtimes, &st.Runtimes); err != nil {
		return st, err
	}
	return st, nil
}

func (st Settings) IsProduction(env string) bool {
	return slices.Contains(st.ProductionEnvs, strings.ToLower(env))
}

// SaveSettings salva le impostazioni; i nomi degli ambienti di produzione valgono per gli
// ambienti creati da qui in poi (quelli esistenti si cambiano uno per uno).
func (s *Service) SaveSettings(ctx context.Context, tx pgx.Tx, actor engine.Actor, in Settings) (Settings, error) {
	if !CanConfigure(actor) {
		return Settings{}, engine.ErrForbidden
	}
	envs := []string{}
	for _, e := range in.ProductionEnvs {
		e = NormEnv(e)
		if e != "" && !slices.Contains(envs, e) {
			envs = append(envs, e)
		}
	}
	if len(envs) == 0 {
		return Settings{}, engine.Required("production_envs", "serve almeno un nome di ambiente di produzione")
	}
	if in.StaleDays < 1 || in.StaleDays > 3650 {
		return Settings{}, engine.OutOfRange("stale_days", 1, 3650, "i giorni vanno da 1 a 3650")
	}
	field := strings.TrimSpace(in.ChangeField)
	if field != "" {
		ok, err := coresql.New(tx).CustomFieldExists(ctx, field)
		if err != nil {
			return Settings{}, err
		}
		if !ok {
			return Settings{}, engine.NotFound("change_field", "field", "campo personalizzato inesistente: %s", field)
		}
	}
	rts := []RuntimeEOL{}
	for i, r := range in.Runtimes {
		r.Name, r.Version, r.EndOfSupport = strings.ToLower(strings.TrimSpace(r.Name)), strings.TrimSpace(r.Version), strings.TrimSpace(r.EndOfSupport)
		if r.Name == "" && r.Version == "" && r.EndOfSupport == "" {
			continue
		}
		if r.Name == "" || r.Version == "" || len(r.Name) > 60 || len(r.Version) > 30 {
			// I parametri di traduzione sono una mappa per costruzione di engine.InvalidParams.
			return Settings{}, engine.InvalidParams("validation.devsecops.runtime_incomplete", "runtimes", map[string]any{"row": i + 1}, "riga %d: servono nome e versione del runtime", i+1)
		}
		if _, err := time.Parse(time.DateOnly, r.EndOfSupport); err != nil {
			return Settings{}, engine.DateInvalid("runtimes", "riga %d: data di fine supporto non valida (AAAA-MM-GG)", i+1)
		}
		rts = append(rts, r)
	}
	if len(rts) > 500 {
		return Settings{}, engine.InvalidCode("validation.devsecops.runtimes_too_many", "runtimes", "al massimo 500 righe")
	}
	raw, _ := json.Marshal(rts)
	if err := coresql.New(tx).SaveDevsecopsSettings(ctx, coresql.SaveDevsecopsSettingsParams{ProductionEnvs: envs, StaleDays: int32(in.StaleDays), // già limitato a 1-3650
		ChangeField: IngestOptional(field), Runtimes: raw, UpdatedBy: IngestOptional(actor.MemberID)}); err != nil {
		return Settings{}, err
	}
	if err := AuditDeployPayload(ctx, tx, actor, "devsecops.settings", "devsecops_settings", "",
		settingsAudit{ProductionEnvs: envs, StaleDays: in.StaleDays, ChangeField: field, Runtimes: len(rts)}); err != nil {
		return Settings{}, err
	}
	return LoadSettings(ctx, tx)
}

// ---------------------------------------------------------------------------
// Utilità

func Clip(s string, n int) string {
	s = strings.TrimSpace(s)
	if len(s) <= n {
		return s
	}
	// Non si spezza un carattere UTF-8 a metà.
	for n > 0 && s[n]&0xC0 == 0x80 {
		n--
	}
	return s[:n]
}

func NormEnv(s string) string { return Clip(strings.ToLower(s), 60) }

// AuditEvent serve a chi ha un payload già in forma di mappa; i payload di questo gruppo di file
// passano da auditDeployPayload.
func AuditEvent(ctx context.Context, tx pgx.Tx, actor engine.Actor, action, entityType, id string, payload map[string]any) error {
	return audit.Append(ctx, tx, audit.Event{Action: action, EntityType: entityType, EntityID: id,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP, Payload: payload})
}

func Lock(ctx context.Context, tx pgx.Tx, key string) error {
	return coresql.New(tx).AdvisoryLock(ctx, key)
}

// ---------------------------------------------------------------------------
// Parametri e registro di servizi, ambienti, change, rilasci e deploy

// IngestOptional passa NULL ai parametri tipizzati per una stringa vuota o di soli spazi e il valore
// com'è altrimenti: è sqlval.NullableTrim per le query sqlc, che vogliono un puntatore.
func IngestOptional(s string) *string {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	return &s
}

// AuditDeployPayload scrive nel registro un evento con il payload tipizzato: stessa catena e
// stessi metadati di auditEvent, che accetta solo una mappa.
func AuditDeployPayload(ctx context.Context, tx pgx.Tx, actor engine.Actor, action, entityType, id string, payload any) error {
	return audit.AppendPayload(ctx, tx, audit.Event{Action: action, EntityType: entityType, EntityID: id,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, payload)
}

// Payload del registro per servizi, ambienti, change, rilasci e deploy: i nomi delle chiavi
// sono quelli letti dalla storia e dai cataloghi, non si cambiano.

type serviceCreateAudit struct {
	Application string `json:"application"`
	Source      string `json:"source"`
}

type ServiceMapAudit struct {
	From   string `json:"from"`
	To     string `json:"to"`
	Source string `json:"source"`
}

type ChangeCreateAudit struct {
	Number  string   `json:"number"`
	Aliases []string `json:"aliases"`
}

type ChangeRenumberAudit struct {
	Number   string `json:"number"`
	Previous string `json:"previous"`
	// Merged è assente quando l'unione non c'è stata (la rinumerazione a mano non unisce nulla).
	Merged *int `json:"merged,omitempty"`
}

type changeLinkAudit struct {
	Request string `json:"request"`
	By      string `json:"by"`
}

type checkRunAudit struct {
	Service string `json:"service"`
	Verdict string `json:"verdict"`
	Checks  int    `json:"checks"`
}

type ReleaseAudit struct {
	Service     string  `json:"service"`
	Environment *string `json:"environment"`
	Change      string  `json:"change"`
	Request     string  `json:"request"`
	Created     bool    `json:"created"`
	Checks      int     `json:"checks"`
}

type DeploymentAudit struct {
	Service     string  `json:"service"`
	Environment string  `json:"environment"`
	Status      string  `json:"status"`
	Change      *string `json:"change"`
}

type EnvironmentUpdateAudit struct {
	Production *bool    `json:"production"`
	Ordinal    *int     `json:"ordinal"`
	Kind       *string  `json:"kind"`
	Ignored    *bool    `json:"ignored"`
	Aliases    []string `json:"aliases"`
}

type serviceOwnerAudit struct {
	Owner string `json:"owner"`
}

type serviceNoteAudit struct {
	Note string `json:"note"`
}

type settingsAudit struct {
	ProductionEnvs []string `json:"production_envs"`
	StaleDays      int      `json:"stale_days"`
	ChangeField    string   `json:"change_field"`
	Runtimes       int      `json:"runtimes"`
}

type branchesAudit struct {
	DurableBranches []string `json:"durable_branches"`
	BranchDays      int      `json:"branch_days"`
}

type inventorySourceAudit struct {
	By     string `json:"by"`
	Source string `json:"source"`
}

type inventoryArchiveAudit struct {
	By     string `json:"by"`
	Source string `json:"source"`
	Note   string `json:"note"`
}

type inventoryApplicationAudit struct {
	By     string `json:"by"`
	Source string `json:"source"`
	Code   string `json:"code"`
	Origin string `json:"origin"`
}

type applicationJoinAudit struct {
	Into     string   `json:"into"`
	Services []string `json:"services"`
}

type applicationUnjoinAudit struct {
	By string `json:"by"`
}

type vulnPolicyAudit struct {
	Recomputed     int        `json:"recomputed"`
	DoraPercent    int        `json:"dora_percent"`
	ExposedPercent int        `json:"exposed_percent"`
	Steps          int        `json:"steps"`
	Before         VulnPolicy `json:"before"`
}

type releaseWithdrawnAudit struct {
	Service string `json:"service"`
	Version string `json:"version"`
}

type ReleaseCandidateAudit struct {
	Service string  `json:"service"`
	Version string  `json:"version"`
	State   string  `json:"state"`
	Change  *string `json:"change"`
}

type deploymentWaitingAudit struct {
	Service     string `json:"service"`
	Environment string `json:"environment"`
	Version     string `json:"version"`
}

type installationRetireAudit struct {
	Service     string `json:"service"`
	Environment string `json:"environment"`
	Version     string `json:"version"`
	By          string `json:"by"`
}

// releaseActivityPayload è la riga della storia della richiesta quando un rilascio o un deploy
// ne tocca il change.
type releaseActivityPayload struct {
	Service     string `json:"service"`
	Version     string `json:"version"`
	Environment string `json:"environment"`
	Change      string `json:"change"`
}

package core

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/approval"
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

// NowUTC è l'orologio del servizio in UTC: i test lo sostituiscono con Now, quindi i timestamp
// scritti non vanno presi da time.Now.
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

// Settings sono le impostazioni DevSecOps dell'organizzazione: ambienti di produzione, giorni dopo cui un
// dato è vecchio, campo personalizzato del numero di change e fine supporto dei runtime. Default indica
// che non ne è stata salvata nessuna e valgono i valori predefiniti.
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

// LoadSettings legge le impostazioni del modulo nella transazione; senza riga salvata dà i valori
// predefiniti (ambienti prod/production, 30 giorni, cicli di DefaultRuntimes) con Default=true.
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

// IsProduction dice se l'ambiente è tra quelli di produzione configurati; il confronto ignora
// le maiuscole nel nome passato, non nell'elenco salvato.
func (st Settings) IsProduction(env string) bool {
	return slices.Contains(st.ProductionEnvs, strings.ToLower(env))
}

// ---------------------------------------------------------------------------
// Utilità

// Clip toglie gli spazi ai bordi e taglia a n byte senza spezzare un carattere UTF-8.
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

// NormEnv porta il nome di un ambiente alla forma salvata: minuscolo e al massimo 60 byte.
func NormEnv(s string) string { return Clip(strings.ToLower(s), 60) }

// AuditEvent serve a chi ha un payload già in forma di mappa; i payload di questo gruppo di file
// passano da auditDeployPayload.
func AuditEvent(ctx context.Context, tx pgx.Tx, actor engine.Actor, action, entityType, id string, payload map[string]any) error {
	return audit.Append(ctx, tx, audit.Event{Action: action, EntityType: entityType, EntityID: id,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP, Payload: payload})
}

// Lock prende un blocco consultivo di transazione sulla chiave: serializza chi crea o numera lo
// stesso oggetto; si rilascia da solo al commit o al rollback.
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

// Itoa scrive un intero in base 10, per comporre chiavi e frammenti di testo.
func Itoa(n int) string { return strconv.Itoa(n) }

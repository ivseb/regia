package ops

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/internal/opssql"
	"regia/internal/modules/devsecops/plan"
	"regia/internal/modules/devsecops/vulns"
	"regia/internal/platform/secretbox"
	"regia/internal/platform/sqlval"
)

// Operazioni idempotenti fuori produzione (DevSecOps; migrazione 0234).
//
// Regia può avviare nel CI un elenco chiuso di azioni consentite e niente altro: rilanciare
// l'analisi di un servizio, preparare la correzione di una vulnerabilità. Non scrive codice e
// non tocca la produzione, che passa solo dal cancello di rilascio. Le regole:
//
//   - catalogo per organizzazione con tipi neutri (rescan, prepare_fix); ogni azione dice su
//     quale motore gira e cosa avvia (GitHub: file del workflow e ref; GitLab: file della
//     pipeline e ref; il motore simulato solo in sviluppo e nella demo);
//   - parametri chiusi: solo riferimenti a oggetti di Regia (servizio, vulnerabilità da cui
//     vengono CVE e pacchetto, ambiente); il ref lo fissa il catalogo, non la richiesta;
//   - lista consentita legata allo SHA del file: la sicurezza approva un contenuto preciso, e
//     se il file cambia l'azione si blocca finché non lo riapprova;
//   - credenziale di avvio separata e facoltativa: senza, Regia lì può solo leggere;
//   - idempotenza (la stessa richiesta in corso o appena riuscita si restituisce) e limite di
//     frequenza per servizio e per organizzazione;
//   - mai la produzione: una richiesta su un ambiente di produzione è respinta;
//   - chi può: la sicurezza ovunque, il team sulle applicazioni del suo team, il fornitore
//     sulle applicazioni affidate (dal portale del fornitore).
//
// La richiesta passa da tre transazioni: registrazione (controlli, idempotenza, limiti), lettura
// dello SHA e avvio sul motore fuori dalla transazione, esito. Le richieste respinte restano.

// Tipi di azione.
const (
	OpsRescan     = "rescan"
	OpsPrepareFix = "prepare_fix"
	// OpsRenovate chiede a Renovate, tramite un workflow del repository, di cercare gli
	// aggiornamenti (task=check) o di aprire la proposta di uno in attesa (task=approve). Regia non
	// scrive nel repository: è il workflow, col token del repository, ad agire sul cruscotto.
	OpsRenovate = "renovate"
	// OpsRerun rilancia la pipeline di un ramo; OpsRebuild ricostruisce l'immagine con le basi aggiornate.
	OpsRerun   = "rerun"
	OpsRebuild = "rebuild_image"
	// OpsCloseUpdate e OpsMergeUpdate chiudono o uniscono una proposta già aperta. Unisce la piattaforma git, con
	// le sue regole: Regia controlla solo che i controlli siano riusciti e che chi chiede possa farlo.
	OpsCloseUpdate = "close_update"
	OpsMergeUpdate = "merge_update"
	// OpsPrepareRelease chiede al repository di preparare la versione successiva. Non la installa.
	OpsPrepareRelease = "prepare_release"
	// OpsRemoveEnv spegne un ambiente dichiarato temporaneo.
	OpsRemoveEnv = "remove_environment"
)

// opsGuarded sono le azioni con il permesso a parte: il responsabile dell'applicazione, chi gestisce i rilasci e
// l'amministratore. Non sono l'unica strada: unire e rilasciare dalla piattaforma o dalla pipeline resta uguale, e
// Regia lo viene a sapere dagli eventi.
var opsGuarded = []string{OpsMergeUpdate, OpsPrepareRelease}

// opsSupplier sono le azioni del portale del fornitore.
var opsSupplier = []string{OpsRescan, OpsPrepareFix}

// Compiti dell'azione renovate, passati al workflow come input «task».
const (
	RenovateCheck   = "check"
	RenovateApprove = "approve"
)

// OpsKinds sono i tipi di azione del catalogo.
var OpsKinds = []string{OpsRescan, OpsPrepareFix, OpsRenovate, OpsRerun, OpsRebuild, OpsCloseUpdate, OpsMergeUpdate, OpsPrepareRelease, OpsRemoveEnv}

var opsKindName = map[string]string{OpsRescan: "Rilancia l'analisi", OpsPrepareFix: "Prepara la correzione", OpsRenovate: "Aggiornamenti con Renovate",
	OpsRerun: "Rilancia la pipeline", OpsRebuild: "Ricostruisci l'immagine", OpsCloseUpdate: "Chiudi una proposta", OpsMergeUpdate: "Unisci una proposta",
	OpsPrepareRelease: "Prepara il rilascio", OpsRemoveEnv: "Spegni un ambiente temporaneo"}

// opsStaleHours: una richiesta avviata senza notizie da tante ore non blocca più quelle nuove.
const opsStaleHours = 6

// OpsCall è ciò che riceve il motore: tutto viene dal catalogo e da Regia, niente dalla richiesta.
type OpsCall struct {
	TenantID      string
	Engine        string
	IntegrationID string
	Repository    string
	Workflow      string
	Ref           string
	Revision      int
	// Token è la credenziale di avvio (solo per Dispatch). Vuoto: il motore usa la credenziale di
	// avvio dell'integrazione (la GitHub App «azioni»), se c'è.
	Token  string
	Inputs map[string]string
}

// OpsRun è l'esecuzione avviata: identificativo e link, quando il motore li dà.
type OpsRun struct {
	ID  string
	URL string
}

// ErrOpsFileMissing: il file del workflow non c'è nel repository (il motore ha risposto 404).
// La verifica lo registra come «file assente», non come errore di lettura.
var ErrOpsFileMissing = errors.New("il file del workflow non c'è nel repository")

// opsFileMissing è il codice registrato in ops_file_states.error per il file assente.
const opsFileMissing = "file_missing"

// OpsEngine è un motore CI/CD: legge lo SHA del file e avvia l'esecuzione.
type OpsEngine interface {
	FileSHA(ctx context.Context, c OpsCall) (string, error)
	Dispatch(ctx context.Context, c OpsCall) (OpsRun, error)
}

// TxRunner apre una transazione nel tenant di chi chiama (la fornisce l'API).
type TxRunner func(ctx context.Context, readOnly bool, fn func(pgx.Tx) error) error

// Ops sono le operazioni: il modulo con i motori disponibili e la chiave dei segreti.
type Ops struct {
	s       *Service
	box     *secretbox.Box
	engines map[string]OpsEngine
}

// NewOps prepara le operazioni con i motori disponibili (github, gitlab, gitea, simulated).
func (s *Service) NewOps(box *secretbox.Box, engines map[string]OpsEngine) *Ops {
	if box == nil {
		box = secretbox.Random()
	}
	return &Ops{s: s, box: box, engines: engines}
}

// Engines sono i motori disponibili, in ordine.
func (o *Ops) Engines() []string {
	out := []string{}
	for _, e := range []string{"github", "gitlab", "gitea", "simulated"} {
		if o.engines[e] != nil {
			out = append(out, e)
		}
	}
	return out
}

// ---------------------------------------------------------------------------
// Motore simulato (solo sviluppo e demo)

// SimulatedEngine non chiama nessuno: lo SHA del file dipende dal file, dal ref e dalla
// revisione dell'azione (cambiarla equivale a cambiare il file nel repository), l'avvio
// restituisce un identificativo locale. L'API lo registra solo in modalità sviluppo.
type SimulatedEngine struct{}

// FileSHA calcola lo SHA di un contenuto fittizio derivato da workflow, ref e revisione, come farebbe git.
func (SimulatedEngine) FileSHA(_ context.Context, c OpsCall) (string, error) {
	content := fmt.Sprintf("# %s (%s), revisione %d\n", c.Workflow, c.Ref, c.Revision)
	h := sha1.Sum([]byte(fmt.Sprintf("blob %d\x00%s", len(content), content)))
	return hex.EncodeToString(h[:]), nil
}

// Dispatch finge l'avvio del workflow: restituisce un identificativo locale derivato dall'operazione.
func (SimulatedEngine) Dispatch(_ context.Context, c OpsCall) (OpsRun, error) {
	return OpsRun{ID: "sim-" + c.Inputs["regia_operation"]}, nil
}

// ---------------------------------------------------------------------------
// Impostazioni: limiti di frequenza e finestra dell'idempotenza

// OpsSettings sono i limiti delle operazioni.
type OpsSettings struct {
	PerServiceHour int  `json:"per_service_hour"`
	PerTenantHour  int  `json:"per_tenant_hour"`
	WindowMinutes  int  `json:"window_minutes"`
	Default        bool `json:"default"`
}

func defaultOpsSettings() OpsSettings {
	return OpsSettings{PerServiceHour: 6, PerTenantHour: 60, WindowMinutes: 30, Default: true}
}

func loadOpsSettings(ctx context.Context, tx pgx.Tx) (OpsSettings, error) {
	st := defaultOpsSettings()
	row, err := opssql.New(tx).OpsSettings(ctx)
	if errors.Is(err, pgx.ErrNoRows) {
		return st, nil
	}
	return OpsSettings{PerServiceHour: int(row.PerServiceHour), PerTenantHour: int(row.PerTenantHour), WindowMinutes: int(row.WindowMinutes)}, err
}

// SaveSettings salva i limiti (solo la sicurezza).
func (o *Ops) SaveSettings(ctx context.Context, tx pgx.Tx, actor engine.Actor, in OpsSettings) (OpsSettings, error) {
	if !vulns.CanSecure(actor) {
		return OpsSettings{}, engine.ErrForbidden
	}
	if in.PerServiceHour < 1 || in.PerServiceHour > 1000 {
		return OpsSettings{}, engine.OutOfRange("per_service_hour", 1, 1000, "tra 1 e 1000 richieste all'ora")
	}
	if in.PerTenantHour < 1 || in.PerTenantHour > 10000 {
		return OpsSettings{}, engine.OutOfRange("per_tenant_hour", 1, 10000, "tra 1 e 10000 richieste all'ora")
	}
	if in.WindowMinutes < 0 || in.WindowMinutes > 1440 {
		return OpsSettings{}, engine.OutOfRange("window_minutes", 0, 1440, "tra 0 e 1440 minuti")
	}
	// I tre valori sono già stati limitati sopra: la conversione a 32 bit non perde nulla.
	if err := opssql.New(tx).UpsertOpsSettings(ctx, opssql.UpsertOpsSettingsParams{PerServiceHour: int32(in.PerServiceHour), PerTenantHour: int32(in.PerTenantHour),
		WindowMinutes: int32(in.WindowMinutes), UpdatedBy: sqlval.OptionalString(strings.TrimSpace(actor.MemberID)), UpdatedAt: o.s.NowUTC()}); err != nil {
		return OpsSettings{}, err
	}
	if err := plan.PlanOpsAudit(ctx, tx, actor, "devsecops.ops_settings", "ops_settings", "", opsSettingsPayload{PerServiceHour: in.PerServiceHour,
		PerTenantHour: in.PerTenantHour, WindowMinutes: in.WindowMinutes}); err != nil {
		return OpsSettings{}, err
	}
	return loadOpsSettings(ctx, tx)
}

var (
	refRe     = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._/-]{0,199}$`)
	pathRe    = regexp.MustCompile(`^[A-Za-z0-9._][A-Za-z0-9._/-]{0,299}$`)
	shaRe     = regexp.MustCompile(`^[0-9a-f]{40}([0-9a-f]{24})?$`)
	secretCtx = func(id string) string { return "ops-action:" + id }
)

func isUnique(err error) bool {
	var pe *pgconn.PgError
	return errors.As(err, &pe) && pe.Code == "23505"
}

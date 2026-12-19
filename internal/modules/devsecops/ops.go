package devsecops

import (
	"cmp"
	"context"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"regia/internal/engine"
	"regia/internal/platform/db"
	"regia/internal/platform/rbac"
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
	renovateCheck   = "check"
	renovateApprove = "approve"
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

func (SimulatedEngine) FileSHA(_ context.Context, c OpsCall) (string, error) {
	content := fmt.Sprintf("# %s (%s), revisione %d\n", c.Workflow, c.Ref, c.Revision)
	h := sha1.Sum([]byte(fmt.Sprintf("blob %d\x00%s", len(content), content)))
	return hex.EncodeToString(h[:]), nil
}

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
	err := tx.QueryRow(ctx, "select per_service_hour, per_tenant_hour, window_minutes from ops_settings").Scan(&st.PerServiceHour, &st.PerTenantHour, &st.WindowMinutes)
	if errors.Is(err, pgx.ErrNoRows) {
		return st, nil
	}
	st.Default = false
	return st, err
}

// SaveSettings salva i limiti (solo la sicurezza).
func (o *Ops) SaveSettings(ctx context.Context, tx pgx.Tx, actor engine.Actor, in OpsSettings) (OpsSettings, error) {
	if !canSecure(actor) {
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
	if _, err := tx.Exec(ctx, `insert into ops_settings (tenant_id, per_service_hour, per_tenant_hour, window_minutes, updated_by, updated_at)
		values (app_tenant(), $1, $2, $3, $4, $5) on conflict (tenant_id) do update set per_service_hour = excluded.per_service_hour,
		per_tenant_hour = excluded.per_tenant_hour, window_minutes = excluded.window_minutes, updated_by = excluded.updated_by, updated_at = excluded.updated_at`,
		in.PerServiceHour, in.PerTenantHour, in.WindowMinutes, sqlval.NullableTrim(actor.MemberID), o.s.now()); err != nil {
		return OpsSettings{}, err
	}
	if err := auditEvent(ctx, tx, actor, "devsecops.ops_settings", "ops_settings", "", map[string]any{"per_service_hour": in.PerServiceHour,
		"per_tenant_hour": in.PerTenantHour, "window_minutes": in.WindowMinutes}); err != nil {
		return OpsSettings{}, err
	}
	return loadOpsSettings(ctx, tx)
}

// ---------------------------------------------------------------------------
// Catalogo

// OpsActionInput crea o modifica un'azione. TriggerToken: assente o vuoto = invariata.
type OpsActionInput struct {
	Kind               string  `json:"kind"`
	Name               string  `json:"name"`
	Engine             string  `json:"engine"`
	IntegrationID      string  `json:"integration_id"`
	Workflow           string  `json:"workflow"`
	Ref                string  `json:"ref"`
	Revision           *int    `json:"revision"`
	Enabled            *bool   `json:"enabled"`
	TriggerToken       *string `json:"trigger_token"`
	RemoveTriggerToken bool    `json:"remove_trigger_token"`
}

var (
	refRe     = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._/-]{0,199}$`)
	pathRe    = regexp.MustCompile(`^[A-Za-z0-9._][A-Za-z0-9._/-]{0,299}$`)
	shaRe     = regexp.MustCompile(`^[0-9a-f]{40}([0-9a-f]{24})?$`)
	secretCtx = func(id string) string { return "ops-action:" + id }
)

func (o *Ops) cleanAction(ctx context.Context, tx pgx.Tx, in *OpsActionInput) error {
	in.Kind = strings.TrimSpace(in.Kind)
	if !slices.Contains(OpsKinds, in.Kind) {
		return engine.InvalidValue("kind", "tipo di azione non valido (%s)", strings.Join(OpsKinds, ", "))
	}
	in.Name = clip(strings.Join(strings.Fields(in.Name), " "), 120)
	if in.Name == "" {
		in.Name = opsKindName[in.Kind]
	}
	in.Engine = strings.TrimSpace(in.Engine)
	if o.engines[in.Engine] == nil {
		return engine.InvalidCode("validation.devsecops.ops_engine", "engine", "motore non disponibile")
	}
	in.Workflow = strings.Trim(strings.TrimSpace(in.Workflow), "/")
	if in.Workflow == "" || !pathRe.MatchString(in.Workflow) || strings.Contains(in.Workflow, "..") ||
		!(strings.HasSuffix(in.Workflow, ".yml") || strings.HasSuffix(in.Workflow, ".yaml")) {
		return engine.InvalidCode("validation.devsecops.ops_workflow", "workflow", "indica il file del workflow (per esempio .github/workflows/regia-correzione.yml)")
	}
	if in.Engine == "github" && !strings.HasPrefix(in.Workflow, ".github/workflows/") {
		return engine.InvalidCode("validation.devsecops.ops_workflow", "workflow", "su GitHub il workflow sta in .github/workflows/")
	}
	if in.Engine == "gitea" && !strings.HasPrefix(in.Workflow, ".gitea/workflows/") && !strings.HasPrefix(in.Workflow, ".github/workflows/") {
		return engine.InvalidCode("validation.devsecops.ops_workflow", "workflow", "su Gitea il workflow sta in .gitea/workflows/ (o .github/workflows/)")
	}
	in.Ref = strings.TrimSpace(in.Ref)
	if !refRe.MatchString(in.Ref) || strings.Contains(in.Ref, "..") {
		return engine.InvalidCode("validation.devsecops.ops_ref", "ref", "indica il ramo su cui gira l'azione (per esempio main)")
	}
	in.IntegrationID = strings.TrimSpace(in.IntegrationID)
	if in.Engine == "simulated" {
		in.IntegrationID = ""
		return nil
	}
	var ok bool
	if err := tx.QueryRow(ctx, "select exists (select 1 from integrations where id::text = $1 and kind = $2)", in.IntegrationID, in.Engine).Scan(&ok); err != nil {
		return err
	}
	if !ok {
		return engine.InvalidCode("validation.devsecops.ops_integration", "integration_id", "scegli l'integrazione del motore")
	}
	return nil
}

// SaveAction crea (id vuoto) o modifica un'azione del catalogo. Solo la sicurezza.
func (o *Ops) SaveAction(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, in OpsActionInput) (*OpsActionView, error) {
	if !canSecure(actor) {
		return nil, engine.ErrForbidden
	}
	if id != "" {
		// Modifica: i campi non indicati restano quelli di prima.
		cur, err := o.loadAction(ctx, tx, id)
		if err != nil {
			return nil, err
		}
		id = cur.ID
		if in.Engine == "" || in.Engine == cur.Engine {
			in.Engine = cur.Engine
			if in.IntegrationID == "" && cur.IntegrationID != nil {
				in.IntegrationID = *cur.IntegrationID
			}
		}
		in.Kind = cmp.Or(strings.TrimSpace(in.Kind), cur.Kind)
		in.Name = cmp.Or(strings.TrimSpace(in.Name), cur.Name)
		in.Workflow = cmp.Or(strings.TrimSpace(in.Workflow), cur.Workflow)
		in.Ref = cmp.Or(strings.TrimSpace(in.Ref), cur.Ref)
	}
	if err := o.cleanAction(ctx, tx, &in); err != nil {
		return nil, err
	}
	now := o.s.now()
	created := id == ""
	if created {
		id = db.NewID()
		if _, err := tx.Exec(ctx, `insert into ops_actions (tenant_id, id, kind, name, engine, integration_id, workflow, ref, created_by, created_at, updated_at)
			values (app_tenant(), $1, $2, $3, $4, $5, $6, $7, $8, $9, $9)`, id, in.Kind, in.Name, in.Engine, sqlval.NullableTrim(in.IntegrationID), in.Workflow, in.Ref,
			sqlval.NullableTrim(actor.MemberID), now); err != nil {
			if isUnique(err) {
				return nil, engine.Duplicate("name", "esiste già un'azione con questo nome")
			}
			return nil, err
		}
	} else {
		tag, err := tx.Exec(ctx, `update ops_actions set kind = $2, name = $3, engine = $4, integration_id = $5, workflow = $6, ref = $7, updated_at = $8
			where id::text = $1`, id, in.Kind, in.Name, in.Engine, sqlval.NullableTrim(in.IntegrationID), in.Workflow, in.Ref, now)
		if isUnique(err) {
			return nil, engine.Duplicate("name", "esiste già un'azione con questo nome")
		}
		if err != nil {
			return nil, err
		}
		if tag.RowsAffected() == 0 {
			return nil, engine.ErrNotFound
		}
	}
	if in.Revision != nil {
		if *in.Revision < 1 || *in.Revision > 1000000 {
			return nil, engine.OutOfRange("revision", 1, 1000000, "revisione non valida")
		}
		if _, err := tx.Exec(ctx, "update ops_actions set revision = $2 where id = $1", id, *in.Revision); err != nil {
			return nil, err
		}
	}
	if in.Enabled != nil {
		if _, err := tx.Exec(ctx, "update ops_actions set enabled = $2 where id = $1", id, *in.Enabled); err != nil {
			return nil, err
		}
	}
	token := ""
	if in.TriggerToken != nil {
		token = strings.TrimSpace(*in.TriggerToken)
	}
	switch {
	case in.RemoveTriggerToken:
		if _, err := tx.Exec(ctx, "update ops_actions set trigger_secret_enc = null, trigger_set_at = null where id = $1", id); err != nil {
			return nil, err
		}
	case token != "":
		if len(token) > 4000 {
			return nil, engine.TooLong("trigger_token", 4000, "credenziale troppo lunga")
		}
		sealed, err := o.box.Seal([]byte(token), secretCtx(id))
		if err != nil {
			return nil, err
		}
		if _, err := tx.Exec(ctx, "update ops_actions set trigger_secret_enc = $2, trigger_set_at = $3 where id = $1", id, sealed, now); err != nil {
			return nil, err
		}
	}
	// Il registro dice cosa è cambiato, mai la credenziale.
	payload := map[string]any{"kind": in.Kind, "name": in.Name, "engine": in.Engine, "workflow": in.Workflow, "ref": in.Ref, "created": created}
	if in.Revision != nil {
		payload["revision"] = *in.Revision
	}
	if in.Enabled != nil {
		payload["enabled"] = *in.Enabled
	}
	if token != "" {
		payload["trigger_token"] = "set"
	}
	if in.RemoveTriggerToken {
		payload["trigger_token"] = "removed"
	}
	if err := auditEvent(ctx, tx, actor, "devsecops.ops_action", "ops_action", id, payload); err != nil {
		return nil, err
	}
	return o.actionView(ctx, tx, id)
}

// ApproveSHA approva un contenuto del file (solo la sicurezza).
func (o *Ops) ApproveSHA(ctx context.Context, tx pgx.Tx, actor engine.Actor, id, sha, note string) (*OpsActionView, error) {
	if !canSecure(actor) {
		return nil, engine.ErrForbidden
	}
	sha = strings.ToLower(strings.TrimSpace(sha))
	if !shaRe.MatchString(sha) {
		return nil, engine.InvalidCode("validation.devsecops.ops_sha", "sha", "lo SHA del file va scritto per intero (40 o 64 caratteri esadecimali)")
	}
	var actionID string
	if err := tx.QueryRow(ctx, "select id::text from ops_actions where id::text = $1", id).Scan(&actionID); errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.ErrNotFound
	} else if err != nil {
		return nil, err
	}
	note = clip(note, 2000)
	if _, err := tx.Exec(ctx, `insert into ops_action_shas (tenant_id, action_id, sha, note, approved_by, approved_at) values (app_tenant(), $1, $2, $3, $4, $5)
		on conflict (tenant_id, action_id, sha) do update set note = excluded.note, approved_by = excluded.approved_by, approved_at = excluded.approved_at`,
		actionID, sha, note, sqlval.NullableTrim(actor.MemberID), o.s.now()); err != nil {
		return nil, err
	}
	if err := auditEvent(ctx, tx, actor, "devsecops.ops_approve", "ops_action", actionID, map[string]any{"sha": sha, "note": note}); err != nil {
		return nil, err
	}
	return o.actionView(ctx, tx, actionID)
}

// RevokeSHA toglie un contenuto approvato: le richieste su quel contenuto si bloccano.
func (o *Ops) RevokeSHA(ctx context.Context, tx pgx.Tx, actor engine.Actor, id, sha string) (*OpsActionView, error) {
	if !canSecure(actor) {
		return nil, engine.ErrForbidden
	}
	sha = strings.ToLower(strings.TrimSpace(sha))
	tag, err := tx.Exec(ctx, "delete from ops_action_shas where action_id::text = $1 and sha = $2", id, sha)
	if err != nil {
		return nil, err
	}
	if tag.RowsAffected() == 0 {
		return nil, engine.ErrNotFound
	}
	if err := auditEvent(ctx, tx, actor, "devsecops.ops_revoke", "ops_action", id, map[string]any{"sha": sha}); err != nil {
		return nil, err
	}
	return o.actionView(ctx, tx, id)
}

// opsAction è un'azione del catalogo come serve per avviarla.
type opsAction struct {
	ID, Kind, Name, Engine, Workflow, Ref string
	IntegrationID                         *string
	Revision                              int
	Enabled                               bool
	Sealed                                []byte
	Approved                              []string
	// AppTrigger: l'integrazione ha la sua credenziale di avvio (la GitHub App «azioni»), che vale
	// quando l'azione non ha un token suo.
	AppTrigger bool
}

// canTrigger dice se l'azione ha una credenziale per avviare: il suo token o quella dell'integrazione.
func (a *opsAction) canTrigger() bool { return len(a.Sealed) > 0 || a.AppTrigger }

// integrationTriggerSQL dice se l'integrazione i ha una credenziale di avvio sua (la GitHub App
// «azioni», nella configurazione del connettore: internal/modules/devsecops/connectors/github).
const integrationTriggerSQL = `coalesce(i.config->>'actions_installation_id', '') <> ''`

func (o *Ops) loadAction(ctx context.Context, tx pgx.Tx, id string) (*opsAction, error) {
	var a opsAction
	err := tx.QueryRow(ctx, `select a.id::text, a.kind, a.name, a.engine, a.workflow, a.ref, a.integration_id::text, a.revision, a.enabled, a.trigger_secret_enc,
		coalesce((select array_agg(sha order by sha) from ops_action_shas s where s.tenant_id = a.tenant_id and s.action_id = a.id), '{}'),
		coalesce(`+integrationTriggerSQL+`, false)
		from ops_actions a left join integrations i on i.tenant_id = a.tenant_id and i.id = a.integration_id where a.id::text = $1`, id).
		Scan(&a.ID, &a.Kind, &a.Name, &a.Engine, &a.Workflow, &a.Ref, &a.IntegrationID, &a.Revision, &a.Enabled, &a.Sealed, &a.Approved, &a.AppTrigger)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.ErrNotFound
	}
	return &a, err
}

func (o *Ops) token(a *opsAction) (string, error) {
	if len(a.Sealed) == 0 {
		return "", nil
	}
	plain, err := o.box.Open(a.Sealed, secretCtx(a.ID))
	if err != nil {
		return "", fmt.Errorf("credenziale di avvio dell'azione %s: %w", a.ID, err)
	}
	return string(plain), nil
}

func (o *Ops) call(tenantID string, a *opsAction, repo string) OpsCall {
	c := OpsCall{TenantID: tenantID, Engine: a.Engine, Repository: repo, Workflow: a.Workflow, Ref: a.Ref, Revision: a.Revision}
	if a.IntegrationID != nil {
		c.IntegrationID = *a.IntegrationID
	}
	return c
}

// actionFor sceglie l'azione del tipo indicato che vale per il servizio: prima quella del motore
// del servizio, poi il motore simulato. Le azioni spente non contano.
func actionFor(ctx context.Context, tx pgx.Tx, kind, provider string) (string, error) {
	var id string
	err := tx.QueryRow(ctx, `select id::text from ops_actions where kind = $1 and enabled
		and ($2 = '' or $2 = 'other' or engine = $2 or engine = 'simulated')
		order by (engine = $2) desc, created_at limit 1`, kind, provider).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	return id, err
}

// servicesFor sono i servizi su cui vale un'azione: con il repository e il motore giusto.
func servicesFor(ctx context.Context, tx pgx.Tx, engineName string, limit int) ([]opsService, error) {
	rows, err := tx.Query(ctx, `select sv.id::text, sv.name, coalesce(sv.repository, ''), coalesce(sv.provider, ''), sv.application_element_id::text
		from services sv where sv.archived_at is null and coalesce(sv.repository, '') <> ''
		  and ($1 = 'simulated' or sv.provider is null or sv.provider = 'other' or sv.provider = $1)
		order by lower(sv.name) limit $2`, engineName, limit)
	if err != nil {
		return nil, err
	}
	out := []opsService{}
	var v opsService
	_, err = pgx.ForEachRow(rows, []any{&v.ID, &v.Name, &v.Repository, &v.Provider, &v.AppID}, func() error { out = append(out, v); return nil })
	return out, err
}

type opsService struct {
	ID, Name, Repository, Provider string
	AppID                          *string
}

// CheckAction legge lo SHA attuale del file per i servizi su cui vale l'azione (al massimo 100)
// e lo ricorda: la sicurezza vede quali contenuti approvare. Solo la sicurezza.
func (o *Ops) CheckAction(ctx context.Context, run TxRunner, tenantID string, actor engine.Actor, id string) (*OpsActionView, error) {
	if !canSecure(actor) {
		return nil, engine.ErrForbidden
	}
	var a *opsAction
	var svcs []opsService
	if err := run(ctx, true, func(tx pgx.Tx) error {
		var err error
		if a, err = o.loadAction(ctx, tx, id); err != nil {
			return err
		}
		svcs, err = servicesFor(ctx, tx, a.Engine, 100)
		return err
	}); err != nil {
		return nil, err
	}
	eng := o.engines[a.Engine]
	type seen struct{ sha, err string }
	res := make([]seen, len(svcs))
	for i, sv := range svcs {
		if eng == nil {
			res[i].err = "motore non disponibile"
			continue
		}
		sha, err := eng.FileSHA(ctx, o.call(tenantID, a, sv.Repository))
		res[i] = seen{sha: strings.ToLower(sha)}
		switch {
		case errors.Is(err, ErrOpsFileMissing):
			res[i] = seen{err: opsFileMissing}
		case err != nil:
			res[i] = seen{err: clip(err.Error(), 500)}
		}
	}
	var out *OpsActionView
	err := run(ctx, false, func(tx pgx.Tx) error {
		now := o.s.now()
		for i, sv := range svcs {
			if err := upsertFileState(ctx, tx, a.ID, sv.ID, res[i].sha, res[i].err, now); err != nil {
				return err
			}
		}
		if err := auditEvent(ctx, tx, actor, "devsecops.ops_check", "ops_action", a.ID, map[string]any{"services": len(svcs)}); err != nil {
			return err
		}
		var err error
		out, err = o.actionView(ctx, tx, a.ID)
		return err
	})
	return out, err
}

func upsertFileState(ctx context.Context, tx pgx.Tx, actionID, serviceID, sha, errText string, at time.Time) error {
	_, err := tx.Exec(ctx, `insert into ops_file_states (tenant_id, action_id, service_id, sha, error, checked_at) values (app_tenant(), $1, $2, $3, $4, $5)
		on conflict (tenant_id, action_id, service_id) do update set sha = case when excluded.error in ('', '`+opsFileMissing+`') then excluded.sha else ops_file_states.sha end,
		error = excluded.error, checked_at = excluded.checked_at`, actionID, serviceID, sha, errText, at)
	return err
}

// ---------------------------------------------------------------------------
// Richieste

// OpsRequestInput è una richiesta: il tipo di azione e riferimenti a oggetti di Regia. Niente
// testo libero: il servizio (id o nome), la vulnerabilità (id), l'ambiente (id o nome).
type OpsRequestInput struct {
	Kind        string `json:"kind"`
	Service     string `json:"service"`
	Finding     string `json:"finding"`
	Environment string `json:"environment"`
	// Update è l'id di un aggiornamento (dependency_updates) in attesa di approvazione: solo per
	// il tipo renovate. Senza, la richiesta è «cerca aggiornamenti» sul servizio. Per close_update e merge_update è la
	// proposta aperta, che si può indicare anche con il suo ramo.
	Update string `json:"update"`
	// Branch è un ramo che Regia conosce: per rerun, close_update, merge_update e, facoltativo, rescan.
	Branch string `json:"branch"`
}

// OpsScope dice da dove arriva la richiesta: dal portale del fornitore, con il suo perimetro.
type OpsScope struct {
	Supplier bool
	Apps     []string
}

// opsTarget è la richiesta risolta sugli oggetti di Regia.
type opsTarget struct {
	kind                         string
	svc                          opsService
	findingID, cve, pkg          string
	envID, envName               string
	production                   bool
	params                       map[string]string
	paramsKey                    string
	via                          string
	actionID                     string
	settings                     OpsSettings
	tenantID                     string
	requestID, code, expectedRef string
	number                       int
	action                       *opsAction
	token                        string
	// renovate: il compito (check o approve) e, per approve, l'aggiornamento e il suo ramo
	// (letto dal database, mai dalla richiesta).
	task, updateID, updateBranch string
	// branch, commit e pull: il ramo letto dal database, per le azioni che ne hanno uno; version: ciò che gira.
	branch, commit, version string
	pull                    int
}

// mayRun dice se l'attore può avviare azioni sull'applicazione: la sicurezza ovunque, il team
// (chi può lavorare le vulnerabilità e fa parte del team owner, o lo guida) sulle sue, il
// fornitore sul suo perimetro.
func mayRun(ctx context.Context, tx pgx.Tx, actor engine.Actor, scope OpsScope, appID *string) (string, bool, error) {
	if scope.Supplier {
		return "supplier", appID != nil && slices.Contains(scope.Apps, *appID), nil
	}
	if canSecure(actor) {
		return "security", true, nil
	}
	if !canAct(actor) || appID == nil || actor.MemberID == "" {
		return "", false, nil
	}
	var ok bool
	err := tx.QueryRow(ctx, `select exists (select 1 from ext_application a join org_units t on t.tenant_id = a.tenant_id and t.id = a.owner_team_id
		where a.element_id = $1::uuid and (t.manager_id = $2::uuid or exists (select 1 from unit_members tm where tm.tenant_id = t.tenant_id and tm.unit_id = t.id
		  and tm.member_id = $2::uuid and (tm.valid_to is null or tm.valid_to >= current_date))))`, *appID, actor.MemberID).Scan(&ok)
	return "team", ok, err
}

// resolve trasforma la richiesta in oggetti di Regia e controlla chi può.
func (o *Ops) resolve(ctx context.Context, tx pgx.Tx, actor engine.Actor, scope OpsScope, in OpsRequestInput) (*opsTarget, error) {
	t := &opsTarget{kind: strings.TrimSpace(in.Kind), params: map[string]string{}}
	if !slices.Contains(OpsKinds, t.kind) {
		return nil, engine.InvalidValue("kind", "azione non valida (%s)", strings.Join(OpsKinds, ", "))
	}
	svcRef := strings.TrimSpace(in.Service)
	if scope.Supplier && !slices.Contains(opsSupplier, t.kind) { // le altre le muovono il team e la sicurezza
		return nil, engine.ErrNotFound
	}
	if t.kind == OpsRenovate {
		var err error
		if svcRef, err = o.resolveRenovate(ctx, tx, t, svcRef, strings.TrimSpace(in.Update)); err != nil {
			return nil, err
		}
	}
	if t.kind == OpsPrepareFix {
		fid := strings.TrimSpace(in.Finding)
		if fid == "" {
			return nil, engine.Required("finding", "indica la vulnerabilità da correggere")
		}
		var stage, svcID string
		err := tx.QueryRow(ctx, `select f.id::text, coalesce(f.service_id::text, ''), f.cve, coalesce(f.package, ''), f.stage from findings f where f.id::text = $1`, fid).
			Scan(&t.findingID, &svcID, &t.cve, &t.pkg, &stage)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, engine.ErrNotFound
		}
		if err != nil {
			return nil, err
		}
		if svcID == "" {
			// Un rilievo inserito a mano non ha un repository su cui aprire la correzione.
			return nil, engine.InvalidCode("validation.devsecops.manual_no_fix", "finding", "un rilievo inserito a mano non ha un servizio: la correzione non si prepara da qui")
		}
		if svcRef != "" && svcRef != svcID {
			return nil, engine.InvalidValue("service", "la vulnerabilità è di un altro servizio")
		}
		svcRef = svcID
		if !slices.Contains([]string{"open", "taken", "in_progress"}, stage) {
			return nil, engine.InvalidCode("validation.devsecops.ops_finding_closed", "finding", "la vulnerabilità non è da correggere")
		}
		t.params["finding"], t.params["cve"], t.params["package"] = t.findingID, t.cve, t.pkg
	}
	if svcRef == "" {
		return nil, engine.Required("service", "indica il servizio")
	}
	var archived bool
	err := tx.QueryRow(ctx, `select id::text, name, coalesce(repository, ''), coalesce(provider, ''), application_element_id::text, archived_at is not null from services
		where id::text = $1 or lower(name) = lower($1) order by id::text = $1 desc limit 1`, svcRef).
		Scan(&t.svc.ID, &t.svc.Name, &t.svc.Repository, &t.svc.Provider, &t.svc.AppID, &archived)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if archived {
		return nil, engine.InvalidCode("validation.devsecops.service_archived", "service", "il servizio %s è archiviato: ripristinalo in configurazione per avviare azioni", t.svc.Name)
	}
	via, ok, err := mayRun(ctx, tx, actor, scope, t.svc.AppID)
	if err == nil && slices.Contains(opsGuarded, t.kind) {
		via, ok, err = mayMerge(ctx, tx, actor, t.svc.AppID)
	}
	if err != nil {
		return nil, err
	}
	if !ok {
		if scope.Supplier {
			return nil, engine.ErrNotFound
		}
		return nil, engine.ErrForbidden
	}
	t.via = via
	t.params["service"] = t.svc.ID
	if err := o.resolveBranch(ctx, tx, t, strings.TrimSpace(in.Branch), strings.TrimSpace(in.Update)); err != nil {
		return nil, err
	}
	if env := strings.TrimSpace(in.Environment); env != "" {
		var isProd bool
		err := tx.QueryRow(ctx, "select id::text, name, is_production from environments where id::text = $1 or lower(name) = lower($1) order by id::text = $1 desc limit 1", env).
			Scan(&t.envID, &t.envName, &isProd)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, engine.NotFound("environment", "", "ambiente sconosciuto")
		}
		if err != nil {
			return nil, err
		}
		st, err := loadSettings(ctx, tx)
		if err != nil {
			return nil, err
		}
		t.production = isProd || st.isProduction(t.envName)
		t.params["environment"] = t.envID
	}
	if t.kind == OpsRemoveEnv {
		if t.envID == "" {
			return nil, engine.Required("environment", "indica l'ambiente da spegnere")
		}
		if err := tx.QueryRow(ctx, `select coalesce((select d.version from environments e join deployments_live d on d.tenant_id = e.tenant_id and d.environment_id = e.id
			where e.id::text = $1 and e.temporary and d.service_id::text = $2 order by d.started_at desc limit 1), '')`, t.envID, t.svc.ID).Scan(&t.version); err != nil {
			return nil, err
		}
		if t.version == "" && !t.production { // per la produzione il rifiuto è quello di tutte le azioni, e resta scritto
			return nil, engine.InvalidCode("validation.devsecops.ops_not_temporary", "environment", "si spengono da qui solo gli ambienti temporanei del servizio")
		}
	}
	keys := make([]string, 0, len(t.params))
	for k := range t.params {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var sb strings.Builder
	for _, k := range keys {
		// «Prepara la correzione» vale per la CVE e il pacchetto di un servizio, non per la singola riga:
		// la stessa correzione chiesta da un'altra riga (altro strato, altra versione) non ne avvia una seconda.
		if t.kind == OpsPrepareFix && k == "finding" {
			continue
		}
		sb.WriteString(k + "=" + t.params[k] + ";")
	}
	t.paramsKey = sb.String()
	return t, nil
}

// mayMerge è il permesso a parte: il responsabile del team che ha l'applicazione, chi gestisce i rilasci,
// l'amministratore.
func mayMerge(ctx context.Context, tx pgx.Tx, actor engine.Actor, appID *string) (string, bool, error) {
	if actor.Has(rbac.TenantAdmin) || actor.Has(rbac.ReleaseManage) {
		return "release", true, nil
	}
	if appID == nil || actor.MemberID == "" {
		return "", false, nil
	}
	var ok bool
	err := tx.QueryRow(ctx, `select exists (select 1 from ext_application a join org_units t on t.tenant_id = a.tenant_id and t.id = a.owner_team_id
		where a.element_id = $1::uuid and t.manager_id = $2::uuid)`, *appID, actor.MemberID).Scan(&ok)
	return "team", ok, err
}

// resolveBranch legge dal database il ramo delle azioni che ne hanno uno: alla pipeline arriva quello, mai il
// testo della richiesta.
func (o *Ops) resolveBranch(ctx context.Context, tx pgx.Tx, t *opsTarget, branch, update string) error {
	switch t.kind {
	case OpsRescan:
		if branch == "" {
			return nil
		}
	case OpsRebuild:
		return tx.QueryRow(ctx, `select coalesce((select run.version from (`+envRunningSQL("d.service_id = $1::uuid")+`) run order by run.is_production desc, run.started_at limit 1), '')`, t.svc.ID).Scan(&t.version)
	case OpsRerun, OpsCloseUpdate, OpsMergeUpdate:
		if update != "" {
			err := tx.QueryRow(ctx, "select id::text, ref from dependency_updates where id::text = $1 and service_id = $2::uuid and closed_at is null", update, t.svc.ID).Scan(&t.updateID, &branch)
			if errors.Is(err, pgx.ErrNoRows) {
				return engine.InvalidCode("validation.devsecops.ops_update_closed", "update", "l'aggiornamento è chiuso")
			}
			if err != nil {
				return err
			}
		}
		if branch == "" {
			return engine.Required("branch", "indica il ramo")
		}
	default:
		return nil
	}
	var state, kind string
	err := tx.QueryRow(ctx, "select ref, commit, state, kind, coalesce(number, 0) from branches where service_id = $1::uuid and ref = $2", t.svc.ID, cleanRef(branch)).
		Scan(&t.branch, &t.commit, &state, &kind, &t.pull)
	if errors.Is(err, pgx.ErrNoRows) {
		return engine.NotFound("branch", "", "ramo sconosciuto")
	}
	if err != nil {
		return err
	}
	if !renovateBranchRe.MatchString(t.branch) || strings.Contains(t.branch, "..") {
		return engine.InvalidCode("validation.devsecops.ops_update_branch", "branch", "il nome del ramo non è valido")
	}
	t.params["branch"] = t.branch
	if state != "open" && state != "draft" {
		return engine.InvalidCode("validation.devsecops.ops_update_closed", "branch", "il ramo è già unito o chiuso")
	}
	if t.kind != OpsCloseUpdate && t.kind != OpsMergeUpdate {
		return nil
	}
	if kind != "pull_request" {
		return engine.InvalidCode("validation.devsecops.ops_no_pull", "branch", "su questo ramo non c'è una pull request aperta")
	}
	if t.kind == OpsCloseUpdate {
		return nil
	}
	// Si unisce solo ciò che ha i controlli riusciti sull'ultimo commit che Regia conosce.
	t.params["commit"] = t.commit
	var passed bool
	if err := tx.QueryRow(ctx, `select coalesce(bool_and(c.verdict = 'passed'), false) from check_runs c where c.service_id = $1::uuid and $2 <> ''
		and lower(left(c.commit, least(length(c.commit), length($2)))) = lower(left($2, least(length(c.commit), length($2))))`, t.svc.ID, t.commit).Scan(&passed); err != nil {
		return err
	}
	if !passed || state == "draft" {
		return engine.InvalidCode("validation.devsecops.ops_checks_not_passed", "branch", "si unisce solo una proposta pronta, con i controlli riusciti sull'ultimo commit")
	}
	return nil
}

// Ready dice quali azioni chi guarda può chiedere adesso, servizio per servizio: i pannelli mostrano il pulsante
// solo dove funziona, e altrove il collegamento alla piattaforma.
func (o *Ops) Ready(ctx context.Context, tx pgx.Tx, actor engine.Actor) (map[string][]string, error) {
	if !actor.Has(PermRead) {
		return nil, engine.ErrForbidden
	}
	rows, err := tx.Query(ctx, `select sv.id::text, a.kind, a.engine,
			exists (select 1 from ext_application x join org_units t on t.tenant_id = x.tenant_id and t.id = x.owner_team_id
				where x.element_id = sv.application_element_id and t.manager_id = $1::uuid),
			exists (select 1 from ext_application x join unit_members tm on tm.tenant_id = x.tenant_id and tm.unit_id = x.owner_team_id
				where x.element_id = sv.application_element_id and tm.member_id = $1::uuid and (tm.valid_to is null or tm.valid_to >= current_date))
		from services sv join lateral (
			select distinct on (a.kind) a.* from ops_actions a where a.enabled and (coalesce(sv.provider, '') in ('', 'other') or a.engine in (sv.provider, 'simulated'))
			order by a.kind, (a.engine = sv.provider) desc nulls last, a.created_at) a on true
		left join integrations i on i.tenant_id = a.tenant_id and i.id = a.integration_id
		left join ops_file_states fs on fs.action_id = a.id and fs.service_id = sv.id
		where sv.archived_at is null and coalesce(sv.repository, '') <> '' and (a.trigger_secret_enc is not null or coalesce(`+integrationTriggerSQL+`, false))
		  and exists (select 1 from ops_action_shas s where s.action_id = a.id and (coalesce(fs.sha, '') = '' or s.sha = fs.sha)) and coalesce(fs.error, '') <> '`+opsFileMissing+`'
		order by sv.id, a.kind`, sqlval.NullableTrim(actor.MemberID))
	if err != nil {
		return nil, err
	}
	out := map[string][]string{}
	var sid, kind, eng string
	var lead, member bool
	_, err = pgx.ForEachRow(rows, []any{&sid, &kind, &eng, &lead, &member}, func() error {
		ok := canSecure(actor) || canAct(actor) && (lead || member)
		if slices.Contains(opsGuarded, kind) {
			ok = lead || actor.Has(rbac.TenantAdmin) || actor.Has(rbac.ReleaseManage)
		}
		if ok && o.engines[eng] != nil {
			out[sid] = append(out[sid], kind)
		}
		return nil
	})
	return out, err
}

// renovateBranchRe è il ramo di Renovate come arriva al workflow: prudente, senza spazi né
// caratteri della shell.
var renovateBranchRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._/-]{0,199}$`)

// resolveRenovate risolve il tipo renovate: senza aggiornamento è «cerca aggiornamenti» sul servizio
// (che è obbligatorio); con l'aggiornamento è «chiedi la proposta»: deve essere aperto e in attesa
// di approvazione, il servizio si ricava da lì e il ramo viene dal database. Restituisce il servizio.
//
// La regola «mai produzione» riguarda l'ambiente della richiesta, che qui non c'è: un repository
// infrastrutturale è per natura di produzione, ma chiedere a Renovate di proporre non tocca la
// produzione (apre al più una pull request, che passa dalle revisioni e dal cancello di rilascio).
func (o *Ops) resolveRenovate(ctx context.Context, tx pgx.Tx, t *opsTarget, svcRef, updateRef string) (string, error) {
	if updateRef == "" {
		if svcRef == "" {
			return "", engine.Required("service", "indica il servizio")
		}
		t.task = renovateCheck
		t.params["task"] = renovateCheck
		return svcRef, nil
	}
	var svcID, state string
	var closed bool
	err := tx.QueryRow(ctx, `select id::text, service_id::text, ref, state, closed_at is not null from dependency_updates where id::text = $1`, updateRef).
		Scan(&t.updateID, &svcID, &t.updateBranch, &state, &closed)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", engine.NotFound("update", "", "aggiornamento sconosciuto")
	}
	if err != nil {
		return "", err
	}
	if svcRef != "" && svcRef != svcID {
		var same bool
		if err := tx.QueryRow(ctx, "select exists (select 1 from services where id::text = $1 and lower(name) = lower($2))", svcID, svcRef).Scan(&same); err != nil {
			return "", err
		}
		if !same {
			return "", engine.InvalidValue("service", "l'aggiornamento è di un altro servizio")
		}
	}
	switch {
	case closed:
		return "", engine.InvalidCode("validation.devsecops.ops_update_closed", "update", "l'aggiornamento è chiuso")
	case state != "pending_approval":
		return "", engine.InvalidCode("validation.devsecops.ops_update_not_pending", "update", "l'aggiornamento non è in attesa di approvazione")
	case !renovateBranchRe.MatchString(t.updateBranch) || strings.Contains(t.updateBranch, ".."):
		return "", engine.InvalidCode("validation.devsecops.ops_update_branch", "update", "il ramo dell'aggiornamento non è valido")
	}
	t.task = renovateApprove
	t.params["task"], t.params["update"] = renovateApprove, t.updateID
	return svcID, nil
}

// RequestOperation registra e avvia una richiesta. Restituisce la richiesta (nuova o quella
// uguale già in corso: Deduplicated) oppure l'errore: le richieste respinte (produzione,
// limite, file cambiato) restano salvate e l'errore lo dice.
func (o *Ops) RequestOperation(ctx context.Context, run TxRunner, tenantID string, actor engine.Actor, scope OpsScope, in OpsRequestInput) (*OpItem, error) {
	var t *opsTarget
	var existing *OpItem
	var rejected error
	// 1. Registrazione: controlli, idempotenza, limiti.
	err := run(ctx, false, func(tx pgx.Tx) error {
		var err error
		if t, err = o.resolve(ctx, tx, actor, scope, in); err != nil {
			return err
		}
		t.tenantID = tenantID
		if t.actionID, err = actionFor(ctx, tx, t.kind, t.svc.Provider); err != nil {
			return err
		}
		if t.actionID == "" || t.svc.Repository == "" {
			return engine.InvalidCode("validation.devsecops.ops_no_action", "kind", "nessuna azione consentita di questo tipo per il servizio")
		}
		if t.action, err = o.loadAction(ctx, tx, t.actionID); err != nil {
			return err
		}
		if !t.action.canTrigger() {
			return engine.InvalidCode("validation.devsecops.ops_read_only", "kind", "Regia qui può solo leggere: manca la credenziale per avviare")
		}
		if len(t.action.Approved) == 0 {
			return engine.InvalidCode("validation.devsecops.ops_not_approved", "kind", "la sicurezza non ha ancora approvato il file di questa azione")
		}
		if err := lock(ctx, tx, "dso/ops/"+t.svc.ID); err != nil {
			return err
		}
		if t.settings, err = loadOpsSettings(ctx, tx); err != nil {
			return err
		}
		now := o.s.now()
		if t.production {
			rejected = engine.InvalidCode("validation.devsecops.ops_production", "environment", "la produzione passa solo dal cancello di rilascio")
			return o.insertRequest(ctx, tx, actor, t, "rejected", "production", "La produzione passa solo dal cancello di rilascio.", now)
		}
		// Idempotenza: la stessa richiesta in corso, o riuscita da poco, si restituisce.
		var exID string
		err = tx.QueryRow(ctx, `select id::text from ops_requests where service_id = $1 and kind = $2 and params_key = $3
			and ((status in ('checking','running') and updated_at > $4::timestamptz - make_interval(hours => $5))
			  or (status = 'succeeded' and created_at > $4::timestamptz - make_interval(mins => $6)))
			order by created_at desc limit 1`, t.svc.ID, t.kind, t.paramsKey, now, opsStaleHours, t.settings.WindowMinutes).Scan(&exID)
		if err == nil {
			existing, err = o.item(ctx, tx, exID)
			if existing != nil {
				existing.Deduplicated = true
			}
			return err
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		// Limiti di frequenza: contano le richieste avviate o in corso dell'ultima ora.
		if err := lock(ctx, tx, "dso/ops-rate"); err != nil {
			return err
		}
		var perSvc, perTenant int
		if err := tx.QueryRow(ctx, `select count(*) filter (where service_id = $1), count(*) from ops_requests
			where created_at > $2::timestamptz - interval '1 hour' and status not in ('rejected','blocked')`, t.svc.ID, now).Scan(&perSvc, &perTenant); err != nil {
			return err
		}
		switch {
		case perSvc >= t.settings.PerServiceHour:
			rejected = engine.InvalidParams("validation.devsecops.ops_rate_service", "service", map[string]any{"max": t.settings.PerServiceHour},
				"al massimo %d richieste all'ora per questo servizio: riprova più tardi", t.settings.PerServiceHour)
			return o.insertRequest(ctx, tx, actor, t, "rejected", "rate_service", fmt.Sprintf("Limite di %d richieste all'ora per il servizio.", t.settings.PerServiceHour), now)
		case perTenant >= t.settings.PerTenantHour:
			rejected = engine.InvalidParams("validation.devsecops.ops_rate_tenant", "service", map[string]any{"max": t.settings.PerTenantHour},
				"al massimo %d richieste all'ora per l'organizzazione: riprova più tardi", t.settings.PerTenantHour)
			return o.insertRequest(ctx, tx, actor, t, "rejected", "rate_tenant", fmt.Sprintf("Limite di %d richieste all'ora per l'organizzazione.", t.settings.PerTenantHour), now)
		}
		if t.token, err = o.token(t.action); err != nil {
			return err
		}
		return o.insertRequest(ctx, tx, actor, t, "checking", "", "", now)
	})
	if err != nil {
		return nil, err
	}
	if existing != nil {
		return existing, nil
	}
	if rejected != nil {
		return nil, withOperation(rejected, t.code)
	}
	// 2. Lo SHA del file e l'avvio, fuori dalla transazione.
	eng := o.engines[t.action.Engine]
	c := o.call(tenantID, t.action, t.svc.Repository)
	status, reason, detail, sha := "running", "", "", ""
	var runRes OpsRun
	if eng == nil {
		status, reason, detail = "failed", "engine_error", "Motore non disponibile."
	} else if s, err := eng.FileSHA(ctx, c); err != nil {
		status, reason, detail = "failed", "engine_error", "Lettura del file non riuscita: "+clip(err.Error(), 1500)
	} else {
		sha = strings.ToLower(s)
		if !slices.Contains(t.action.Approved, sha) {
			status, reason, detail = "blocked", "sha_changed", "Il file del workflow è cambiato: la sicurezza deve riapprovarlo."
			rejected = engine.InvalidParams("validation.devsecops.ops_sha_changed", "kind", nil, "il file del workflow è cambiato: la sicurezza deve riapprovarlo")
		} else {
			c.Token = t.token
			c.Inputs = opsInputs(t)
			if runRes, err = eng.Dispatch(ctx, c); err != nil {
				status, reason, detail = "failed", "engine_error", "Avvio non riuscito: "+clip(err.Error(), 1500)
			}
		}
	}
	// 3. L'esito.
	var out *OpItem
	err = run(ctx, false, func(tx pgx.Tx) error {
		now := o.s.now()
		var fin any
		if status != "running" {
			fin = now
		}
		if _, err := tx.Exec(ctx, `update ops_requests set status = $2, reason = $3, detail = $4, sha = $5, run_id = $6, run_url = $7, updated_at = $8, finished_at = $9
			where id = $1`, t.requestID, status, reason, detail, sha, clip(runRes.ID, 200), sqlval.NullableTrim(cleanURL(runRes.URL)), now, fin); err != nil {
			return err
		}
		if sha != "" {
			if err := upsertFileState(ctx, tx, t.action.ID, t.svc.ID, sha, "", now); err != nil {
				return err
			}
		}
		if err := auditEvent(ctx, tx, actor, "devsecops.ops_request", "ops_request", t.requestID, map[string]any{"number": t.number, "kind": t.kind,
			"action": t.action.Name, "service": t.svc.Name, "params": t.params, "status": status, "reason": reason, "sha": sha, "via": t.via}); err != nil {
			return err
		}
		var err error
		out, err = o.item(ctx, tx, t.requestID)
		return err
	})
	if err != nil {
		return nil, err
	}
	if rejected != nil {
		return nil, withOperation(rejected, t.code)
	}
	return out, nil
}

// withOperation aggiunge ai parametri dell'errore il codice della richiesta salvata (OP-n).
func withOperation(err error, code string) error {
	var ve *engine.ValidationError
	if errors.As(err, &ve) && code != "" {
		p := map[string]any{"operation": code}
		for k, v := range ve.Params {
			p[k] = v
		}
		ve.Params = p
	}
	return err
}

// insertRequest salva la richiesta con il suo numero; le respinte vanno anche nel registro.
func (o *Ops) insertRequest(ctx context.Context, tx pgx.Tx, actor engine.Actor, t *opsTarget, status, reason, detail string, now time.Time) error {
	if err := lock(ctx, tx, "dso/ops-number"); err != nil {
		return err
	}
	if err := tx.QueryRow(ctx, "select coalesce(max(number), 0) + 1 from ops_requests").Scan(&t.number); err != nil {
		return err
	}
	t.requestID, t.code = db.NewID(), fmt.Sprintf("OP-%d", t.number)
	if t.kind == OpsPrepareFix {
		t.expectedRef = fmt.Sprintf("regia/op-%d", t.number)
	}
	params, _ := json.Marshal(t.params)
	var fin any
	if status == "rejected" {
		fin = now
	}
	if _, err := tx.Exec(ctx, `insert into ops_requests (tenant_id, id, number, action_id, kind, service_id, application_element_id, finding_id, cve, package,
		environment_id, environment, params, params_key, status, reason, detail, engine, expected_ref, requested_by, via, created_at, updated_at, finished_at,
		dependency_update_id)
		values (app_tenant(), $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20, $21, $21, $22, $23)`,
		t.requestID, t.number, sqlval.NullableTrim(t.actionID), t.kind, t.svc.ID, t.svc.AppID, sqlval.NullableTrim(t.findingID), t.cve, t.pkg, sqlval.NullableTrim(t.envID), t.envName,
		params, t.paramsKey, status, reason, detail, t.action.Engine, t.expectedRef, sqlval.NullableTrim(actor.MemberID), t.via, now, fin, sqlval.NullableTrim(t.updateID)); err != nil {
		return err
	}
	if status == "rejected" {
		return auditEvent(ctx, tx, actor, "devsecops.ops_request", "ops_request", t.requestID, map[string]any{"number": t.number, "kind": t.kind,
			"action": t.action.Name, "service": t.svc.Name, "params": t.params, "status": status, "reason": reason, "via": t.via})
	}
	return nil
}

// opsInputs sono gli input del workflow: il codice della richiesta e i dati presi da Regia.
func opsInputs(t *opsTarget) map[string]string {
	in := map[string]string{"regia_operation": t.code}
	if t.kind == OpsPrepareFix {
		in["cve"], in["package"], in["fix_branch"] = t.cve, t.pkg, t.expectedRef
	}
	if t.kind == OpsRenovate {
		in["task"] = t.task
		if t.task == renovateApprove {
			in["update_branch"] = t.updateBranch
		}
	}
	if t.envName != "" {
		in["environment"] = t.envName
	}
	if t.branch != "" {
		in["branch"] = t.branch
	}
	if t.kind == OpsRerun || t.kind == OpsMergeUpdate {
		in["commit"] = t.commit
	}
	if t.pull > 0 && (t.kind == OpsCloseUpdate || t.kind == OpsMergeUpdate) {
		in["pull_request"] = strconv.Itoa(t.pull)
	}
	if t.version != "" {
		in["version"] = t.version
	}
	return in
}

// ---------------------------------------------------------------------------
// Stato dell'esecuzione: dal CI e dai resoconti delle correzioni

// OpsStatusInput è lo stato che il CI manda per una richiesta.
type OpsStatusInput struct {
	Status string `json:"status"` // running, succeeded, failed
	URL    string `json:"url"`
	Detail string `json:"detail"`
}

// ReportStatus aggiorna lo stato di una richiesta avviata (rotta del CI, devsecops.write).
// Uno stato finale non cambia più; ripetere lo stesso stato non fa nulla.
func (o *Ops) ReportStatus(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string, in OpsStatusInput) (*OpItem, error) {
	st := strings.ToLower(strings.TrimSpace(in.Status))
	if st != "running" && st != "succeeded" && st != "failed" {
		return nil, engine.InvalidValue("status", "stato non valido (running, succeeded, failed)")
	}
	var id, cur string
	err := tx.QueryRow(ctx, `select id::text, status from ops_requests where id::text = $1 or ('OP-' || number) = upper($1) for update`, strings.TrimSpace(ref)).Scan(&id, &cur)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if cur != "running" && cur != "checking" {
		if cur == st {
			return o.item(ctx, tx, id)
		}
		return nil, engine.InvalidCode("validation.devsecops.ops_closed", "status", "la richiesta è già chiusa")
	}
	now := o.s.now()
	reason, fin := "", any(nil)
	if st != "running" {
		fin = now
	}
	if st == "failed" {
		reason = "ci"
	}
	if _, err := tx.Exec(ctx, `update ops_requests set status = $2, reason = $3, detail = coalesce(nullif($4, ''), detail),
		run_url = coalesce($5, run_url), updated_at = $6, finished_at = $7 where id = $1`,
		id, st, reason, clip(in.Detail, 2000), sqlval.NullableTrim(cleanURL(in.URL)), now, fin); err != nil {
		return nil, err
	}
	if err := auditEvent(ctx, tx, actor, "devsecops.ops_status", "ops_request", id, map[string]any{"status": st, "from": cur}); err != nil {
		return nil, err
	}
	return o.item(ctx, tx, id)
}

// linkFixAttempt collega un resoconto del correttore alla richiesta che l'ha avviato: stesso
// servizio e ref (o ramo) uguale a quello passato al correttore. Il contratto del resoconto
// non cambia. La richiesta si chiude con l'esito del tentativo.
func linkFixAttempt(ctx context.Context, tx pgx.Tx, serviceID, ref, branch, attemptID, attemptStatus string, at time.Time) error {
	refs := []string{strings.ToLower(ref)}
	if b := strings.ToLower(strings.TrimSpace(branch)); b != "" && b != refs[0] {
		refs = append(refs, b)
	}
	status := "succeeded"
	if attemptStatus == "failed" || attemptStatus == "abandoned" {
		status = "failed"
	}
	_, err := tx.Exec(ctx, `update ops_requests set fix_attempt_id = $3::uuid,
		status = case when status in ('checking','running') then $4 else status end,
		reason = case when status in ('checking','running') and $4 = 'failed' then 'ci' else reason end,
		finished_at = case when status in ('checking','running') then $5 else finished_at end,
		updated_at = greatest(updated_at, $5)
		where service_id = $1 and kind = 'prepare_fix' and expected_ref <> '' and lower(expected_ref) = any($2::text[])
		  and (fix_attempt_id is null or fix_attempt_id = $3::uuid)`, serviceID, refs, attemptID, status, at)
	return err
}

func isUnique(err error) bool {
	var pe *pgconn.PgError
	return errors.As(err, &pe) && pe.Code == "23505"
}

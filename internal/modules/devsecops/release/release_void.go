package release

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/core"
	"regia/internal/modules/devsecops/internal/releasesql"
	"regia/internal/modules/devsecops/plan"
	"regia/internal/platform/audit"
	"regia/internal/platform/sqlval"
)

// Correggere un rilascio già uscito:
//   - «Collega un change» / «Cambia»: il change di un rilascio arrivato senza (o con quello sbagliato) si scrive
//     qui, senza rifare il rilascio. Cambia releases.change_id e il change dei deploy della stessa versione (è ciò
//     che legge la vista release_changes) e quello del piano agganciato. Le decisioni del gate già prese restano
//     com'erano: sono un fatto di quel giorno.
//   - «Annulla questa registrazione»: solo per un rilascio dichiarato a mano (plans_manual.go). Il rilascio resta
//     in archivio, segnato con chi l'ha annullato e perché; il deploy che la registrazione aveva scritto sparisce
//     e il piano torna «pianificato».

// ReleaseChangeInput: il change (id dell'elemento CHG-n o numero esterno) e, se serve, la richiesta.
type ReleaseChangeInput struct {
	Change  string `json:"change"`
	Request string `json:"request"`
}

type relRow struct {
	id, serviceID, version, env, appID string
	changeID                           *string
	production, voided, manual         bool
}

// releaseRowOf trova il rilascio dall'id suo o da quello del suo piano.
func releaseRowOf(ctx context.Context, tx pgx.Tx, id string) (*relRow, error) {
	if !engine.IsUUID(id) {
		return nil, engine.ErrNotFound
	}
	if err := plan.TargetReadable(ctx, tx, id); err != nil {
		return nil, err
	}
	row, err := releasesql.New(tx).ReleaseRowOf(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.ErrNotFound
	}
	return &relRow{id: row.RID, serviceID: row.ServiceID, version: row.Version, env: row.Environment, appID: row.ApplicationID, changeID: row.ChangeID,
		production: row.Production, voided: row.Voided, manual: row.Manual}, err
}

// SetReleaseChange scrive il change (e la richiesta) di un rilascio già uscito.
func (s *Service) SetReleaseChange(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, in ReleaseChangeInput) (*ReleaseDetail, error) {
	if !plan.CanManageReleases(actor) {
		return nil, engine.ErrForbidden
	}
	rel, err := releaseRowOf(ctx, tx, id)
	if err != nil {
		return nil, err
	}
	if err := core.Lock(ctx, tx, "dso/release-change/"+rel.id); err != nil {
		return nil, err
	}
	if err := checkReleaseChangeAllowed(ctx, tx, rel, in); err != nil {
		return nil, err
	}
	st, err := core.LoadSettings(ctx, tx)
	if err != nil {
		return nil, err
	}
	changeID, number, err := s.PlanChangeOf(ctx, tx, actor, in.Change, in.Request, rel.appID, st)
	if err != nil {
		return nil, err
	}
	var before string
	if rel.changeID != nil {
		// Un numero che non si legge non impedisce di scrivere il nuovo change.
		before, _ = releasesql.New(tx).ChangeNumberOf(ctx, *rel.changeID)
	}
	if rel.changeID != nil && *rel.changeID == changeID {
		return s.ReleaseDetailOf(ctx, tx, actor, id)
	}
	if err := s.writeReleaseChange(ctx, tx, actor, rel, changeID, number, before); err != nil {
		return nil, err
	}
	return s.ReleaseDetailOf(ctx, tx, actor, id)
}

func checkReleaseChangeAllowed(ctx context.Context, tx pgx.Tx, rel *relRow, in ReleaseChangeInput) error {
	if rel.voided {
		return engine.InvalidCode("validation.devsecops.release_voided", "release", "la registrazione di questo rilascio è stata annullata")
	}
	inAsset, err := releasesql.New(tx).ReleaseInAsset(ctx, rel.id)
	if err != nil {
		return err
	}
	if inAsset {
		return engine.InvalidCode("validation.devsecops.plan_in_asset", "plan",
			"questo rilascio fa parte del rilascio di un asset: il change si cambia dal rilascio dell'asset")
	}
	if strings.TrimSpace(in.Change) == "" && strings.TrimSpace(in.Request) == "" {
		return engine.Required("change", "indica il change da collegare al rilascio")
	}
	return nil
}

// writeReleaseChange scrive il nuovo change su rilascio, deploy e piani, lo
// registra e avvisa il change.
func (s *Service) writeReleaseChange(ctx context.Context, tx pgx.Tx, actor engine.Actor, rel *relRow, changeID, number, before string) error {
	q := releasesql.New(tx)
	if err := q.SetReleaseChange(ctx, releasesql.SetReleaseChangeParams{ID: rel.id, ChangeID: changeID, ChangeNumber: number}); err != nil {
		return err
	}
	// I deploy della stessa versione portano lo stesso change (release_changes legge anche quelli).
	if err := q.SetReleaseDeploymentsChange(ctx, releasesql.SetReleaseDeploymentsChangeParams{ReleaseID: rel.id, ChangeID: changeID}); err != nil {
		return err
	}
	if err := q.SetReleasePlansChange(ctx, releasesql.SetReleasePlansChangeParams{ReleaseID: rel.id, ChangeID: changeID}); err != nil {
		return err
	}
	if err := releaseAuditPayload(ctx, tx, actor, "devsecops.release.change", "release", rel.id,
		releaseChangeAudit{From: before, To: number, Version: rel.version, Environment: rel.env}); err != nil {
		return err
	}
	// Il rilascio ora c'è: l'elemento del change annota l'origine e, se è in produzione, il change va avanti.
	if err := s.Eng.Emit(ctx, tx, plan.EventChange, changeID); err != nil {
		return err
	}
	if rel.production {
		if err := s.Eng.Emit(ctx, tx, plan.EventChangeInProduction, changeID); err != nil {
			return err
		}
	}
	return nil
}

// VoidRelease annulla la registrazione a mano di un rilascio (con il motivo) e rimette il piano «pianificato».
// Restituisce il dettaglio del piano, se c'è, altrimenti quello del rilascio.
func (s *Service) VoidRelease(ctx context.Context, tx pgx.Tx, actor engine.Actor, id, reason string) (*ReleaseDetail, error) {
	if !plan.CanManageReleases(actor) {
		return nil, engine.ErrForbidden
	}
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return nil, engine.InvalidCode("validation.reason_required", "reason", "serve una motivazione")
	}
	if len([]rune(reason)) > 1000 {
		return nil, engine.TooLong("reason", 1000, "il motivo è troppo lungo (al massimo 1000 caratteri)")
	}
	rel, err := releaseRowOf(ctx, tx, id)
	if err != nil {
		return nil, err
	}
	if err := core.Lock(ctx, tx, "dso/rel/"+rel.serviceID); err != nil {
		return nil, err
	}
	if !rel.manual {
		return nil, engine.InvalidCode("validation.devsecops.release_not_manual", "release",
			"si annulla solo un rilascio registrato a mano: questo è arrivato da una pipeline")
	}
	if rel.voided {
		return nil, engine.InvalidCode("validation.devsecops.release_voided", "release", "la registrazione di questo rilascio è già annullata")
	}
	number := ""
	if rel.changeID != nil {
		number, _ = releasesql.New(tx).ChangeNumberOf(ctx, *rel.changeID)
	}
	q := releasesql.New(tx)
	if err := q.WithdrawRelease(ctx, releasesql.WithdrawReleaseParams{ID: rel.id, WithdrawnBy: sqlval.OptionalString(actor.MemberID), Reason: reason}); err != nil {
		return nil, err
	}
	if err := q.DeleteReleaseDeployments(ctx, rel.id); err != nil {
		return nil, err
	}
	var planID *string
	reopened, err := q.ReopenReleasePlan(ctx, rel.id)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	if err == nil {
		planID = &reopened
	}
	if err := s.RefreshFindings(ctx, tx, rel.serviceID); err != nil {
		return nil, err
	}
	if err := releaseAuditPayload(ctx, tx, actor, "devsecops.release.void", "release", rel.id,
		ReleaseVoidAudit{Plan: sqlval.Deref(planID), Version: rel.version, Environment: rel.env, Change: number, Reason: reason}); err != nil {
		return nil, err
	}
	if planID != nil {
		return s.ReleaseDetailOf(ctx, tx, actor, *planID)
	}
	return s.ReleaseDetailOf(ctx, tx, actor, rel.id)
}

// ---------------------------------------------------------------------------
// Dati tipizzati degli eventi di registro dei rilasci

// releaseAuditPayload registra nel registro un evento con i dati tipizzati dell'azione. Le chiavi dei tipi
// qui sotto sono quelle lette dalle schermate della storia: non cambiano.
func releaseAuditPayload(ctx context.Context, tx pgx.Tx, actor engine.Actor, action, entityType, id string, payload any) error {
	return audit.AppendPayload(ctx, tx, audit.Event{Action: action, EntityType: entityType, EntityID: id,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, payload)
}

type artifactProofAudit struct {
	Service string `json:"service"`
	Version string `json:"version"`
	Kind    string `json:"kind"`
	Rule    string `json:"rule"`
	Spec    string `json:"spec"`
	Outcome string `json:"outcome"`
}

type artifactExceptionAudit struct {
	Exception string    `json:"exception"`
	Owner     string    `json:"owner"`
	Until     time.Time `json:"until"`
	Authority string    `json:"authority"`
}

type assetReleaseChangeAudit struct {
	Asset string `json:"asset"`
	From  string `json:"from"`
	To    string `json:"to"`
}

// AssetReleaseSaveAudit è il dettaglio scritto nel registro al salvataggio del rilascio di
// un'applicazione: change, ambiente, data pianificata e quante voci includono o escludono.
type AssetReleaseSaveAudit struct {
	Asset       string  `json:"asset"`
	Change      string  `json:"change"`
	Environment string  `json:"environment"`
	PlannedFor  *string `json:"planned_for"`
	Items       int     `json:"items"`
	Excluded    int     `json:"excluded"`
}

type assetReleaseCancelAudit struct {
	Asset  string `json:"asset"`
	Change string `json:"change"`
	Reason string `json:"reason"`
	Plans  int    `json:"plans"`
}

// CertificationAudit è il dettaglio scritto nel registro alla generazione della certificazione di un
// change: versione del documento, impronta SHA-256 e numero di rilasci e di voci.
type CertificationAudit struct {
	Change   string `json:"change"`
	Version  int    `json:"version"`
	SHA256   string `json:"sha256"`
	Releases int    `json:"releases"`
	Items    int    `json:"items"`
}

// ReleaseManualAudit è il dettaglio scritto nel registro quando un rilascio viene registrato a mano:
// motivo, cancello e decisione presi, e se è stato fatto da amministratore o ha creato il piano.
type ReleaseManualAudit struct {
	Plan        string    `json:"plan"`
	Service     string    `json:"service"`
	Version     string    `json:"version"`
	Environment string    `json:"environment"`
	Change      string    `json:"change"`
	At          time.Time `json:"at"`
	Reason      string    `json:"reason"`
	Gate        string    `json:"gate"`
	Decision    string    `json:"decision"`
	ByAdmin     bool      `json:"by_admin"`
	Created     bool      `json:"created"`
}

type releasesPrunedAudit struct {
	Service  string `json:"service"`
	Releases int    `json:"releases"`
}

type releaseChangeAudit struct {
	From        string `json:"from"`
	To          string `json:"to"`
	Version     string `json:"version"`
	Environment string `json:"environment"`
}

// ReleaseVoidAudit è il dettaglio scritto nel registro quando un rilascio registrato viene
// annullato, con il motivo.
type ReleaseVoidAudit struct {
	Plan        string `json:"plan"`
	Version     string `json:"version"`
	Environment string `json:"environment"`
	Change      string `json:"change"`
	Reason      string `json:"reason"`
}

type releaseItemConfirmAudit struct {
	Key    string `json:"key"`
	Reason string `json:"reason"`
}

type releasePlanNameAudit struct {
	Version string `json:"version"`
	Name    string `json:"name"`
}

type releaseItemRemoveAudit struct {
	Plan        string `json:"plan"`
	Key         string `json:"key"`
	Reason      string `json:"reason"`
	Destination string `json:"destination"`
}

type releaseItemAddAudit struct {
	Plan   string `json:"plan"`
	Key    string `json:"key"`
	Reason string `json:"reason"`
	From   string `json:"from"`
}

type releaseDutyAudit struct {
	Duty   string `json:"duty"`
	Member string `json:"member"`
	Backup string `json:"backup"`
}

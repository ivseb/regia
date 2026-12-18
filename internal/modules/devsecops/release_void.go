package devsecops

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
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
	r := &relRow{}
	err := tx.QueryRow(ctx, `select r.id::text, r.service_id::text, r.version, coalesce(en.name, ''), coalesce(sv.application_element_id::text, ''),
			r.change_id::text, coalesce(en.is_production, false), r.withdrawn_reason is not null, r.manual_at is not null
		from releases r join services sv on sv.tenant_id = r.tenant_id and sv.id = r.service_id
		left join environments en on en.tenant_id = r.tenant_id and en.id = r.environment_id
		where r.id = $1 or r.id = (select p.release_id from release_plans p where p.id = $1)
		order by (r.id = $1) desc limit 1`, id).
		Scan(&r.id, &r.serviceID, &r.version, &r.env, &r.appID, &r.changeID, &r.production, &r.voided, &r.manual)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.ErrNotFound
	}
	return r, err
}

// SetReleaseChange scrive il change (e la richiesta) di un rilascio già uscito.
func (s *Service) SetReleaseChange(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, in ReleaseChangeInput) (*ReleaseDetail, error) {
	if !CanManageReleases(actor) {
		return nil, engine.ErrForbidden
	}
	rel, err := releaseRowOf(ctx, tx, id)
	if err != nil {
		return nil, err
	}
	if err := lock(ctx, tx, "dso/release-change/"+rel.id); err != nil {
		return nil, err
	}
	if rel.voided {
		return nil, engine.InvalidCode("validation.devsecops.release_voided", "release", "la registrazione di questo rilascio è stata annullata")
	}
	var inAsset bool
	if err := tx.QueryRow(ctx, `select exists (select 1 from release_plans where release_id = $1 and asset_release_id is not null)`, rel.id).Scan(&inAsset); err != nil {
		return nil, err
	}
	if inAsset {
		return nil, engine.InvalidCode("validation.devsecops.plan_in_asset", "plan",
			"questo rilascio fa parte del rilascio di un asset: il change si cambia dal rilascio dell'asset")
	}
	if strings.TrimSpace(in.Change) == "" && strings.TrimSpace(in.Request) == "" {
		return nil, engine.Required("change", "indica il change da collegare al rilascio")
	}
	st, err := loadSettings(ctx, tx)
	if err != nil {
		return nil, err
	}
	changeID, number, err := s.planChangeOf(ctx, tx, actor, in.Change, in.Request, rel.appID, st)
	if err != nil {
		return nil, err
	}
	var before string
	if rel.changeID != nil {
		_ = tx.QueryRow(ctx, `select number from changes where id = $1`, *rel.changeID).Scan(&before)
	}
	if rel.changeID != nil && *rel.changeID == changeID {
		return s.ReleaseDetailOf(ctx, tx, actor, id)
	}
	if _, err := tx.Exec(ctx, `update releases set change_id = $2, change_number = $3 where id = $1`, rel.id, changeID, number); err != nil {
		return nil, err
	}
	// I deploy della stessa versione portano lo stesso change (release_changes legge anche quelli).
	if _, err := tx.Exec(ctx, `update deployments d set change_id = $2 from releases r
		where r.id = $1 and d.tenant_id = r.tenant_id and d.service_id = r.service_id and lower(d.version) = lower(r.version)
		  and (r.environment_id is null or r.environment_id = d.environment_id)`, rel.id, changeID); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `update release_plans set change_id = $2, updated_at = now() where release_id = $1`, rel.id, changeID); err != nil {
		return nil, err
	}
	if err := auditEvent(ctx, tx, actor, "devsecops.release.change", "release", rel.id,
		map[string]any{"from": before, "to": number, "version": rel.version, "environment": rel.env}); err != nil {
		return nil, err
	}
	// Il rilascio ora c'è: l'elemento del change annota l'origine e, se è in produzione, il change va avanti.
	if err := s.eng.Emit(ctx, tx, EventChange, changeID); err != nil {
		return nil, err
	}
	if rel.production {
		if err := s.eng.Emit(ctx, tx, EventChangeInProduction, changeID); err != nil {
			return nil, err
		}
	}
	return s.ReleaseDetailOf(ctx, tx, actor, id)
}

// VoidRelease annulla la registrazione a mano di un rilascio (con il motivo) e rimette il piano «pianificato».
// Restituisce il dettaglio del piano, se c'è, altrimenti quello del rilascio.
func (s *Service) VoidRelease(ctx context.Context, tx pgx.Tx, actor engine.Actor, id, reason string) (*ReleaseDetail, error) {
	if !CanManageReleases(actor) {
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
	if err := lock(ctx, tx, "dso/rel/"+rel.serviceID); err != nil {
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
		_ = tx.QueryRow(ctx, `select number from changes where id = $1`, *rel.changeID).Scan(&number)
	}
	if _, err := tx.Exec(ctx, `update releases set withdrawn_at = now(), withdrawn_by = $2, withdrawn_reason = $3 where id = $1`,
		rel.id, sqlval.NullableTrim(actor.MemberID), reason); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `delete from deployments where release_id = $1 and source = 'release'`, rel.id); err != nil {
		return nil, err
	}
	var planID *string
	err = tx.QueryRow(ctx, `update release_plans set status = 'planned', release_id = null, attached_at = null, updated_at = now()
		where release_id = $1 returning id::text`, rel.id).Scan(&planID)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	if err := s.refreshFindings(ctx, tx, rel.serviceID); err != nil {
		return nil, err
	}
	if err := auditEvent(ctx, tx, actor, "devsecops.release.void", "release", rel.id,
		map[string]any{"plan": sqlval.Deref(planID), "version": rel.version, "environment": rel.env, "change": number, "reason": reason}); err != nil {
		return nil, err
	}
	if planID != nil {
		return s.ReleaseDetailOf(ctx, tx, actor, *planID)
	}
	return s.ReleaseDetailOf(ctx, tx, actor, rel.id)
}

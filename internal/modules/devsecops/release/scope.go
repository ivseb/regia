package release

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/core"
	"regia/internal/modules/devsecops/internal/releasesql"
	"regia/internal/modules/devsecops/plan"
	"regia/internal/modules/devsecops/vulns"
	"regia/internal/platform/db"
	"regia/internal/platform/sqlval"
)

// La finestra dei commit suggerisce candidati. Solo una dichiarazione esplicita vale come inclusione.
func withInclusion(ctx context.Context, tx pgx.Tx, id string, items []plan.ReleaseItem) ([]plan.ReleaseItem, error) {
	q := releasesql.New(tx)
	inclusion, err := q.ReleaseInclusion(ctx, id)
	if err != nil {
		return nil, err
	}
	keys := inclusion.IncludedKeys
	pos := map[string]int{}
	for i, it := range items {
		pos[it.ID] = i
		if keys != nil {
			items[i].Proof = "absent"
		} else if it.Commits > 0 {
			items[i].Proof = "commit"
		} else {
			items[i].Proof = "unknown"
		}
	}
	listedRows, err := q.ReleaseListedItems(ctx, releasesql.ReleaseListedItemsParams{Keys: keys, ReleaseID: id, PayloadHash: inclusion.PayloadSha256})
	if err != nil {
		return nil, err
	}
	for _, r := range listedRows {
		it := plan.ReleaseItem{ID: r.EID, Key: sqlval.Deref(r.Ref), Title: r.Title, Type: r.Key, TypeName: r.Name, State: r.State, StateCategory: r.StateCategory}
		i, ok := pos[it.ID]
		if !ok {
			it.Group = plan.NoteGroup(it.Type)
			i = len(items)
			items = append(items, it)
		}
		if r.Listed != nil && *r.Listed {
			items[i].Proof = "manifest"
		} else {
			items[i].Proof = "attested"
			items[i].Evidence = r.Reason
		}
	}
	return items, nil
}

// ScopeRemoval è un elemento tolto dal perimetro di un piano, con la motivazione.
type ScopeRemoval struct {
	Key      string    `json:"key"`
	Reason   string    `json:"reason"`
	Baseline bool      `json:"baseline"`
	At       time.Time `json:"at"`
}

func (s *Service) scopeContext(ctx context.Context, tx pgx.Tx, a engine.Actor, d *ReleaseDetail) error {
	d.Office = engine.ActsAsAdmin(a)
	ch := d.Release.Change
	if d.Plan != nil {
		if ch == nil {
			ch = d.Plan.Change
		}
		if e := loadDuties(ctx, tx, d); e != nil {
			return e
		}
	}
	if e := s.scopeChangeRoles(ctx, tx, a, d, ch); e != nil {
		return e
	}
	if d.Plan != nil {
		removed, err := releasesql.New(tx).PlanRemovedItems(ctx, d.Plan.ID)
		if err != nil {
			return err
		}
		for _, r := range removed {
			ok, err := s.Eng.CanRead(ctx, tx, a, r.EID)
			if err != nil {
				return err
			}
			if ok {
				d.Removed = append(d.Removed, ScopeRemoval{Key: sqlval.Deref(r.Ref), Reason: sqlval.Deref(r.RemovedReason), Baseline: r.Baseline, At: *r.RemovedAt})
			}
		}
	}
	ids := []string{}
	pos := map[string]int{}
	for i, it := range d.Items {
		ids = append(ids, it.ID)
		pos[it.ID] = i
	}
	if err := s.scopeLinks(ctx, tx, a, d, ids, ch); err != nil {
		return err
	}
	if len(ids) == 0 || d.Release.ApplicationID == nil {
		return nil
	}
	return s.scopeTestCounts(ctx, tx, a, d, ids, pos)
}

// scopeChangeRoles dice chi gestisce il change e chi lo esegue, a chi il change lo può leggere.
func (s *Service) scopeChangeRoles(ctx context.Context, tx pgx.Tx, a engine.Actor, d *ReleaseDetail, ch *vulns.ChangeRef) error {
	if ch == nil || ch.ElementID == nil {
		return nil
	}
	ok, e := s.Eng.CanRead(ctx, tx, a, *ch.ElementID)
	if e != nil || !ok {
		return e
	}
	if _, d.ChangeManagers, e = engine.RoleHolders(ctx, tx, *ch.ElementID, []string{"change_manager"}); e != nil {
		return e
	}
	_, d.Operations, e = engine.RoleHolders(ctx, tx, *ch.ElementID, []string{"operations_owner"})
	return e
}

// scopeTestCounts conta per ogni elemento del perimetro i casi di test che lo verificano.
func (s *Service) scopeTestCounts(ctx context.Context, tx pgx.Tx, a engine.Actor, d *ReleaseDetail, ids []string, pos map[string]int) error {
	// Soltanto casi visibili che verificano l'elemento sulla stessa applicazione e versione.
	list, err := releasesql.New(tx).ScopeTestResults(ctx, releasesql.ScopeTestResultsParams{TargetIds: ids, ApplicationID: *d.Release.ApplicationID, Version: d.Release.Version})
	if err != nil {
		return err
	}
	visible := map[string]bool{}
	for _, v := range list {
		ok, seen := visible[v.RSourceID]
		if !seen {
			ok, err = s.Eng.CanRead(ctx, tx, a, v.RSourceID)
			if err != nil {
				return err
			}
			visible[v.RSourceID] = ok
		}
		if !ok || v.Status == "na" {
			continue
		}
		it := &d.Items[pos[v.RTargetID]]
		it.Tests++
		if v.Status == "passed" {
			it.Passed++
		}
		if v.Status == "failed" || v.Status == "blocked" {
			it.Failed++
		}
	}
	return nil
}

// ScopeCard è un piano aperto nella bacheca del perimetro, con le chiavi degli elementi.
type ScopeCard struct {
	Change      string                `json:"change,omitempty"`
	Window      *plan.ScheduledWindow `json:"window,omitempty"`
	ID          string                `json:"id"`
	Version     string                `json:"version"`
	Name        string                `json:"name"`
	Team        string                `json:"team"`
	Environment string                `json:"environment"`
	Date        *string               `json:"date"`
	Frozen      bool                  `json:"frozen"`
	Keys        []string              `json:"keys"`
	Done        int                   `json:"done"`
}

// ScopeBoardOut è la risposta della bacheca: i piani aperti e se chi legge può gestirli.
type ScopeBoardOut struct {
	Plans  []ScopeCard `json:"plans"`
	Manage bool        `json:"manage"`
}

// ScopeBoard elenca i piani aperti escludendo gli spazi nascosti a chi legge.
func (s *Service) ScopeBoard(ctx context.Context, tx pgx.Tx, a engine.Actor) (ScopeBoardOut, error) {
	if !a.Has(core.PermRead) {
		return ScopeBoardOut{}, engine.ErrForbidden
	}
	plans, err := s.LoadPlans(ctx, tx, "p.status='planned' order by p.planned_for nulls last,p.created_at desc")
	if err != nil {
		return ScopeBoardOut{}, err
	}
	hidden, err := s.Eng.HiddenSpaces(ctx, tx, a)
	if err != nil {
		return ScopeBoardOut{}, err
	}
	blocked := map[string]bool{}
	for _, id := range hidden {
		blocked[id] = true
	}
	cards := []ScopeCard{}
	idx := map[string]int{}
	for _, p := range plans {
		if blocked[p.SpaceIDForScope] {
			continue
		}
		if p.ApplicationID != nil {
			ok, err := s.Eng.CanRead(ctx, tx, a, *p.ApplicationID)
			if err != nil {
				return ScopeBoardOut{}, err
			}
			if !ok {
				continue
			}
		}
		team := sqlval.Deref(p.Application)
		if team == "" {
			team = sqlval.Deref(p.Space)
		}
		idx[p.ID] = len(cards)
		card := ScopeCard{ID: p.ID, Version: p.Version, Name: p.DisplayName, Team: team, Environment: p.Environment, Date: p.PlannedFor, Frozen: p.FrozenAt != nil, Keys: []string{}, Window: p.ScheduledWindow}
		if p.Change != nil {
			card.Change = p.Change.Number
		}
		cards = append(cards, card)
	}
	if len(cards) == 0 {
		return ScopeBoardOut{Plans: cards, Manage: plan.CanManageReleases(a)}, nil
	}
	// Stessi vincoli di lettura aggregata dei risultati di ricerca, in una sola
	// interrogazione anche quando i piani contengono migliaia di elementi.
	q := `select i.plan_id::text,e.ref,coalesce(o.category,'')
    from release_manual_items i join release_plans p on p.tenant_id=i.tenant_id and p.id=i.plan_id join elements e on e.tenant_id=i.tenant_id and e.id=i.element_id left join options o on o.id=e.state_id and o.tenant_id=e.tenant_id
    where p.status='planned' and i.removed_at is null and e.ref is not null and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
    and not (e.space_id=any($1::uuid[]))`
	args := []any{append([]string{}, hidden...)}
	if cond := engine.TypeReadSQL("e", a, func(v any) string { args = append(args, v); return "$" + strconv.Itoa(len(args)) }); cond != "" {
		q += " and " + cond
	}
	// Testuale: il filtro sui tipi leggibili (engine.TypeReadSQL) è un frammento composto a runtime che dipende dall'attore.
	rows, err := tx.Query(ctx, q+" order by i.added_at", args...)
	if err != nil {
		return ScopeBoardOut{}, err
	}
	type item struct{ p, k, st string }
	items, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (item, error) {
		var i item
		err := r.Scan(&i.p, &i.k, &i.st)
		return i, err
	})
	if err != nil {
		return ScopeBoardOut{}, err
	}
	for _, it := range items {
		n, found := idx[it.p]
		if !found {
			continue
		}
		cards[n].Keys = append(cards[n].Keys, it.k)
		if it.st == "done" {
			cards[n].Done++
		}
	}
	return ScopeBoardOut{Plans: cards, Manage: plan.CanManageReleases(a)}, nil
}

// ScopeInput è l'azione sul perimetro o sulle nomine di un piano (Action: move, remove, confirm, duty,
// freeze, name). Su un piano consolidato la variazione è del responsabile e richiede Reason.
type ScopeInput struct {
	Duty   string   `json:"duty"`
	Member string   `json:"member"`
	Backup string   `json:"backup"`
	Action string   `json:"action"`
	Plan   string   `json:"plan"`
	From   string   `json:"from"`
	Keys   []string `json:"keys"`
	Reason string   `json:"reason"`
	Name   string   `json:"name"`
}

// SetScope applica tutta la selezione nella transazione della richiesta. Un piano
// consolidato può essere variato solo dal responsabile e con motivazione.
func (s *Service) SetScope(ctx context.Context, tx pgx.Tx, a engine.Actor, in ScopeInput) error {
	if !a.Has(core.PermRead) || a.MemberID == "" {
		return engine.ErrForbidden
	}
	manager := plan.CanManageReleases(a)
	reason := strings.TrimSpace(in.Reason)
	if len([]rune(reason)) > 1000 || len([]rune(in.Name)) > 160 {
		return engine.Invalid("reason", "testo troppo lungo")
	}
	if !engine.IsUUID(in.Plan) || len(in.Keys) > 100 {
		return engine.Invalid("plan", "piano non valido o più di 100 elementi")
	}
	if in.Action == "confirm" {
		return s.confirmScopeItem(ctx, tx, a, in, reason, manager)
	}
	if in.From != "" && (!engine.IsUUID(in.From) || in.From == in.Plan || in.Action != "move") {
		return engine.Invalid("from", "scegli un piano diverso")
	}
	if in.Action == "move" && in.From == "" {
		return engine.Required("from", "scegli il piano da cui spostare")
	}
	p, frozen, version, err := s.lockScopePlans(ctx, tx, a, in)
	if err != nil {
		return err
	}
	if in.Action == "duty" {
		if !manager {
			return engine.ErrForbidden
		}
		return setDuty(ctx, tx, a, in)
	}
	if in.Action == "freeze" || in.Action == "name" {
		if !manager {
			return engine.ErrForbidden
		}
		return freezeOrNamePlan(ctx, tx, a, in, frozen, version)
	}
	return s.moveScopeItems(ctx, tx, a, in, p, scopeState{manager: manager, frozen: frozen, version: version, reason: reason})
}

// scopeState raccoglie ciò che SetScope ha già stabilito sul piano e sull'attore.
type scopeState struct {
	manager bool
	frozen  bool
	version string
	reason  string
}

// moveScopeItems sposta, assegna o toglie gli elementi indicati; un piano consolidato si varia solo con
// motivazione e da chi lo gestisce.
func (s *Service) moveScopeItems(ctx context.Context, tx pgx.Tx, a engine.Actor, in ScopeInput, p []releasesql.LockScopePlansRow, st scopeState) error {
	manager, frozen, version, reason := st.manager, st.frozen, st.version, st.reason
	if len(in.Keys) == 0 || in.Action != "move" && in.Action != "assign" && in.Action != "remove" {
		return engine.Invalid("keys", "seleziona gli elementi")
	}
	if frozen && !manager {
		return engine.ErrForbidden
	}
	if frozen && reason == "" {
		return engine.InvalidCode("validation.reason_required", "reason", "indica il motivo della variazione")
	}
	if reason == "" {
		reason = "Pianificazione · " + version
	}
	old := in.From
	if in.Action == "remove" {
		old = in.Plan
	}
	mv := scopeMove{s: s, ctx: ctx, tx: tx, a: a, in: in, p: p, manager: manager, reason: reason, old: old}
	for _, key := range in.Keys {
		if err := mv.item(key); err != nil {
			return err
		}
	}
	return nil
}

// confirmScopeItem conferma con una prova motivata la presenza di una voce nella versione rilasciata.
func (s *Service) confirmScopeItem(ctx context.Context, tx pgx.Tx, a engine.Actor, in ScopeInput, reason string, manager bool) error {
	if !manager {
		return engine.ErrForbidden
	}
	if reason == "" || len(in.Keys) != 1 {
		return engine.Invalid("reason", "specifica la prova di inclusione")
	}
	d, err := s.ReleaseDetailOf(ctx, tx, a, in.Plan)
	if err != nil {
		return err
	}
	if d.Release.Voided != nil || d.Plan != nil && d.Plan.Status != "released" {
		return engine.Invalid("plan", "versione non disponibile")
	}
	for _, it := range d.Items {
		if it.Key != in.Keys[0] || it.Proof == "manifest" || it.Proof == "attested" {
			continue
		}
		if it.Proof == "absent" {
			if !engine.ActsAsAdmin(a) {
				return engine.Invalid("reason", "La distinta non comprende questa voce. Richiedi una rettifica o un intervento motivato dell’amministratore.")
			}
			if e := engine.RecordByAdmin(ctx, tx, a, engine.ByAdmin{ElementID: it.ID, Action: "devsecops.release_item.confirm", Reason: reason, NeedReason: true, Extra: map[string]any{"release": d.Release.ID}}); e != nil {
				return e
			}
		}
		attested, err := releasesql.New(tx).ConfirmItemAttestation(ctx, releasesql.ConfirmItemAttestationParams{ReleaseID: d.Release.ID, ElementID: it.ID, Author: a.MemberID, Reason: reason})
		if err != nil {
			return err
		}
		if attested != 1 {
			return engine.Invalid("element", "verifica già aggiornata")
		}
		return releaseAuditPayload(ctx, tx, a, "devsecops.release_item.confirm", "release", d.Release.ID, releaseItemConfirmAudit{Key: it.Key, Reason: reason})
	}
	return engine.ErrNotFound
}

// lockScopePlans blocca i piani coinvolti e verifica che l'attore li possa leggere; restituisce anche se uno è
// consolidato e la versione del piano di destinazione.
func (s *Service) lockScopePlans(ctx context.Context, tx pgx.Tx, a engine.Actor, in ScopeInput) (p []releasesql.LockScopePlansRow, frozen bool, version string, err error) {
	ids := []string{in.Plan}
	if in.From != "" {
		ids = append(ids, in.From)
	}
	// Ordine stabile anche per due rinvii in direzioni opposte.
	p, err = releasesql.New(tx).LockScopePlans(ctx, ids)
	if err != nil {
		return nil, false, "", err
	}
	if len(p) != len(ids) {
		return nil, false, "", engine.Invalid("plan", "il piano è cambiato, aggiorna la pagina")
	}
	for _, v := range p {
		if v.ID == in.Plan {
			version = v.Version
		}
		frozen = frozen || v.Frozen
		if v.Space != "" {
			rights, err := s.Eng.Rights(ctx, tx, a, v.Space)
			if err != nil {
				return nil, false, "", err
			}
			if !rights.Read {
				return nil, false, "", engine.ErrForbidden
			}
		}
		if v.App != "" {
			ok, err := s.Eng.CanRead(ctx, tx, a, v.App)
			if err != nil {
				return nil, false, "", err
			}
			if !ok {
				return nil, false, "", engine.ErrForbidden
			}
		}
	}
	return p, frozen, version, nil
}

// freezeOrNamePlan consolida il piano o ne cambia il nome, e lo registra.
func freezeOrNamePlan(ctx context.Context, tx pgx.Tx, a engine.Actor, in ScopeInput, frozen bool, version string) error {
	var err error
	if in.Action == "freeze" {
		if frozen {
			return engine.Invalid("plan", "già consolidato")
		}
		if err = releasesql.New(tx).FreezePlanScope(ctx, in.Plan); err != nil {
			return err
		}
		err = releasesql.New(tx).FreezeManualItems(ctx, in.Plan)
	} else {
		err = releasesql.New(tx).NamePlan(ctx, releasesql.NamePlanParams{ID: in.Plan, DisplayName: strings.TrimSpace(in.Name)})
	}
	if err != nil {
		return err
	}
	return releaseAuditPayload(ctx, tx, a, "devsecops.release_plan."+in.Action, "release_plan", in.Plan, releasePlanNameAudit{Version: version, Name: in.Name})
}

// scopeMove tiene i valori condivisi dai passi che spostano, assegnano o tolgono un elemento dal piano.
type scopeMove struct {
	s       *Service
	ctx     context.Context
	tx      pgx.Tx
	a       engine.Actor
	in      ScopeInput
	p       []releasesql.LockScopePlansRow
	manager bool
	reason  string
	old     string
}

// item sposta, assegna o toglie un elemento; chi non gestisce i rilasci deve poter modificarlo.
func (m scopeMove) item(key string) error {
	ctx, tx, a, in, reason, old := m.ctx, m.tx, m.a, m.in, m.reason, m.old
	el, err := m.s.Eng.Get(ctx, tx, a, key)
	if err != nil {
		return err
	}
	if el.Key == "" {
		return engine.ErrNotFound
	}
	if !m.manager {
		if err = m.checkEditable(el); err != nil {
			return err
		}
	}
	if old != "" {
		id, err := releasesql.New(tx).RemoveManualItem(ctx, releasesql.RemoveManualItemParams{RemovedBy: a.MemberID, Reason: reason, PlanID: old, ElementID: el.ID})
		if errors.Is(err, pgx.ErrNoRows) {
			return engine.Invalid("keys", "%s non è più nel piano", el.Key)
		}
		if err != nil {
			return err
		}
		if err = releaseAuditPayload(ctx, tx, a, "devsecops.release_item.remove", "release_item", id, releaseItemRemoveAudit{Plan: old, Key: el.Key, Reason: reason, Destination: in.Plan}); err != nil {
			return err
		}
	}
	if in.Action == "remove" {
		return nil
	}
	id := db.NewID()
	added, err := releasesql.New(tx).AddManualItem(ctx, releasesql.AddManualItemParams{ID: id, PlanID: in.Plan, ElementID: el.ID, Reason: reason, AddedBy: a.MemberID})
	if err != nil {
		return err
	}
	if added > 0 {
		if err = releaseAuditPayload(ctx, tx, a, "devsecops.release_item.add", "release_item", id, releaseItemAddAudit{Plan: in.Plan, Key: el.Key, Reason: reason, From: old}); err != nil {
			return err
		}
	}
	return nil
}

// checkEditable verifica che chi non gestisce i rilasci possa modificare l'elemento nello spazio del piano.
func (m scopeMove) checkEditable(el *engine.Element) error {
	for _, v := range m.p {
		if v.Space != "" && v.Space != el.SpaceID {
			return engine.ErrForbidden
		}
	}
	if !m.a.Has("element.write") {
		return engine.ErrForbidden
	}
	if err := m.s.Eng.CheckUpdate(m.ctx, m.tx, m.a, el, engine.UpdateInput{}); err != nil {
		return err
	}
	return m.s.Eng.CheckEditable(m.ctx, m.tx, el)
}

// ReleaseDuty è un ruolo operativo del piano di rilascio con il suo supplente.
type ReleaseDuty struct {
	Duty       string `json:"duty"`
	Member     string `json:"member"`
	Name       string `json:"name"`
	Active     bool   `json:"active"`
	Backup     string `json:"backup"`
	Substitute string `json:"substitute"`
	Available  bool   `json:"available"`
}

func loadDuties(ctx context.Context, tx pgx.Tx, d *ReleaseDetail) error {
	rows, err := releasesql.New(tx).PlanDuties(ctx, d.Plan.ID)
	if err != nil {
		return err
	}
	d.Duties = make([]ReleaseDuty, len(rows))
	for i, r := range rows {
		d.Duties[i] = ReleaseDuty{Duty: r.Duty, Member: r.MID, Name: r.DisplayName, Active: r.Active, Backup: r.Backup, Substitute: r.Substitute, Available: r.Available}
	}
	return nil
}

// Nomine operative per la finestra, non concedono permessi o deleghe di firma.
func setDuty(ctx context.Context, tx pgx.Tx, a engine.Actor, in ScopeInput) error {
	switch in.Duty {
	case "owner", "executor", "authorizer", "acceptance":
	default:
		return engine.Invalid("duty", "Indica la responsabilità")
	}
	if in.Member == "" && in.Backup == "" {
		if e := releasesql.New(tx).DeleteDuty(ctx, releasesql.DeleteDutyParams{PlanID: in.Plan, Duty: in.Duty}); e != nil {
			return e
		}
	} else {
		if in.Member == in.Backup || !engine.IsUUID(in.Member) || in.Backup != "" && !engine.IsUUID(in.Backup) {
			return engine.Invalid("member", "Indica titolare e supplente distinti")
		}
		ids := []string{in.Member}
		if in.Backup != "" {
			ids = append(ids, in.Backup)
		}
		n, err := releasesql.New(tx).CountDutyMembers(ctx, ids)
		if err != nil {
			return err
		}
		if n != int64(len(ids)) {
			return engine.Invalid("member", "Usa persone attive dell’organizzazione")
		}
		conflict, err := releasesql.New(tx).DutyConflict(ctx, releasesql.DutyConflictParams{PlanID: in.Plan, Duty: in.Duty, Ids: ids})
		if err != nil {
			return err
		}
		if conflict && !engine.ActsAsAdmin(a) {
			return engine.Invalid("member", "Separa l’esecutore dagli altri incarichi, comprese le sostituzioni")
		}
		if conflict {
			if err := engine.RecordByAdmin(ctx, tx, a, engine.ByAdmin{Action: "devsecops.release_plan.duty", NeedReason: true, Extra: map[string]any{"plan": in.Plan}}); err != nil {
				return err
			}
		}
		if err := releasesql.New(tx).SaveDuty(ctx, releasesql.SaveDutyParams{PlanID: in.Plan, Duty: in.Duty, MemberID: in.Member, Backup: in.Backup}); err != nil {
			return err
		}
	}
	return releaseAuditPayload(ctx, tx, a, "devsecops.release_plan.duty", "release_plan", in.Plan, releaseDutyAudit{Duty: in.Duty, Member: in.Member, Backup: in.Backup})
}

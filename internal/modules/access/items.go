package access

import (
	"context"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/access/internal/accesssql"
	"regia/internal/platform/admin"
	"regia/internal/platform/sqlval"
)

// Item è una voce di una campagna.
type Item struct {
	ID            string  `json:"id"`
	Kind          string  `json:"kind"`
	MemberID      *string `json:"member_id"`
	GroupID       *string `json:"group_id"`
	RoleID        *string `json:"role_id"`
	ApplicationID *string `json:"application_id"`
	AccountID     *string `json:"account_id"`
	AppRole       string  `json:"app_role"`
	Subject       string  `json:"subject"`
	Target        string  `json:"target"`
	// Snapshot è la fotografia della voce al lancio: le chiavi dipendono dal tipo di voce (roleSnapshot, appRoleSnapshot…), quindi si legge come mappa.
	Snapshot    map[string]any `json:"snapshot"`
	Reviewer    *Person        `json:"reviewer"`
	Decision    string         `json:"decision"`
	DecidedBy   *Person        `json:"decided_by"`
	DecidedAt   *time.Time     `json:"decided_at"`
	AutoDecided bool           `json:"auto_decided"`
	Note        string         `json:"note"`
	Outcome     string         `json:"outcome"`
	OutcomeCode string         `json:"outcome_code"`
	OutcomeNote string         `json:"outcome_note"`
	OutcomeBy   *Person        `json:"outcome_by"`
	OutcomeAt   *time.Time     `json:"outcome_at"`
	// Campagna (per «Le mie revisioni», che mescola più campagne).
	CampaignNumber int    `json:"campaign_number"`
	CampaignTitle  string `json:"campaign_title"`
	CampaignStatus string `json:"campaign_status"`
	// CanDecide: chi legge può decidere la voce (revisore o gestore, mai sui propri accessi).
	CanDecide bool `json:"can_decide"`
}

// itemOf costruisce la voce da una riga di lettura (elenco o «le mie»: stesse colonne).
func itemOf(r accesssql.ListItemsRow, a engine.Actor) (Item, error) {
	it := Item{ID: r.ID, Kind: r.Kind, MemberID: r.MemberID, GroupID: r.GroupID, RoleID: r.RoleID, ApplicationID: r.ApplicationID,
		AccountID: r.AccountID, AppRole: r.AppRole, Subject: r.SubjectLabel, Target: r.TargetLabel, Decision: r.Decision,
		DecidedAt: r.DecidedAt, AutoDecided: r.AutoDecided, Note: r.Note, Outcome: r.Outcome, OutcomeCode: r.OutcomeCode,
		OutcomeNote: r.OutcomeNote, OutcomeAt: r.OutcomeAt, CampaignNumber: int(r.CampaignNumber), CampaignTitle: r.CampaignTitle,
		CampaignStatus: r.CampaignStatus, Reviewer: person(r.ReviewerID, r.ReviewerName), DecidedBy: person(r.DecidedBy, r.DecidedByName),
		OutcomeBy: person(r.OutcomeBy, r.OutcomeByName)}
	if err := jsonUnmarshal(r.Snapshot, &it.Snapshot); err != nil {
		return Item{}, err
	}
	self := it.MemberID != nil && *it.MemberID == a.MemberID
	mine := r.ReviewerID != nil && *r.ReviewerID == a.MemberID
	it.CanDecide = it.CampaignStatus == "open" && (!self || engine.ActsAsAdmin(a)) && (mine || canManage(a)) && decisionOpen(it.Outcome)
	if it.Snapshot == nil {
		it.Snapshot = map[string]any{}
	}
	return it, nil
}

func itemsOf(rows []accesssql.ListItemsRow, a engine.Actor) ([]Item, error) {
	out := []Item{}
	for _, r := range rows {
		it, err := itemOf(r, a)
		if err != nil {
			return nil, err
		}
		out = append(out, it)
	}
	return out, nil
}

// decisionOpen: la decisione si cambia finché la revoca non ha avuto effetto.
func decisionOpen(outcome string) bool {
	return outcome == "none" || outcome == "to_apply" || outcome == "failed"
}

// ItemFilter filtra le voci di una campagna.
type ItemFilter struct {
	Reviewer string // id del revisore, "none" = senza revisore
	Decision string
	Outcome  string
	Kind     string
	Q        string
}

// Items elenca le voci: tutte a chi gestisce, audita o segue la conformità, le proprie a un revisore.
func (s *Service) Items(ctx context.Context, tx pgx.Tx, a engine.Actor, ref string, f ItemFilter) ([]Item, error) {
	c, err := s.load(ctx, tx, a, ref, false)
	if err != nil {
		return nil, err
	}
	p := accesssql.ListItemsParams{CampaignID: c.ID, OwnOnly: !CanSeeCampaigns(a), Viewer: sqlval.OptionalString(a.MemberID),
		Decision: sqlval.OptionalString(f.Decision), Kind: sqlval.OptionalString(f.Kind)}
	switch {
	case f.Reviewer == "none":
		p.ReviewerNone = true
	case validID(f.Reviewer):
		p.ReviewerID = &f.Reviewer
	}
	switch f.Outcome {
	case "":
	case "open":
		p.OpenOutcomes = true
	default:
		p.Outcome = &f.Outcome
	}
	if q := strings.TrimSpace(f.Q); q != "" {
		pattern := "%" + likeEscape(q) + "%"
		p.Pattern = &pattern
	}
	rows, err := accesssql.New(tx).ListItems(ctx, p)
	if err != nil {
		return nil, err
	}
	return itemsOf(rows, a)
}

func likeEscape(s string) string {
	return strings.NewReplacer(`\`, `\\`, "%", `\%`, "_", `\_`).Replace(s)
}

// Mine sono le voci da decidere di chi legge, nelle campagne aperte.
func (s *Service) Mine(ctx context.Context, tx pgx.Tx, a engine.Actor) ([]Item, error) {
	rows, err := accesssql.New(tx).MineItems(ctx, sqlval.OptionalString(a.MemberID))
	if err != nil {
		return nil, err
	}
	list := make([]accesssql.ListItemsRow, len(rows))
	for i, r := range rows {
		list[i] = accesssql.ListItemsRow(r)
	}
	return itemsOf(list, a)
}

// itemRow è una voce letta per modificarla.
type itemRow = accesssql.LockItemsRow

func lockItems(ctx context.Context, tx pgx.Tx, campaignID string, ids []string) ([]itemRow, error) {
	clean := []string{}
	for _, id := range ids {
		if validID(id) {
			clean = append(clean, id)
		}
	}
	if len(clean) == 0 || len(clean) > 5000 {
		return nil, invalid("validation.access.items", "ids", "scegli fra 1 e 5000 voci")
	}
	out, err := accesssql.New(tx).LockItems(ctx, accesssql.LockItemsParams{CampaignID: campaignID, Ids: dedupe(clean)})
	if err != nil {
		return nil, err
	}
	if len(out) != len(dedupe(clean)) {
		return nil, engine.ErrNotFound
	}
	return out, nil
}

// DecideInput è la decisione su una o più voci.
type DecideInput struct {
	IDs      []string `json:"ids"`
	Decision string   `json:"decision"` // keep | revoke
	Note     string   `json:"note"`
}

// Result riassume l'esito di un'operazione sulle voci.
type Result struct {
	Updated  int            `json:"updated"`
	Outcomes map[string]int `json:"outcomes"`
}

// Decide registra la decisione del revisore (o di chi gestisce la campagna) e, per le revoche,
// la applica subito se si può.
func (s *Service) Decide(ctx context.Context, tx pgx.Tx, a engine.Actor, ref string, in DecideInput) (*Result, error) {
	if in.Decision != "keep" && in.Decision != "revoke" {
		return nil, invalid("validation.access.decision", "decision", "decisione: keep o revoke")
	}
	note := strings.TrimSpace(in.Note)
	if in.Decision == "revoke" && note == "" {
		return nil, invalid("validation.access.note_required", "note", "spiega perché revochi")
	}
	if len(note) > 2000 {
		return nil, engine.TooLong("note", 2000, "nota troppo lunga")
	}
	c, err := s.load(ctx, tx, a, ref, true)
	if err != nil {
		return nil, err
	}
	if c.Status != "open" {
		return nil, invalid("access.not_open", "status", "si decide solo nelle campagne aperte")
	}
	rows, err := lockItems(ctx, tx, c.ID, in.IDs)
	if err != nil {
		return nil, err
	}
	res := &Result{Outcomes: map[string]int{}}
	for _, it := range rows {
		outcome, err := s.decideItem(ctx, tx, a, c, it, in.Decision, note)
		if err != nil {
			return nil, err
		}
		res.Updated++
		res.Outcomes[outcome]++
	}
	if err := audited(ctx, tx, a, "access.item.decide", c.ID, itemsDecidedPayload{Decision: in.Decision, Items: res.Updated, Outcomes: res.Outcomes}); err != nil {
		return nil, err
	}
	if n := res.Outcomes["to_apply"]; n > 0 && c.LaunchedBy != nil && c.LaunchedBy.ID != a.MemberID {
		if err := s.notifyCampaign(ctx, tx, c, "revoke_to_apply", []string{c.LaunchedBy.ID}, n); err != nil {
			return nil, err
		}
	}
	return res, nil
}

// decideItem registra la decisione su una voce, con i controlli sul revisore, e per una revoca la applica; restituisce l'esito.
func (s *Service) decideItem(ctx context.Context, tx pgx.Tx, a engine.Actor, c *Campaign, it itemRow, decision, note string) (string, error) {
	if it.MemberID != nil && *it.MemberID == a.MemberID {
		if !engine.ActsAsAdmin(a) {
			return "", invalid("access.self_review", "ids", "non puoi rivedere i tuoi accessi")
		}
		// Chi amministra l'organizzazione rivede d'ufficio anche i propri accessi, con la motivazione
		// (engine/by_admin.go): l'audit lo segna per chi controlla la campagna. Extra è la mappa libera dell'API del nucleo.
		if err := engine.RecordByAdmin(ctx, tx, a, engine.ByAdmin{Action: "access.self_review", InPlaceOf: "un altro revisore",
			Reason: note, NeedReason: true, Extra: map[string]any{"campaign": c.ID, "item": it.ID, "decision": decision}}); err != nil {
			return "", err
		}
	}
	if !canManage(a) && (it.ReviewerID == nil || *it.ReviewerID != a.MemberID) {
		return "", engine.ErrForbidden
	}
	if !decisionOpen(it.Outcome) {
		return "", invalid("access.already_applied", "ids", "la revoca ha già avuto effetto: la decisione non si cambia")
	}
	if err := accesssql.New(tx).SetItemDecision(ctx, accesssql.SetItemDecisionParams{ID: it.ID, Decision: decision, Note: note,
		DecidedBy: sqlval.OptionalString(a.MemberID)}); err != nil {
		return "", err
	}
	if decision == "revoke" {
		return s.applyRevoke(ctx, tx, a, c, it)
	}
	return "none", nil
}

// revokeByKind esegue la revoca secondo il tipo di voce. Restituisce l'esito previsto e l'errore dell'operazione, che
// revokeFailure traduce in esito; l'ultimo errore è quello che interrompe la revoca senza registrarne l'esito.
func (s *Service) revokeByKind(ctx context.Context, tx pgx.Tx, a engine.Actor, aa admin.Actor, it itemRow, kind, outcome string, via map[string]any) (string, error, error) {
	var err error
	switch kind {
	case "role", "group_role":
		err = admin.RevokeAssignment(ctx, tx, aa, sqlval.Deref(it.AssignmentID), via)
	case "unit_assignment":
		err = revokeUnitAssignment(ctx, tx, a, it.ID, sqlval.Deref(it.AssignmentID))
	case "group":
		var managed bool
		if it.GroupID != nil {
			if managed, err = admin.GroupIdPManaged(ctx, tx, *it.GroupID); err != nil {
				return "", nil, err
			}
		}
		if managed {
			outcome = "idp_todo"
		} else {
			err = admin.RemoveFromGroup(ctx, tx, aa, sqlval.Deref(it.GroupID), sqlval.Deref(it.MemberID), via)
		}
	case "membership":
		err = admin.SuspendForReview(ctx, tx, aa, sqlval.Deref(it.MemberID), via)
	case "app_role":
		outcome = "app_requested"
		if it.ApplicationID != nil {
			// La chiave del conto è solo un'etichetta dello storico: se la lettura fallisce resta vuota.
			key, _ := accesssql.New(tx).AppAccountKey(ctx, it.AccountID)
			if err := insertAccountEvents(ctx, tx, []accesssql.InsertAccountEventParams{{ApplicationID: *it.ApplicationID, AccountID: it.AccountID,
				AccountKey: key, ItemID: &it.ID, Event: "revoke_requested", Roles: rolesOf(it.AppRole), ActorMemberID: sqlval.OptionalString(a.MemberID)}}); err != nil {
				return "", nil, err
			}
		}
	}
	return outcome, err, nil
}

// revokeFailure traduce l'errore di amministrazione di una revoca nell'esito e nel codice da registrare.
func revokeFailure(ae *admin.Error) (string, string) {
	code, outcome := ae.Code, ""
	switch ae.Code {
	case admin.ErrGone.Code:
		outcome = "gone"
	case "admin.escalation", "admin.self":
		outcome = "to_apply"
	case "group.idp_managed":
		outcome, code = "idp_todo", ""
	default:
		outcome = "failed"
	}
	return outcome, code
}

// applyRevoke applica la revoca di una voce, con i permessi di a, e ne registra l'esito.
func (s *Service) applyRevoke(ctx context.Context, tx pgx.Tx, a engine.Actor, c *Campaign, it itemRow) (string, error) {
	// L'API di amministrazione riceve il contesto della revoca come mappa e lo scrive nel proprio registro.
	via := map[string]any{"via": "access_review", "campaign": c.ID, "item": it.ID}
	aa := adminActor(a)
	outcome, code := "applied", ""
	kind := it.Kind
	if it.MemberID != nil && *it.MemberID == a.MemberID && it.Kind != "app_role" && !engine.ActsAsAdmin(a) {
		// Nessuno toglie a sé stesso un accesso dentro una revisione: lo applica un altro gestore.
		outcome, code, kind = "to_apply", "access.self_review", ""
	}
	outcome, opErr, err := s.revokeByKind(ctx, tx, a, aa, it, kind, outcome, via)
	if err != nil {
		return "", err
	}
	if opErr != nil {
		ae, ok := admin.IsAdminError(opErr)
		if !ok {
			return "", opErr
		}
		outcome, code = revokeFailure(ae)
	}
	byActor := outcome == "applied" || outcome == "gone"
	if err := accesssql.New(tx).SetItemOutcome(ctx, accesssql.SetItemOutcomeParams{ID: it.ID, Outcome: outcome, OutcomeCode: code,
		OutcomeBy: sqlval.OptionalString(a.MemberID), ByActor: byActor}); err != nil {
		return "", err
	}
	return outcome, nil
}

// insertAccountEvents scrive in un solo invio gli eventi dello storico dei conti.
func insertAccountEvents(ctx context.Context, tx pgx.Tx, events []accesssql.InsertAccountEventParams) error {
	if len(events) == 0 {
		return nil
	}
	return accesssql.New(tx).InsertAccountEvent(ctx, events).Close()
}

func rolesOf(r string) []string {
	if r == "" {
		return []string{}
	}
	return []string{r}
}

// IDsInput sceglie delle voci.
type IDsInput struct {
	IDs        []string `json:"ids"`
	Note       string   `json:"note"`
	ReviewerID string   `json:"reviewer_id"`
}

// Apply riprova, con i permessi di chi gestisce la campagna, le revoche rimaste da applicare.
// Vale anche a campagna chiusa: le revoche decise seguono il loro corso.
func (s *Service) Apply(ctx context.Context, tx pgx.Tx, a engine.Actor, ref string, in IDsInput) (*Result, error) {
	if !canManage(a) {
		return nil, engine.ErrForbidden
	}
	c, err := s.load(ctx, tx, a, ref, true)
	if err != nil {
		return nil, err
	}
	if c.Status == "draft" {
		return nil, invalid("access.not_open", "status", "la campagna non è stata lanciata")
	}
	rows, err := lockItems(ctx, tx, c.ID, in.IDs)
	if err != nil {
		return nil, err
	}
	res := &Result{Outcomes: map[string]int{}}
	for _, it := range rows {
		if it.Decision != "revoke" || (it.Outcome != "to_apply" && it.Outcome != "failed") {
			continue
		}
		if it.MemberID != nil && *it.MemberID == a.MemberID && !engine.ActsAsAdmin(a) {
			continue
		}
		outcome, err := s.applyRevoke(ctx, tx, a, c, it)
		if err != nil {
			return nil, err
		}
		res.Updated++
		res.Outcomes[outcome]++
	}
	return res, audited(ctx, tx, a, "access.item.apply", c.ID, itemsOutcomePayload{Items: res.Updated, Outcomes: res.Outcomes})
}

// Resolve segna eseguite, con una nota, le revoche fuori da Regia: nell'IdP (idp_todo) o
// nell'applicazione (app_requested). Lo fa chi gestisce la campagna o il revisore della voce.
func (s *Service) Resolve(ctx context.Context, tx pgx.Tx, a engine.Actor, ref string, in IDsInput) (*Result, error) {
	note := strings.TrimSpace(in.Note)
	if note == "" {
		return nil, invalid("validation.access.note_required", "note", "scrivi dove e come è stata eseguita la revoca")
	}
	if len(note) > 2000 {
		return nil, engine.TooLong("note", 2000, "nota troppo lunga")
	}
	c, err := s.load(ctx, tx, a, ref, true)
	if err != nil {
		return nil, err
	}
	rows, err := lockItems(ctx, tx, c.ID, in.IDs)
	if err != nil {
		return nil, err
	}
	res := &Result{Outcomes: map[string]int{}}
	for _, it := range rows {
		if !canManage(a) && (it.ReviewerID == nil || *it.ReviewerID != a.MemberID) {
			return nil, engine.ErrForbidden
		}
		var to string
		switch it.Outcome {
		case "idp_todo":
			to = "idp_done"
		case "app_requested":
			to = "manual_done"
		default:
			continue
		}
		q := accesssql.New(tx)
		if err := q.ResolveItem(ctx, accesssql.ResolveItemParams{ID: it.ID, Outcome: to, OutcomeNote: note,
			OutcomeBy: sqlval.OptionalString(a.MemberID)}); err != nil {
			return nil, err
		}
		if to == "manual_done" && it.ApplicationID != nil {
			if err := q.InsertRevokeDoneEvent(ctx, accesssql.InsertRevokeDoneEventParams{ApplicationID: *it.ApplicationID, AccountID: it.AccountID,
				ItemID: it.ID, Roles: rolesOf(it.AppRole), ActorMemberID: sqlval.OptionalString(a.MemberID), Note: note}); err != nil {
				return nil, err
			}
		}
		res.Updated++
		res.Outcomes[to]++
	}
	return res, audited(ctx, tx, a, "access.item.resolve", c.ID, itemsOutcomePayload{Items: res.Updated, Outcomes: res.Outcomes})
}

// Reassign cambia il revisore delle voci ancora da decidere (chi gestisce la campagna).
func (s *Service) Reassign(ctx context.Context, tx pgx.Tx, a engine.Actor, ref string, in IDsInput) (*Result, error) {
	if !canManage(a) {
		return nil, engine.ErrForbidden
	}
	if err := activeMember(ctx, tx, in.ReviewerID, "reviewer_id"); err != nil {
		return nil, err
	}
	c, err := s.load(ctx, tx, a, ref, true)
	if err != nil {
		return nil, err
	}
	if c.Status != "open" {
		return nil, invalid("access.not_open", "status", "si riassegna solo nelle campagne aperte")
	}
	rows, err := lockItems(ctx, tx, c.ID, in.IDs)
	if err != nil {
		return nil, err
	}
	res := &Result{Outcomes: map[string]int{}}
	for _, it := range rows {
		// Chi amministra può affidarsi anche i propri accessi: li rivede d'ufficio (Decide).
		if it.MemberID != nil && *it.MemberID == in.ReviewerID && !(engine.ActsAsAdmin(a) && in.ReviewerID == a.MemberID) {
			return nil, invalid("access.self_review", "reviewer_id", "nessuno rivede i propri accessi")
		}
		if it.Decision != "pending" {
			continue
		}
		if err := accesssql.New(tx).ReassignItem(ctx, accesssql.ReassignItemParams{ID: it.ID, ReviewerID: &in.ReviewerID}); err != nil {
			return nil, err
		}
		res.Updated++
	}
	if res.Updated > 0 && in.ReviewerID != a.MemberID {
		if err := s.notifyCampaign(ctx, tx, c, "review_assigned", []string{in.ReviewerID}, res.Updated); err != nil {
			return nil, err
		}
	}
	return res, audited(ctx, tx, a, "access.item.reassign", c.ID, itemsReassignedPayload{Items: res.Updated, Reviewer: in.ReviewerID})
}

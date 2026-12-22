package requirements

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/deadlines"
	"regia/internal/modules/requirements/internal/reqsql"
	"regia/internal/platform/rbac"
	"regia/internal/platform/sqlval"
)

// ---------------------------------------------------------------------------
// La deroga

// exceptionRow è la riga di ext_exception con i dati dell'elemento. Le query che la leggono (per id, per id
// con blocco, per requisito, in scadenza) hanno le stesse colonne.
type exceptionRow = reqsql.ExceptionByIDRow

func loadException(ctx context.Context, tx pgx.Tx, id string, lock bool) (*exceptionRow, error) {
	q := reqsql.New(tx)
	var row exceptionRow
	var err error
	if lock {
		var locked reqsql.ExceptionByIDForUpdateRow
		locked, err = q.ExceptionByIDForUpdate(ctx, id)
		row = exceptionRow(locked)
	} else {
		row, err = q.ExceptionByID(ctx, id)
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.ErrNotFound
	}
	return &row, err
}

// pendingExceptionImpacts: gli impatti già coperti da una deroga in approvazione o in
// vigore (non scaduta), per non chiederne due sulla stessa cella.
func pendingExceptionImpacts(ctx context.Context, tx pgx.Tx, requirementID string, today time.Time) (map[string]bool, error) {
	ids, err := reqsql.New(tx).PendingExceptionImpacts(ctx, reqsql.PendingExceptionImpactsParams{RequirementID: requirementID, Today: today})
	m := map[string]bool{}
	for _, id := range ids {
		m[id] = true
	}
	return m, err
}

func exceptionsOf(ctx context.Context, tx pgx.Tx, requirementID string, st *Settings) ([]ExceptionSummary, error) {
	rows, err := reqsql.New(tx).ExceptionsOfRequirement(ctx, requirementID)
	if err != nil {
		return nil, err
	}
	out := make([]ExceptionSummary, len(rows))
	for i, x := range rows {
		// Gli impatti per chiave.
		keys, err := impactKeys(ctx, tx, x.ImpactIds)
		if err != nil {
			return nil, err
		}
		out[i] = ExceptionSummary{ID: x.ID, Key: x.Key, Stage: x.Stage, Phase: x.Phase, RiskLevel: x.RiskLevel,
			RiskName: riskName(st, x.RiskLevel), ExpiresOn: x.ExpiresOn.Format(time.DateOnly), Impacts: keys, CreatedAt: x.CreatedAt}
	}
	return out, nil
}

func impactKeys(ctx context.Context, tx pgx.Tx, ids []string) ([]string, error) {
	return reqsql.New(tx).ImpactKeys(ctx, ids)
}

func riskName(st *Settings, key string) string {
	if l := st.level(key); l != nil {
		return l.Name
	}
	return key
}

// ExceptionInput chiede una deroga per un requisito.
type ExceptionInput struct {
	Impacts      []string `json:"impacts"` // chiavi o id; vuoto = tutte le celle ancora aperte
	Reason       string   `json:"reason"`
	RiskLevel    string   `json:"risk_level"`
	ExpiresOn    string   `json:"expires_on"`
	Compensating string   `json:"compensating"`
	Submit       *bool    `json:"submit"` // default: si chiede subito l'approvazione
}

// maxDays è la durata massima: quella della classe, se la deroga ne ha una, altrimenti quella delle impostazioni.
func (s *Service) validateException(st *Settings, in *ExceptionInput, maxDays int) (time.Time, *RiskLevel, error) {
	in.Reason, in.Compensating = strings.TrimSpace(in.Reason), strings.TrimSpace(in.Compensating)
	if in.Reason == "" || len(in.Reason) > 10000 {
		return time.Time{}, nil, engine.TooLong("reason", 10000, "la motivazione è obbligatoria (massimo 10000 caratteri)")
	}
	if len(in.Compensating) > 10000 {
		return time.Time{}, nil, engine.InvalidCode("validation.requirements.compensating_too_long", "compensating", "misure compensative troppo lunghe")
	}
	lvl := st.level(in.RiskLevel)
	if lvl == nil {
		keys := make([]string, len(st.RiskLevels))
		for i, l := range st.RiskLevels {
			keys[i] = l.Key
		}
		return time.Time{}, nil, engine.InvalidValue("risk_level", "livello di rischio residuo non ammesso (%s)", strings.Join(keys, ", "))
	}
	exp, err := time.Parse(time.DateOnly, strings.TrimSpace(in.ExpiresOn))
	if err != nil {
		return time.Time{}, nil, engine.DateInvalid("expires_on", "scadenza non valida (AAAA-MM-GG)")
	}
	today := s.today()
	if !exp.After(today) {
		return time.Time{}, nil, engine.InvalidCode("validation.requirements.expires_future", "expires_on", "la scadenza deve essere futura")
	}
	if exp.After(today.AddDate(0, 0, maxDays)) {
		return time.Time{}, nil, engine.InvalidParams("validation.requirements.waiver_max_days", "expires_on", map[string]any{"max": maxDays}, "una deroga dura al massimo %d giorni", maxDays)
	}
	return exp, lvl, nil
}

// RequestException crea la deroga (figlia del requisito) e, salvo submit=false, ne chiede
// subito l'approvazione. La chiede chi realizza: il responsabile del requisito, il team
// dell'impatto o chi ha element.write.
func (s *Service) RequestException(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string, in ExceptionInput) (*ExceptionView, error) {
	el, err := s.resolve(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	if ok, err := typeExists(ctx, tx, ExceptionType); err != nil {
		return nil, err
	} else if !ok {
		return nil, engine.InvalidCode("validation.requirements.waivers_not_configured", "exception", "le deroghe non sono configurate in questo tenant")
	}
	st, err := loadSettings(ctx, tx)
	if err != nil {
		return nil, err
	}
	class, err := s.assignClass(ctx, tx, st, in.RiskLevel, 0)
	if err != nil {
		return nil, err
	}
	exp, lvl, err := s.validateException(st, &in, classMaxDays(st, class))
	if err != nil {
		return nil, err
	}
	rows, err := s.loadCells(ctx, tx, "x.element_id = $1", el.ID)
	if err != nil {
		return nil, err
	}
	pending, err := pendingExceptionImpacts(ctx, tx, el.ID, s.today())
	if err != nil {
		return nil, err
	}
	owner, err := engine.HasRole(ctx, tx, el.ID, actor.MemberID, []string{RoleOwner})
	if err != nil {
		return nil, err
	}
	impacts, err := s.exceptionImpacts(ctx, tx, actor, rows, pending, owner, in)
	if err != nil {
		return nil, err
	}
	ex, err := s.createException(ctx, tx, actor, el, impacts, in, exp, lvl, class, "", 0)
	if err != nil {
		return nil, err
	}
	return s.submitNew(ctx, tx, actor, ex, in.Submit)
}

// exceptionImpacts sceglie le celle del requisito che la deroga copre: quelle indicate (o tutte), non già a posto né con una deroga in corso, e dove chi chiede può agire.
func (s *Service) exceptionImpacts(ctx context.Context, tx pgx.Tx, actor engine.Actor, rows []cellRow, pending map[string]bool, owner bool, in ExceptionInput) ([]string, error) {
	today := s.today()
	var impacts []string
	for _, r := range rows {
		if !r.relevant() {
			continue
		}
		wanted := len(in.Impacts) == 0 || slices.Contains(in.Impacts, r.ImpactKey) || slices.Contains(in.Impacts, r.ImpactID)
		if !wanted {
			continue
		}
		st := r.status(today)
		if st == "verified" || st == "waived" || pending[r.ImpactID] {
			if len(in.Impacts) > 0 {
				return nil, engine.InvalidParams("validation.requirements.impact_already", "impacts", map[string]any{"impact": r.ImpactKey, "status": strings.ToLower(StatusLabels[st])}, "%s è già %s o ha una deroga in corso", r.ImpactKey, strings.ToLower(StatusLabels[st]))
			}
			continue
		}
		if !owner && !actor.Has(rbac.ElementWrite) {
			impl, err := implementer(ctx, tx, r.ImpactID, actor.MemberID, nil)
			if err != nil {
				return nil, err
			}
			if !impl {
				return nil, engine.ErrForbidden
			}
		}
		impacts = append(impacts, r.ImpactID)
	}
	if len(impacts) == 0 {
		return nil, engine.InvalidCode("validation.requirements.waiver_no_cells", "impacts", "nessuna cella del requisito da coprire con una deroga")
	}
	if len(in.Impacts) > 0 && len(impacts) != len(slices.Compact(slices.Sorted(slices.Values(in.Impacts)))) {
		return nil, engine.InvalidCode("validation.requirements.waiver_not_cells", "impacts", "alcuni impatti non sono celle del requisito")
	}
	return impacts, nil
}

// assignClass assegna la classe a una deroga nuova (o a un rinnovo, con il numero del rinnovo): la prima la cui
// condizione è vera per il livello di rischio indicato. Nil se non ci sono classi o nessuna vale.
func (s *Service) assignClass(ctx context.Context, tx pgx.Tx, st *Settings, riskKey string, renewal int) (*deadlines.Class, error) {
	if st.level(riskKey) == nil {
		return nil, nil // il livello non valido lo segnala la validazione
	}
	return deadlines.Assign(ctx, tx, deadlines.Case{Tipo: deadlines.RequirementKind, LivelloRischio: riskKey, Rinnovo: renewal})
}

func classMaxDays(st *Settings, c *deadlines.Class) int {
	if c != nil {
		return c.MaxDays
	}
	return st.MaxExceptionDays
}

// createException scrive l'elemento deroga con i suoi ruoli e la prima storia, senza chiedere l'approvazione.
// renewalOf è la deroga che si rinnova (vuoto per una deroga nuova), renewals quante volte la catena è già stata rinnovata.
func (s *Service) createException(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, impacts []string, in ExceptionInput,
	exp time.Time, lvl *RiskLevel, class *deadlines.Class, renewalOf string, renewals int) (*engine.Element, error) {
	info, err := loadInfo(ctx, tx, el.ID)
	if err != nil {
		return nil, err
	}
	var classID *string
	if class != nil {
		classID = &class.ID
	}
	title := "Deroga · " + info.Title
	if len(title) > 500 {
		title = title[:497] + "…"
	}
	ex, err := s.eng.Create(ctx, tx, actor, engine.CreateInput{SpaceKey: SpaceKey, TypeKey: ExceptionType, Title: title, BodyText: in.Reason,
		ParentID: el.ID, DeferStart: true})
	if err != nil {
		return nil, err
	}
	// Una deroga su un requisito di progetto o di work package senza richiesta d'origine ha il progetto al
	// posto della richiesta (ext_exception.request_id può essere vuoto, project_id no in quel caso).
	if err := reqsql.New(tx).InsertException(ctx, reqsql.InsertExceptionParams{ElementID: ex.ID, RequirementID: el.ID,
		RequestID: sqlval.OptionalString(info.RequestID), ProjectID: info.ProjectID, ImpactIds: impacts, Reason: in.Reason, RiskLevel: lvl.Key,
		RiskScore: int32(lvl.Score), Compensating: in.Compensating, ExpiresOn: exp, RequestedBy: sqlval.OptionalString(actor.MemberID),
		WaiverClassID: classID, RenewalOf: sqlval.OptionalString(renewalOf), RenewalCount: int32(renewals)}); err != nil {
		return nil, err
	}
	// Ruoli: chi chiede; responsabile e verificatori del requisito; lo sponsor della
	// richiesta (accetta il rischio residuo sopra la soglia, secondo la politica).
	if err := setRole(ctx, tx, actor, ex.ID, RoleRequester, actor.MemberID, ""); err != nil {
		return nil, err
	}
	for _, c := range []struct{ role, from string }{{RoleOwner, el.ID}, {RoleVerifier, el.ID}, {"sponsor", info.RequestID}, {"sponsor", sqlval.Deref(info.ProjectID)}} {
		hs, err := holdersOf(ctx, tx, []string{c.role}, c.from)
		if err != nil {
			return nil, err
		}
		for _, h := range hs {
			if err := h.assign(ctx, tx, actor, ex.ID, c.role); err != nil {
				return nil, err
			}
		}
	}
	if ex, err = s.eng.StartProcess(ctx, tx, actor, ex); err != nil {
		return nil, err
	}
	act, event := "requested", "exception.create"
	if renewalOf != "" {
		act, event = "renewal_requested", "exception.renew"
	}
	if err := engine.AddActivity(ctx, tx, el.ID, actor.MemberID, "exception", act,
		exceptionRequestedActivity{Exception: ex.Key, Risk: lvl.Name, ExpiresOn: exp.Format(time.DateOnly), Renewal: renewals}, nil); err != nil {
		return nil, err
	}
	if err := audited(ctx, tx, actor, event, ExceptionType, ex.ID, exceptionRequestedAudit{Requirement: el.ID,
		Impacts: impacts, Risk: lvl.Key, ExpiresOn: exp.Format(time.DateOnly), RenewalOf: renewalOf, RenewalCount: renewals,
		Class: classKey(class)}); err != nil {
		return nil, err
	}
	return ex, nil
}

func classKey(c *deadlines.Class) string {
	if c == nil {
		return ""
	}
	return c.Key
}

// submitNew chiede l'approvazione della deroga appena creata (salvo submit=false) e ne restituisce la vista.
func (s *Service) submitNew(ctx context.Context, tx pgx.Tx, actor engine.Actor, ex *engine.Element, submit *bool) (*ExceptionView, error) {
	if submit == nil || *submit {
		phase, err := s.phaseFor(ctx, tx, ex, ActionException, "submitted")
		if err != nil {
			return nil, err
		}
		if phase == "" {
			return nil, engine.InvalidCode("validation.requirements.process_no_waiver_stage", "process", "il processo delle deroghe non ha una fase con l'azione exception_stage submitted")
		}
		if _, err := s.eng.Transition(ctx, tx, actor, ex.ID, phase, "", engine.TransitionOpts{}); err != nil {
			return nil, err
		}
	}
	return s.ExceptionView(ctx, tx, actor, ex.ID)
}

// ExceptionUpdate modifica una deroga in bozza (per esempio per rinnovarla dopo la scadenza).
type ExceptionUpdate struct {
	Reason       *string `json:"reason"`
	RiskLevel    *string `json:"risk_level"`
	ExpiresOn    *string `json:"expires_on"`
	Compensating *string `json:"compensating"`
}

// UpdateException modifica motivazione, rischio, scadenza e misure di una deroga in bozza.
// Solo chi l'ha chiesta.
func (s *Service) UpdateException(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string, in ExceptionUpdate) (*ExceptionView, error) {
	el, err := s.eng.Get(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	if el.TypeKey != ExceptionType {
		return nil, engine.ErrNotFound
	}
	x, err := loadException(ctx, tx, el.ID, true)
	if err != nil {
		return nil, err
	}
	ok, err := engine.HasRole(ctx, tx, el.ID, actor.MemberID, []string{RoleRequester})
	if err != nil {
		return nil, err
	}
	if !ok && !engine.ActsAsAdmin(actor) {
		return nil, engine.ErrForbidden
	}
	if x.Stage != "draft" {
		return nil, engine.InvalidCode("validation.requirements.waiver_only_draft", "stage", "si modifica solo una deroga in bozza")
	}
	if !ok {
		// Chi amministra l'organizzazione modifica d'ufficio la deroga di un altro (engine/by_admin.go).
		ids, names, err := engine.RoleHolders(ctx, tx, el.ID, []string{RoleRequester})
		if err != nil {
			return nil, err
		}
		if err := engine.RecordByAdmin(ctx, tx, actor, engine.ByAdmin{Action: "exception.edit", ElementID: el.ID, Once: true,
			InPlaceOf: engine.InPlaceOfRole(names, "chi ha chiesto la deroga"), Members: ids}); err != nil {
			return nil, err
		}
	}
	st, err := loadSettings(ctx, tx)
	if err != nil {
		return nil, err
	}
	ei := ExceptionInput{Reason: x.Reason, RiskLevel: x.RiskLevel, ExpiresOn: x.ExpiresOn.Format(time.DateOnly), Compensating: x.Compensating}
	for _, p := range []struct {
		dst *string
		src *string
	}{{&ei.Reason, in.Reason}, {&ei.RiskLevel, in.RiskLevel}, {&ei.ExpiresOn, in.ExpiresOn}, {&ei.Compensating, in.Compensating}} {
		if p.src != nil {
			*p.dst = *p.src
		}
	}
	class, err := deadlines.ClassByID(ctx, tx, sqlval.Deref(x.WaiverClassID))
	if err != nil {
		return nil, err
	}
	exp, lvl, err := s.validateException(st, &ei, classMaxDays(st, class))
	if err != nil {
		return nil, err
	}
	if err := reqsql.New(tx).UpdateException(ctx, reqsql.UpdateExceptionParams{ElementID: el.ID, Reason: ei.Reason, RiskLevel: lvl.Key,
		RiskScore: int32(lvl.Score), ExpiresOn: exp, Compensating: ei.Compensating}); err != nil {
		return nil, err
	}
	if err := engine.AddActivity(ctx, tx, el.ID, actor.MemberID, "exception", "updated",
		exceptionUpdatedActivity{Risk: lvl.Name, ExpiresOn: exp.Format(time.DateOnly)}, nil); err != nil {
		return nil, err
	}
	if err := audited(ctx, tx, actor, "exception.update", ExceptionType, el.ID, exceptionUpdatedActivity{Risk: lvl.Key, ExpiresOn: exp.Format(time.DateOnly)}); err != nil {
		return nil, err
	}
	return s.ExceptionView(ctx, tx, actor, el.ID)
}

// ExceptionView è la pagina della deroga.
type ExceptionView struct {
	Element        *engine.Element `json:"element"`
	Key            string          `json:"key"`
	RequirementKey string          `json:"requirement_key"`
	RequirementTtl string          `json:"requirement_title"`
	Impacts        []string        `json:"impacts"`
	Reason         string          `json:"reason"`
	RiskLevel      string          `json:"risk_level"`
	RiskName       string          `json:"risk_name"`
	RiskScore      int             `json:"risk_score"`
	Compensating   string          `json:"compensating"`
	ExpiresOn      string          `json:"expires_on"`
	DaysLeft       int             `json:"days_left"`
	Stage          string          `json:"stage"`
	Phase          string          `json:"phase"`
	RequestedBy    *string         `json:"requested_by"`
	ApprovedAt     *time.Time      `json:"approved_at"`
	ClosedAt       *time.Time      `json:"closed_at"`
	Settings       *Settings       `json:"settings"`
	Can            exceptionCan    `json:"can"`
	// Classe di deroga assegnata, rinnovi usati e massimi (nil: nessun massimo), la deroga rinnovata e quella che la rinnova.
	Class        *deadlines.Class `json:"class"`
	RenewalCount int              `json:"renewal_count"`
	MaxRenewals  *int             `json:"max_renewals"`
	RenewalOf    *string          `json:"renewal_of"`
	RenewedBy    *string          `json:"renewed_by"`
}

// ExceptionView restituisce la deroga.
func (s *Service) ExceptionView(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) (*ExceptionView, error) {
	el, err := s.eng.Get(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	if el.TypeKey != ExceptionType {
		return nil, engine.ErrNotFound
	}
	x, err := loadException(ctx, tx, el.ID, false)
	if err != nil {
		return nil, err
	}
	st, err := loadSettings(ctx, tx)
	if err != nil {
		return nil, err
	}
	keys, err := impactKeys(ctx, tx, x.ImpactIds)
	if err != nil {
		return nil, err
	}
	requester, err := engine.HasRole(ctx, tx, el.ID, actor.MemberID, []string{RoleRequester})
	if err != nil {
		return nil, err
	}
	class, err := deadlines.ClassByID(ctx, tx, sqlval.Deref(x.WaiverClassID))
	if err != nil {
		return nil, err
	}
	renewals, err := reqsql.New(tx).ExceptionRenewals(ctx, reqsql.ExceptionRenewalsParams{ElementID: el.ID, RenewalOf: sqlval.Deref(x.RenewalOf)})
	if err != nil {
		return nil, err
	}
	renewedBy, renewalOf := renewals.RenewedBy, renewals.RenewalOf
	var maxR *int
	if class != nil {
		maxR = &class.MaxRenewals
	}
	return &ExceptionView{Class: class, RenewalCount: int(x.RenewalCount), MaxRenewals: maxR, RenewalOf: renewalOf, RenewedBy: renewedBy, Element: el, Key: x.Key, RequirementKey: x.RequirementKey, RequirementTtl: x.RequirementTitle, Impacts: keys,
		Reason: x.Reason, RiskLevel: x.RiskLevel, RiskName: riskName(st, x.RiskLevel), RiskScore: int(x.RiskScore), Compensating: x.Compensating,
		ExpiresOn: x.ExpiresOn.Format(time.DateOnly), DaysLeft: int(x.ExpiresOn.Sub(s.today()).Hours() / 24), Stage: x.Stage, Phase: x.Phase,
		RequestedBy: x.RequestedByName, ApprovedAt: x.ApprovedAt, ClosedAt: x.ClosedAt, Settings: st,
		Can: exceptionCan{Edit: (requester || engine.ActsAsAdmin(actor)) && x.Stage == "draft", ByAdmin: !requester && engine.ActsAsAdmin(actor)}}, nil
}

func (s *Service) exceptionFacts(ctx context.Context, tx pgx.Tx, el *engine.Element, f engine.Facts) error {
	x, err := loadException(ctx, tx, el.ID, false)
	if errors.Is(err, engine.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	st, err := loadSettings(ctx, tx)
	if err != nil {
		return err
	}
	f.Set("risk", x.RiskLevel, riskName(st, x.RiskLevel))
	f.Set("risk_score", int(x.RiskScore))
	f.Set("due_date", x.ExpiresOn)
	f.Set("days_to_due", int(x.ExpiresOn.Sub(s.today()).Hours()/24))
	denied, err := deadlines.RatificationDenied(ctx, tx, el.ID)
	if err != nil {
		return err
	}
	f.Set("ratification_denied", denied)
	return nil
}

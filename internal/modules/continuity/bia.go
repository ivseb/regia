package continuity

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/continuity/internal/continuitysql"
	"regia/internal/platform/audit"
	"regia/internal/platform/i18n"
	"regia/internal/platform/rbac"
	"regia/internal/platform/sqlval"
)

// Impacts è la griglia della BIA: categoria → orizzonte → livello.
type Impacts map[string]map[string]int

// Proposal è ciò che il sistema propone dalla griglia; la persona conferma o corregge.
type Proposal struct {
	MTPD     *int    `json:"mtpd_minutes"`
	RTO      *int    `json:"rto_minutes"`
	Critical bool    `json:"critical"`
	Category *string `json:"category"` // categoria che raggiunge per prima l'intollerabile
	Horizon  *string `json:"horizon"`
}

// propose: MTPD = primo orizzonte (per durata) in cui una categoria raggiunge il suo livello
// intollerabile; RTO = l'orizzonte precedente (metà del primo, se è il primo); senza
// intollerabile, MTPD assente e RTO = ultimo orizzonte. Critica se l'MTPD sta entro la soglia.
func propose(cfg *Config, imp Impacts) *Proposal {
	if len(imp) == 0 || len(cfg.Horizons) == 0 {
		return nil
	}
	p := &Proposal{}
	for i, h := range cfg.Horizons {
		for _, c := range cfg.Categories {
			lv, ok := imp[c.Key][h.Key]
			if !ok || lv < c.Intolerable {
				continue
			}
			mtpd := h.Minutes
			rto := h.Minutes / 2
			if i > 0 {
				rto = cfg.Horizons[i-1].Minutes
			}
			ck, hk := c.Key, h.Key
			p.MTPD, p.RTO, p.Category, p.Horizon = &mtpd, &rto, &ck, &hk
			p.Critical = mtpd <= cfg.CriticalMTPDMinutes
			return p
		}
	}
	last := cfg.Horizons[len(cfg.Horizons)-1].Minutes
	p.RTO = &last
	return p
}

// complete dice se la griglia ha un livello per ogni categoria e orizzonte.
func complete(cfg *Config, imp Impacts) bool {
	for _, c := range cfg.Categories {
		for _, h := range cfg.Horizons {
			if _, ok := imp[c.Key][h.Key]; !ok {
				return false
			}
		}
	}
	return true
}

func validImpacts(cfg *Config, imp Impacts) error {
	for ck, row := range imp {
		var cat *Category
		for i := range cfg.Categories {
			if cfg.Categories[i].Key == ck {
				cat = &cfg.Categories[i]
			}
		}
		if cat == nil {
			return engine.InvalidParams("validation.continuity.config", "impacts", nil, "categoria %q non configurata", ck)
		}
		for hk, lv := range row {
			okH := false
			for _, h := range cfg.Horizons {
				okH = okH || h.Key == hk
			}
			okL := false
			for _, l := range cat.Levels {
				okL = okL || l.Value == lv
			}
			if !okH || !okL {
				return engine.InvalidParams("validation.continuity.config", "impacts", nil, "orizzonte %q o livello %d non configurati", hk, lv)
			}
		}
	}
	return nil
}

// BIABrief è la BIA in un elenco: valori in vigore (approvati) o, senza approvazione, la bozza.
type BIABrief struct {
	ID              string     `json:"id"`
	Key             string     `json:"key"`
	State           string     `json:"state"`
	StateCategory   string     `json:"state_category"`
	Critical        *bool      `json:"critical"`
	MTPD            *int       `json:"mtpd_minutes"`
	RTO             *int       `json:"rto_minutes"`
	RPO             *int       `json:"rpo_minutes"`
	ApprovedVersion *int       `json:"approved_version"`
	ApprovedAt      *time.Time `json:"approved_at"`
	ReviewDue       *string    `json:"review_due"`
}

func (m *model) biaBrief(bn *biaN) *BIABrief {
	if bn == nil {
		return nil
	}
	b := &BIABrief{ID: bn.ID, Key: bn.Key, State: bn.State, StateCategory: bn.StateCat, Critical: bn.Critical, MTPD: bn.MTPD, RTO: bn.RTO, RPO: bn.RPO}
	if v := bn.Approved; v != nil {
		c := v.Critical
		b.Critical, b.MTPD, b.RTO, b.RPO = &c, v.MTPD, v.RTO, v.RPO
		b.ApprovedVersion, b.ApprovedAt = &v.Version, &v.At
		due := v.At.AddDate(0, m.cfg.BIAReviewMonths, 0).Format(time.DateOnly)
		b.ReviewDue = &due
	}
	return b
}

// BIAApproved è la versione in vigore.
type BIAApproved struct {
	Version  int       `json:"version"`
	At       time.Time `json:"at"`
	By       *string   `json:"by"`
	MTPD     *int      `json:"mtpd_minutes"`
	RTO      *int      `json:"rto_minutes"`
	RPO      *int      `json:"rpo_minutes"`
	Critical bool      `json:"critical"`
}

// BIAVersion è una versione approvata nello storico.
type BIAVersion struct {
	BIAApproved
	SettingsVersion int `json:"settings_version"`
}

// BIAApp è un'applicazione della capability con il confronto dei valori.
type BIAApp struct {
	Ref
	RTO   *int  `json:"rto_minutes"`
	RPO   *int  `json:"rpo_minutes"`
	RTOOK *bool `json:"rto_ok"`
	RPOOK *bool `json:"rpo_ok"`
}

// BIAView è il dettaglio della BIA.
type BIAView struct {
	ID              string        `json:"id"`
	Key             string        `json:"key"`
	Title           string        `json:"title"`
	State           string        `json:"state"`
	StateCategory   string        `json:"state_category"`
	Capability      Ref           `json:"capability"`
	Owner           *string       `json:"owner"` // titolare: chi l'ha avviata, se non è passata ad altri
	Impacts         Impacts       `json:"impacts"`
	Critical        *bool         `json:"critical"`
	CriticalReason  string        `json:"critical_reason"`
	MTPD            *int          `json:"mtpd_minutes"`
	RTO             *int          `json:"rto_minutes"`
	RPO             *int          `json:"rpo_minutes"`
	Notes           string        `json:"notes"`
	Proposal        *Proposal     `json:"proposal"`
	SettingsVersion int           `json:"settings_version"`
	Config          Config        `json:"config"`
	ConfigChanged   bool          `json:"config_changed"`
	Approved        *BIAApproved  `json:"approved"`
	Versions        []BIAVersion  `json:"versions"`
	Applications    []BIAApp      `json:"applications"`
	Can             BIAViewAccess `json:"can"`
}

// BIAViewAccess sono le azioni sulla BIA.
type BIAViewAccess struct {
	Conflict bool `json:"conflict,omitempty"`
	Edit     bool `json:"edit"`
	Approve  bool `json:"approve"`
}

func cmpOK(declared, required *int) *bool {
	if declared == nil || required == nil {
		return nil
	}
	ok := *declared <= *required
	return &ok
}

// biaElement legge l'elemento e controlla che sia una BIA.
func (s *Service) biaElement(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) (*engine.Element, error) {
	el, err := s.eng.Get(ctx, tx, actor, strings.TrimSpace(ref))
	if err != nil {
		return nil, err
	}
	if el.TypeKey != BIAType {
		return nil, engine.NotFound("ref", "", "BIA %q inesistente", ref)
	}
	return el, nil
}

// BIA restituisce il dettaglio della BIA.
func (s *Service) BIA(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) (*BIAView, error) {
	if !canRead(actor) {
		return nil, engine.ErrForbidden
	}
	el, err := s.biaElement(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	cfg, version, err := loadConfig(ctx, tx)
	if err != nil {
		return nil, err
	}
	v := &BIAView{ID: el.ID, Key: el.Key, Title: el.Title, State: el.State, StateCategory: el.StateCategory, Config: *cfg, Versions: []BIAVersion{}, Applications: []BIAApp{}}
	q := continuitysql.New(tx)
	if err := fillBIADetail(ctx, q, el, ref, v); err != nil {
		return nil, err
	}
	v.Proposal = propose(cfg, v.Impacts)
	v.ConfigChanged = version > 0 && v.SettingsVersion != version
	if err := fillBIAVersions(ctx, q, el.ID, v); err != nil {
		return nil, err
	}
	m, err := loadModel(ctx, tx, s.Now())
	if err != nil {
		return nil, err
	}
	fillBIAApplications(m, v)
	conflict, e := preparedBIA(ctx, tx, actor, el.ID)
	if e != nil {
		return nil, e
	}
	v.Can = BIAViewAccess{Conflict: conflict, Edit: actor.Has(PermWrite) && el.StateCategory == "todo", Approve: (engine.ActsAsAdmin(actor) || actor.Has(PermApprove) && !conflict) && el.StateCategory == "in_progress"}
	return v, nil
}

// fillBIADetail legge i dati della BIA, gli impatti e il nome del responsabile.
func fillBIADetail(ctx context.Context, q *continuitysql.Queries, el *engine.Element, ref string, v *BIAView) error {
	d, err := q.BIADetail(ctx, el.ID)
	if errors.Is(err, pgx.ErrNoRows) {
		return engine.NotFound("ref", "", "BIA %q senza dati", ref)
	}
	if err != nil {
		return err
	}
	v.Capability = Ref{ID: d.CapabilityID, Key: d.Ref, Title: d.Title}
	v.Critical, v.CriticalReason, v.MTPD, v.RTO, v.RPO = d.Critical, d.CriticalReason, intOf(d.MtpdMinutes), intOf(d.RtoMinutes), intOf(d.RpoMinutes)
	v.Notes, v.SettingsVersion = d.Notes, int(d.SettingsVersion)
	if err := json.Unmarshal(d.Impacts, &v.Impacts); err != nil {
		return err
	}
	if v.Impacts == nil {
		v.Impacts = Impacts{}
	}
	if el.AssigneeID != nil {
		name, err := q.MemberName(ctx, *el.AssigneeID)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if err == nil {
			v.Owner = &name
		}
	}
	return nil
}

// fillBIAVersions carica le versioni approvate; la più recente è quella in vigore.
func fillBIAVersions(ctx context.Context, q *continuitysql.Queries, id string, v *BIAView) error {
	versions, err := q.BIAVersions(ctx, id)
	if err != nil {
		return err
	}
	for _, r := range versions {
		v.Versions = append(v.Versions, BIAVersion{SettingsVersion: int(r.SettingsVersion), BIAApproved: BIAApproved{Version: int(r.Version), At: r.ApprovedAt,
			By: r.ApprovedBy, MTPD: intOf(r.MtpdMinutes), RTO: intOf(r.RtoMinutes), RPO: intOf(r.RpoMinutes), Critical: r.Critical}})
	}
	if len(v.Versions) > 0 {
		a := v.Versions[0].BIAApproved
		v.Approved = &a
	}
	return nil
}

// fillBIAApplications confronta RTO e RPO delle applicazioni con quelli richiesti dalla BIA (l'approvata, se c'è).
func fillBIAApplications(m *model, v *BIAView) {
	reqRTO, reqRPO := v.RTO, v.RPO
	if v.Approved != nil {
		reqRTO, reqRPO = v.Approved.RTO, v.Approved.RPO
	}
	for _, a := range m.appsOfCap(v.Capability.ID) {
		v.Applications = append(v.Applications, BIAApp{Ref: a.Ref, RTO: a.RTO, RPO: a.RPO, RTOOK: cmpOK(a.RTO, reqRTO), RPOOK: cmpOK(a.RPO, reqRPO)})
	}
}

// BIAInput crea la BIA di una capability.
type BIAInput struct {
	Capability string `json:"capability"`
}

// CreateBIA avvia la BIA di una capability (continuity.write).
func (s *Service) CreateBIA(ctx context.Context, tx pgx.Tx, actor engine.Actor, in BIAInput) (*BIAView, error) {
	if !actor.Has(PermWrite) {
		return nil, engine.ErrForbidden
	}
	if err := requireReady(ctx, tx); err != nil {
		return nil, err
	}
	c, err := s.eng.Get(ctx, tx, actor, strings.TrimSpace(in.Capability))
	if err != nil {
		return nil, engine.NotFound("capability", "", "capability %q inesistente", in.Capability)
	}
	if c.TypeKey != CapabilityType {
		return nil, engine.InvalidCode("validation.continuity.not_capability", "capability", "la BIA si fa su una capability")
	}
	existing, err := continuitysql.New(tx).ExistingBIA(ctx, c.ID)
	if err == nil {
		// I parametri di traduzione dell'errore sono dati liberi del motore: restano una mappa.
		return nil, engine.InvalidParams("validation.continuity.bia_exists", "capability", map[string]any{"key": existing}, "la capability ha già la BIA %s", existing)
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	_, version, err := loadConfig(ctx, tx)
	if err != nil {
		return nil, err
	}
	lang := i18n.Lang(ctx)
	// Chi avvia la BIA ne è il titolare finché non la passa ad altri: senza, la BIA non
	// compariva nel lavoro di nessuno.
	el, err := s.eng.Create(ctx, tx, actor, engine.CreateInput{SpaceKey: SpaceKey, TypeKey: BIAType,
		Title: i18n.T(lang, "continuity.bia.title", i18n.P{"capability": c.Title}), AssigneeID: actor.MemberID, DeferStart: true})
	if err != nil {
		return nil, err
	}
	if err := continuitysql.New(tx).InsertBIA(ctx, continuitysql.InsertBIAParams{ElementID: el.ID, CapabilityID: c.ID, SettingsVersion: int32(max(version, 1))}); err != nil {
		return nil, err
	}
	if _, err := s.eng.StartProcess(ctx, tx, actor, el); err != nil {
		return nil, err
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "continuity.bia.create", EntityType: BIAType, EntityID: el.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, biaCreateAudit{Capability: c.Key}); err != nil {
		return nil, err
	}
	if err := addPreparer(ctx, tx, el.ID, actor.MemberID); err != nil {
		return nil, err
	}
	return s.BIA(ctx, tx, actor, el.ID)
}

// biaCreateAudit è il dato registrato all'avvio di una BIA.
type biaCreateAudit struct {
	Capability string `json:"capability"`
}

// biaApproveAudit è il dato registrato quando la versione della BIA viene congelata.
type biaApproveAudit struct {
	Version int    `json:"version"`
	RTO     *int32 `json:"rto_minutes"`
	RPO     *int32 `json:"rpo_minutes"`
	MTPD    *int32 `json:"mtpd_minutes"`
}

// addPreparer ricorda chi ha preparato questa versione, per la separazione fra chi prepara e chi approva.
func addPreparer(ctx context.Context, tx pgx.Tx, biaID, memberID string) error {
	if memberID == "" {
		return nil
	}
	return continuitysql.New(tx).AddPreparer(ctx, continuitysql.AddPreparerParams{BiaID: biaID, MemberID: memberID})
}

// optInt distingue un campo assente da uno messo a null.
type optInt struct {
	Set bool
	V   *int
}

// UnmarshalJSON segna il campo come presente anche quando il valore è null, così un aggiornamento parziale distingue «non toccare» da «svuota».
func (o *optInt) UnmarshalJSON(b []byte) error {
	o.Set = true
	return json.Unmarshal(b, &o.V)
}

type optBool struct {
	Set bool
	V   *bool
}

// UnmarshalJSON segna il campo come presente anche quando il valore è null, così un aggiornamento parziale distingue «non toccare» da «svuota».
func (o *optBool) UnmarshalJSON(b []byte) error {
	o.Set = true
	return json.Unmarshal(b, &o.V)
}

// BIAUpdate sono i campi modificabili in bozza.
type BIAUpdate struct {
	Impacts        *Impacts `json:"impacts"`
	Critical       optBool  `json:"critical"`
	CriticalReason *string  `json:"critical_reason"`
	MTPD           optInt   `json:"mtpd_minutes"`
	RTO            optInt   `json:"rto_minutes"`
	RPO            optInt   `json:"rpo_minutes"`
	Notes          *string  `json:"notes"`
}

func checkMinutes(field string, o optInt) error {
	if o.Set && o.V != nil && (*o.V < 0 || *o.V > 5256000) {
		return engine.OutOfRange(field, 0, 5256000, "minuti fuori intervallo")
	}
	return nil
}

// UpdateBIA modifica la BIA in bozza (continuity.write).
func (s *Service) UpdateBIA(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string, in BIAUpdate) (*BIAView, error) {
	if !actor.Has(PermWrite) {
		return nil, engine.ErrForbidden
	}
	el, err := s.biaElement(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	if el.StateCategory != "todo" {
		return nil, engine.InvalidCode("validation.continuity.bia_locked", "state", "la BIA si modifica solo in bozza: usa «Aggiorna la BIA» per una versione nuova")
	}
	cfg, version, err := loadConfig(ctx, tx)
	if err != nil {
		return nil, err
	}
	for f, o := range map[string]optInt{"mtpd_minutes": in.MTPD, "rto_minutes": in.RTO, "rpo_minutes": in.RPO} {
		if err := checkMinutes(f, o); err != nil {
			return nil, err
		}
	}
	var impacts []byte
	if in.Impacts != nil {
		if err := validImpacts(cfg, *in.Impacts); err != nil {
			return nil, err
		}
		if impacts, err = json.Marshal(*in.Impacts); err != nil {
			return nil, err
		}
	}
	if in.CriticalReason != nil && len(*in.CriticalReason) > 4000 {
		return nil, engine.TooLong("critical_reason", 4000, "motivazione troppo lunga")
	}
	if in.Notes != nil && len(*in.Notes) > 20000 {
		return nil, engine.TooLong("notes", 20000, "note troppo lunghe")
	}
	q := continuitysql.New(tx)
	// I minuti hanno già passato checkMinutes (0–5256000): la conversione a 32 bit non perde nulla.
	if err := q.UpdateBIA(ctx, continuitysql.UpdateBIAParams{Impacts: impacts, CriticalSet: in.Critical.Set, Critical: in.Critical.V,
		CriticalReason: in.CriticalReason, MtpdSet: in.MTPD.Set, Mtpd: int32Of(in.MTPD.V), RtoSet: in.RTO.Set, Rto: int32Of(in.RTO.V),
		RpoSet: in.RPO.Set, Rpo: int32Of(in.RPO.V), Notes: in.Notes, SettingsVersion: int32(max(version, 1)), ElementID: el.ID}); err != nil {
		return nil, err
	}
	if err := q.TouchElement(ctx, continuitysql.TouchElementParams{ID: el.ID, UpdatedBy: sqlval.OptionalString(actor.MemberID)}); err != nil {
		return nil, err
	}
	if err := audit.Append(ctx, tx, audit.Event{Action: "continuity.bia.update", EntityType: BIAType, EntityID: el.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}); err != nil {
		return nil, err
	}
	if err := addPreparer(ctx, tx, el.ID, actor.MemberID); err != nil {
		return nil, err
	}
	return s.BIA(ctx, tx, actor, el.ID)
}

// ApproveInput è l'approvazione della BIA.
type ApproveInput struct {
	Comment string `json:"comment"`
}

// ApproveBIA approva la BIA in revisione (continuity.approve): il passaggio è di sistema, così
// solo chi ha il permesso lo esegue; l'aggancio afterTransition congela la versione.
func (s *Service) ApproveBIA(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string, in ApproveInput) (*BIAView, error) {
	if !actor.Has(PermApprove) && !engine.ActsAsAdmin(actor) {
		return nil, engine.ErrForbidden
	}
	el, err := s.biaElement(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	if el.StateCategory != "in_progress" {
		return nil, engine.InvalidCode("validation.continuity.bia_locked", "state", "si approva una BIA in revisione")
	}
	// La fase di arrivo è la prima «conclusa» del processo della BIA (il nome si può cambiare).
	if conflict, e := preparedBIA(ctx, tx, actor, el.ID); e != nil {
		return nil, e
	} else if conflict {
		if !engine.ActsAsAdmin(actor) {
			return nil, engine.Invalid("approval", "La BIA deve essere approvata da una persona diversa da chi ha preparato questa versione")
		}
		if e = engine.RecordByAdmin(ctx, tx, actor, engine.ByAdmin{ElementID: el.ID, Action: "continuity.bia.approve", Reason: in.Comment, NeedReason: true}); e != nil {
			return nil, e
		}
	}
	to := PhaseBIAApproved
	if phases, _, err := s.eng.Phases(ctx, tx, el); err == nil {
		for _, p := range phases {
			if p.Category == "done" && !p.OffPath {
				to = p.Name
				break
			}
		}
	}
	if _, err := s.eng.Transition(ctx, tx, actor, el.ID, to, in.Comment, engine.TransitionOpts{System: true}); err != nil {
		return nil, err
	}
	return s.BIA(ctx, tx, actor, el.ID)
}

// guardBIA: griglia completa e RTO/RPO indicati.
func (s *Service) guardBIA(ctx context.Context, tx pgx.Tx, el *engine.Element) error {
	r, err := continuitysql.New(tx).BIAForGuard(ctx, el.ID)
	if errors.Is(err, pgx.ErrNoRows) {
		return engine.InvalidCode("validation.continuity.bia_incomplete", "impacts", "BIA senza dati")
	}
	if err != nil {
		return err
	}
	var imp Impacts
	if err := json.Unmarshal(r.Impacts, &imp); err != nil {
		return err
	}
	cfg, _, err := loadConfig(ctx, tx)
	if err != nil {
		return err
	}
	if !complete(cfg, imp) || r.RtoMinutes == nil || r.RpoMinutes == nil {
		return engine.InvalidCode("validation.continuity.bia_incomplete", "impacts", "compila tutta la griglia degli impatti e indica RTO e RPO")
	}
	return nil
}

// freezeBIA congela la versione approvata.
func (s *Service) freezeBIA(ctx context.Context, tx pgx.Tx, ev engine.TransitionEvent) error {
	el := ev.Element
	q := continuitysql.New(tx)
	snap, err := q.BIASnapshot(ctx, el.ID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	version, err := q.InsertBIAVersion(ctx, continuitysql.InsertBIAVersionParams{BiaID: el.ID, Snapshot: snap.Snapshot, Critical: snap.Critical != nil && *snap.Critical,
		Mtpd: snap.MtpdMinutes, Rto: snap.RtoMinutes, Rpo: snap.RpoMinutes, SettingsVersion: snap.SettingsVersion, ApprovedBy: sqlval.OptionalString(ev.Actor.MemberID)})
	if err != nil {
		return err
	}
	if err := q.ClearPreparers(ctx, el.ID); err != nil {
		return err
	}
	return audit.AppendPayload(ctx, tx, audit.Event{Action: "continuity.bia.approve", EntityType: BIAType, EntityID: el.ID,
		ActorAccountID: ev.Actor.AccountID, ActorMemberID: ev.Actor.MemberID, IP: ev.Actor.IP},
		biaApproveAudit{Version: int(version), RTO: snap.RtoMinutes, RPO: snap.RpoMinutes, MTPD: snap.MtpdMinutes})
}

// afterTransition: BIA approvata → versione congelata; test con esito → evidenza.
func (s *Service) afterTransition(ctx context.Context, tx pgx.Tx, ev engine.TransitionEvent) error {
	switch ev.Element.TypeKey {
	case BIAType:
		if ev.Element.StateCategory == "done" {
			return s.freezeBIA(ctx, tx, ev)
		}
	case ResTestType:
		return s.testTransition(ctx, tx, ev)
	}
	return nil
}

func preparedBIA(ctx context.Context, tx pgx.Tx, a engine.Actor, id string) (bool, error) {
	opt, err := rbac.Governance(ctx, tx)
	if err != nil || !opt.IndependentBIA {
		return false, err
	}
	return continuitysql.New(tx).IsPreparer(ctx, continuitysql.IsPreparerParams{BiaID: id, MemberID: a.MemberID})
}

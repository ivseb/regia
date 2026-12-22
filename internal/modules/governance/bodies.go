package governance

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"strings"
	"time"
	"unicode"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/modules/governance/internal/govsql"
	"regia/internal/platform/audit"
	"regia/internal/platform/db"
	"regia/internal/platform/rbac"
	"regia/internal/platform/sqlval"
)

type Service struct {
	eng       *engine.Service
	approvals *approval.Service
	budgets   BudgetReader
	// composers e hooks: l'ordine del giorno composto e le reazioni alle decisioni per scopo (agenda.go).
	composers []Composer
	hooks     map[string][]DecisionHook
	// milestones: la milestone «Esito <organo>» nel piano del progetto (booking.go), iniettata dal livello API.
	milestones MilestoneFunc
}

func New(eng *engine.Service, ap *approval.Service) *Service {
	s := &Service{eng: eng, approvals: ap}
	s.Compose(s.composeRatify) // Le decisioni prese fuori seduta tornano in seduta per la ratifica
	s.OnDecision(PurposeRatify, s.onRatifyDecision)
	if ap != nil {
		ap.OnOpened(s.enrollOnOpen)
	}
	s.registerBookings()
	return s
}

// Kinds sono i tipi di organo del pacchetto di partenza, con il nome italiano. Il tenant
// può usarne altri: le politiche di approvazione cercano l'organo per tipo.
var Kinds = map[string]string{
	"investment_committee": "Comitato investimenti",
	"steering":             "Steering committee",
	"architecture_board":   "Board architetturale",
	"cab":                  "Change advisory board",
	"cab_emergency":        "CAB ristretto",
	"risk_committee":       "Comitato rischi",
	"monitoring":           "Monitoraggio",
	"other":                "Altro organo",
}

// KindName è il nome leggibile di un tipo di organo: quello del pacchetto di partenza, altrimenti la chiave scritta
// come parole («risk_committee» diventa «Risk committee»): mai una chiave grezza.
func KindName(kind string) string {
	if n, ok := Kinds[kind]; ok {
		return n
	}
	words := strings.ReplaceAll(kind, "_", " ")
	if words == "" {
		return kind
	}
	r := []rune(words)
	r[0] = unicode.ToUpper(r[0])
	return string(r)
}

var kindRe = regexp.MustCompile(`^[a-z][a-z0-9_]{0,40}$`)

// Away dice che la persona è assente adesso (ha nominato un sostituto): fino a quando e chi la sostituisce nelle
// approvazioni. Il sostituto NON presiede le sedute e NON vota al suo posto: lo dice la pagina, perché presidente,
// segretario e membri restano gli stessi finché qualcuno non cambia il ruolo nell'organo.
type Away struct {
	Until      string `json:"until"` // AAAA-MM-GG, ultimo giorno compreso
	Substitute string `json:"substitute"`
}

// Member è un membro dell'organo.
type Member struct {
	MemberID string `json:"member_id"`
	Name     string `json:"name"`
	Voting   bool   `json:"voting"`
	Away     *Away  `json:"away,omitempty" db:"-"`
}

// BodyGroup è un gruppo membro dell'organo: i suoi membri (e quelli dei sottogruppi, se il
// tenant lo consente) siedono nell'organo; Voting vale per tutti.
type BodyGroup struct {
	GroupID string `json:"group_id"`
	Name    string `json:"name"`
	Voting  bool   `json:"voting"`
	Members int    `json:"members"` // membri effettivi del gruppo adesso
}

// EffectiveMember è chi siede davvero nell'organo adesso, direttamente o tramite un gruppo.
type EffectiveMember struct {
	MemberID string  `json:"member_id"`
	Name     string  `json:"name"`
	Voting   bool    `json:"voting"`
	ViaGroup *string `json:"via_group"`             // null = membro diretto
	Away     *Away   `json:"away,omitempty" db:"-"` // assente adesso, con chi la sostituisce
}

// Body è un organo di governance.
type Body struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Kind        string `json:"kind"`
	KindName    string `json:"kind_name"`
	Description string `json:"description"`
	// CanEdit: l'attore può modificare l'organo (portfolio.admin o responsabile dell'organo).
	CanEdit        bool    `json:"can_edit"`
	ChairID        *string `json:"chair_id"`
	Chair          *string `json:"chair"`
	ChairAway      *Away   `json:"chair_away,omitempty"`
	SecretaryID    *string `json:"secretary_id"`
	Secretary      *string `json:"secretary"`
	SecretaryAway  *Away   `json:"secretary_away,omitempty"`
	Quorum         *int    `json:"quorum"`          // votanti presenti richiesti; nil = maggioranza
	QuorumRequired int     `json:"quorum_required"` // valore effettivo
	// QuorumUnreachable: i votanti attivi sono meno del quorum (per esempio dopo una sospensione).
	QuorumUnreachable  bool   `json:"quorum_unreachable"`
	ActiveVoting       int    `json:"active_voting"`
	ApprovalLimitCents *int64 `json:"approval_limit_cents"`
	// InlineDecision: i membri possono decidere dall'elenco senza aprire il pacchetto della richiesta.
	InlineDecision bool `json:"inline_decision"`
	// AutoAgenda: Regia iscrive da sola alla prossima seduta ciò che attende una decisione dell'organo e,
	// alla convocazione, aggiunge i punti che dipendono dai dati (ordine del giorno composto).
	AutoAgenda bool `json:"auto_agenda"`
	// SampleSize: quanti elementi a campione l'organo rivede a ogni seduta (0 = nessuno).
	SampleSize int `json:"sample_size"`
	// RatifyOffsession: le decisioni prese fuori seduta tornano alla seduta successiva per la ratifica (ratification.go).
	RatifyOffsession bool        `json:"ratify_offsession"`
	Archived         bool        `json:"archived"`
	Members          []Member    `json:"members"` // membri diretti (modificabili)
	Groups           []BodyGroup `json:"groups"`
	// Bookable: l'organo pubblica finestre che si prenotano (agenda prenotabile, booking.go). SlotMinutes è lo
	// spazio di una iniziativa dentro la finestra, OutcomeDays i giorni lavorativi proposti per promettere l'esito.
	Bookable    bool `json:"bookable"`
	SlotMinutes int  `json:"slot_minutes"`
	OutcomeDays int  `json:"outcome_days"`
	// Effective: membri effettivi, calcolati ora (diretti più gruppi); il quorum li usa.
	Effective   []EffectiveMember `json:"effective"`
	Pending     int               `json:"pending"` // richieste con un passo attivo assegnato all'organo
	NextMeeting *time.Time        `json:"next_meeting"`
	CanManage   bool              `json:"can_manage"`
}

// quorumRequired: il quorum configurato, altrimenti la maggioranza dei votanti.
func quorumRequired(q *int, voting int) int {
	if q != nil {
		return *q
	}
	return voting/2 + 1
}

// requireAdmin: crea organi (portfolio.admin o responsabile di tutta l'area della governance).
func requireAdmin(ctx context.Context, tx pgx.Tx, actor engine.Actor) error {
	return engine.RequireConfigure(ctx, tx, actor, engine.AreaGovernance, "", "")
}

// Bodies elenca gli organi con membri, richieste in attesa e prossima seduta.
func (s *Service) Bodies(ctx context.Context, tx pgx.Tx, actor engine.Actor, archived bool) ([]Body, error) {
	if !actor.Has(rbac.ElementRead) {
		return nil, engine.ErrForbidden
	}
	rows, err := govsql.New(tx).ListBodies(ctx, archived)
	if err != nil {
		return nil, err
	}
	var out []Body
	for _, r := range rows {
		out = append(out, newBody(r))
	}
	scope, err := engine.LoadConfigScope(ctx, tx, actor)
	if err != nil {
		return nil, err
	}
	away, err := awayNow(ctx, tx)
	if err != nil {
		return nil, err
	}
	for i := range out {
		if out[i].ChairID != nil {
			out[i].ChairAway = away[*out[i].ChairID]
		}
		if out[i].SecretaryID != nil {
			out[i].SecretaryAway = away[*out[i].SecretaryID]
		}
		out[i].CanEdit = scope.Can(engine.AreaGovernance, engine.KindGovernanceBody, out[i].ID)
		if out[i].Members, err = bodyMembers(ctx, tx, out[i].ID); err != nil {
			return nil, err
		}
		if out[i].Groups, err = bodyGroups(ctx, tx, out[i].ID); err != nil {
			return nil, err
		}
		if out[i].Effective, err = effectiveMembers(ctx, tx, out[i].ID); err != nil {
			return nil, err
		}
		for j := range out[i].Members {
			out[i].Members[j].Away = away[out[i].Members[j].MemberID]
		}
		for j := range out[i].Effective {
			out[i].Effective[j].Away = away[out[i].Effective[j].MemberID]
		}
		voting := 0
		for _, m := range out[i].Effective {
			if m.Voting {
				voting++
			}
		}
		out[i].QuorumRequired = quorumRequired(out[i].Quorum, voting)
		out[i].ActiveVoting = voting
		out[i].QuorumUnreachable = !out[i].Archived && voting < out[i].QuorumRequired
		out[i].CanManage = actor.Has(rbac.PortfolioAdmin) || isOfficer(out[i], actor.MemberID)
	}
	if out == nil {
		out = []Body{}
	}
	return out, nil
}

// newBody compone l'organo dalle colonne della lettura; membri, gruppi e permessi li aggiunge Bodies.
func newBody(r govsql.ListBodiesRow) Body {
	b := Body{ID: r.ID, Name: r.Name, Kind: r.Kind, KindName: KindName(r.Kind), Description: r.Description, ChairID: r.ChairID, Chair: r.Chair,
		SecretaryID: r.SecretaryID, Secretary: r.Secretary, ApprovalLimitCents: r.ApprovalLimitCents, InlineDecision: r.InlineDecision,
		AutoAgenda: r.AutoAgenda, SampleSize: int(r.SampleSize), Archived: r.Archived, RatifyOffsession: r.RatifyOffsession, Bookable: r.Bookable,
		SlotMinutes: int(r.SlotMinutes), OutcomeDays: int(r.OutcomeDays), Pending: int(r.Pending), NextMeeting: r.NextMeeting}
	if r.Quorum != nil {
		q := int(*r.Quorum)
		b.Quorum = &q
	}
	return b
}

// awayNow: chi ha adesso una sostituzione in corso (la più lunga, se sono più d'una) e chi lo sostituisce.
func awayNow(ctx context.Context, tx pgx.Tx) (map[string]*Away, error) {
	rows, err := govsql.New(tx).AwayNow(ctx)
	if err != nil {
		return nil, err
	}
	out := map[string]*Away{}
	for _, r := range rows {
		out[r.MemberID] = &Away{Until: r.Until, Substitute: r.Substitute}
	}
	return out, nil
}

func isOfficer(b Body, memberID string) bool {
	return (b.ChairID != nil && *b.ChairID == memberID) || (b.SecretaryID != nil && *b.SecretaryID == memberID)
}

func bodyMembers(ctx context.Context, tx pgx.Tx, bodyID string) ([]Member, error) {
	rows, err := govsql.New(tx).BodyMembers(ctx, bodyID)
	if err != nil {
		return nil, err
	}
	out := make([]Member, len(rows))
	for i, r := range rows {
		out[i] = Member{MemberID: r.MemberID, Name: r.DisplayName, Voting: r.Voting}
	}
	return out, nil
}

func bodyGroups(ctx context.Context, tx pgx.Tx, bodyID string) ([]BodyGroup, error) {
	rows, err := govsql.New(tx).BodyGroups(ctx, bodyID)
	if err != nil {
		return nil, err
	}
	out := make([]BodyGroup, len(rows))
	for i, r := range rows {
		out[i] = BodyGroup{GroupID: r.GroupID, Name: r.Name, Voting: r.Voting, Members: int(r.Members)}
	}
	return out, nil
}

func effectiveMembers(ctx context.Context, tx pgx.Tx, bodyID string) ([]EffectiveMember, error) {
	rows, err := govsql.New(tx).EffectiveMembers(ctx, bodyID)
	if err != nil {
		return nil, err
	}
	out := make([]EffectiveMember, len(rows))
	for i, r := range rows {
		out[i] = EffectiveMember{MemberID: r.MemberID, Name: r.DisplayName, Voting: r.Voting, ViaGroup: r.ViaGroup}
	}
	return out, nil
}

func (s *Service) body(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string) (*Body, error) {
	all, err := s.Bodies(ctx, tx, actor, true)
	if err != nil {
		return nil, err
	}
	for i := range all {
		if all[i].ID == id {
			return &all[i], nil
		}
	}
	return nil, engine.ErrNotFound
}

// BodyInput crea o modifica un organo. Members sostituisce l'elenco dei membri; il
// presidente è sempre membro votante.
type BodyInput struct {
	Name               string `json:"name"`
	Kind               string `json:"kind"`
	Description        string `json:"description"`
	ChairID            string `json:"chair_id"`
	SecretaryID        string `json:"secretary_id"`
	Quorum             *int   `json:"quorum"`
	ApprovalLimitCents *int64 `json:"approval_limit_cents"`
	Archived           bool   `json:"archived"`
	BodyOptions
}

// BodyOptions contiene le opzioni che distinguono già i valori assenti da quelli espliciti.
type BodyOptions struct {
	// InlineDecision: assente = invariato in modifica, «sì» alla creazione.
	InlineDecision *bool `json:"inline_decision"`
	// AutoAgenda e SampleSize: assenti = invariati in modifica, «no» e 0 alla creazione.
	AutoAgenda *bool `json:"auto_agenda"`
	SampleSize *int  `json:"sample_size"`
	// RatifyOffsession: assente = invariato in modifica, «no» alla creazione.
	RatifyOffsession *bool         `json:"ratify_offsession"`
	Members          []MemberInput `json:"members"`
	// Bookable, SlotMinutes e OutcomeDays: l'agenda prenotabile; assenti = invariati in modifica, «no», 30 e 10 alla creazione.
	Bookable    *bool `json:"bookable"`
	SlotMinutes *int  `json:"slot_minutes"`
	OutcomeDays *int  `json:"outcome_days"`
	// Groups sostituisce i gruppi dell'organo; assente = invariati.
	Groups *[]GroupInput `json:"groups"`
}

// Un PATCH distingue un campo omesso (invariato) da null (rimuove il valore).
type bodyField[T any] struct {
	value   T
	present bool
}

func (f *bodyField[T]) UnmarshalJSON(data []byte) error {
	f.present = true
	var value T
	if err := json.Unmarshal(data, &value); err != nil {
		return err
	}
	f.value = value
	return nil
}

func (f bodyField[T]) apply(dst *T) {
	if f.present {
		*dst = f.value
	}
}

type BodyPatch struct {
	BodyOptions
	Name               bodyField[string] `json:"name"`
	Kind               bodyField[string] `json:"kind"`
	Description        bodyField[string] `json:"description"`
	ChairID            bodyField[string] `json:"chair_id"`
	SecretaryID        bodyField[string] `json:"secretary_id"`
	Quorum             bodyField[*int]   `json:"quorum"`
	ApprovalLimitCents bodyField[*int64] `json:"approval_limit_cents"`
	Archived           bodyField[bool]   `json:"archived"`
}

func (p BodyPatch) merge(ctx context.Context, tx pgx.Tx, id string) (BodyInput, error) {
	in := BodyInput{BodyOptions: p.BodyOptions}
	q := govsql.New(tx)
	cur, err := q.LockBodyForPatch(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return in, engine.ErrNotFound
	}
	if err != nil {
		return in, err
	}
	in.Name, in.Kind, in.Description, in.ChairID, in.SecretaryID = cur.Name, cur.Kind, cur.Description, cur.ChairID, cur.SecretaryID
	in.ApprovalLimitCents, in.Archived = cur.ApprovalLimitCents, cur.Archived
	if cur.Quorum != nil {
		quorum := int(*cur.Quorum)
		in.Quorum = &quorum
	}
	p.Name.apply(&in.Name)
	p.Kind.apply(&in.Kind)
	p.Description.apply(&in.Description)
	p.ChairID.apply(&in.ChairID)
	p.SecretaryID.apply(&in.SecretaryID)
	p.Quorum.apply(&in.Quorum)
	p.ApprovalLimitCents.apply(&in.ApprovalLimitCents)
	p.Archived.apply(&in.Archived)
	// Solo le nomine dirette. I gruppi continuano a essere risolti al momento della lettura.
	if in.Members == nil {
		rows, err := q.DirectMembers(ctx, id)
		if err != nil {
			return in, err
		}
		in.Members = make([]MemberInput, len(rows))
		for i, r := range rows {
			in.Members[i] = MemberInput{MemberID: r.MemberID, Voting: &rows[i].Voting}
		}
	}
	return in, nil
}

// GroupInput è un gruppo membro dell'organo.
type GroupInput struct {
	GroupID string `json:"group_id"`
	Voting  *bool  `json:"voting"`
}

type MemberInput struct {
	MemberID string `json:"member_id"`
	Voting   *bool  `json:"voting"`
}

func (in *BodyInput) normalize() error {
	in.Name, in.Kind, in.Description = strings.TrimSpace(in.Name), strings.TrimSpace(in.Kind), strings.TrimSpace(in.Description)
	if in.Name == "" {
		return engine.InvalidCode("validation.name_required", "name", "il nome è obbligatorio")
	}
	if in.Kind == "" {
		in.Kind = "other"
	}
	if !kindRe.MatchString(in.Kind) {
		return engine.InvalidValue("kind", "tipo non valido (minuscole, cifre e _)")
	}
	if in.ChairID == "" {
		return engine.Required("chair_id", "serve un presidente")
	}
	if in.ApprovalLimitCents != nil && *in.ApprovalLimitCents < 0 {
		return engine.InvalidCode("validation.not_negative", "approval_limit_cents", "non può essere negativo")
	}
	voting := in.normalizeMembers()
	if err := in.checkRanges(); err != nil {
		return err
	}
	// Con i gruppi i votanti dipendono dai loro membri: il limite si controlla dopo la scrittura.
	if in.Quorum != nil && in.Groups != nil && len(*in.Groups) == 0 && *in.Quorum > voting {
		return engine.OutOfRange("quorum", 1, voting, "il quorum va da 1 al numero dei membri votanti (%d)", voting)
	}
	return nil
}

// normalizeMembers toglie i doppioni, aggiunge il presidente come membro votante e restituisce quanti votano.
func (in *BodyInput) normalizeMembers() int {
	seen := map[string]bool{}
	var members []MemberInput
	for _, m := range in.Members {
		if m.MemberID == "" || seen[m.MemberID] {
			continue
		}
		seen[m.MemberID] = true
		members = append(members, m)
	}
	if !seen[in.ChairID] {
		t := true
		members = append(members, MemberInput{MemberID: in.ChairID, Voting: &t})
	}
	voting := 0
	for i := range members {
		if members[i].MemberID == in.ChairID {
			t := true
			members[i].Voting = &t
		}
		if members[i].Voting == nil || *members[i].Voting {
			voting++
		}
	}
	in.Members = members
	return voting
}

// checkRanges controlla i limiti numerici facoltativi dell'organo.
func (in *BodyInput) checkRanges() error {
	if in.SampleSize != nil && (*in.SampleSize < 0 || *in.SampleSize > 50) {
		return engine.OutOfRange("sample_size", 0, 50, "il campione va da 0 a 50 elementi")
	}
	if in.SlotMinutes != nil && (*in.SlotMinutes < 5 || *in.SlotMinutes > 240) {
		return engine.OutOfRange("slot_minutes", 5, 240, "lo spazio di una iniziativa va da 5 a 240 minuti")
	}
	if in.OutcomeDays != nil && (*in.OutcomeDays < 1 || *in.OutcomeDays > 120) {
		return engine.OutOfRange("outcome_days", 1, 120, "i giorni per l'esito vanno da 1 a 120")
	}
	if in.Quorum != nil && *in.Quorum < 1 {
		return engine.InvalidCode("validation.governance.quorum_min", "quorum", "il quorum è almeno 1")
	}
	return nil
}

func (s *Service) writeMembers(ctx context.Context, tx pgx.Tx, bodyID string, in BodyInput) error {
	q := govsql.New(tx)
	for _, id := range append([]string{in.ChairID, in.SecretaryID}, memberIDs(in.Members)...) {
		if id == "" {
			continue
		}
		ok, err := q.MemberIsActive(ctx, id)
		if err != nil {
			return err
		}
		if !ok {
			return engine.InvalidCode("validation.member_not_found", "members", "membro inesistente o non attivo")
		}
	}
	if err := q.ClearBodyMembers(ctx, bodyID); err != nil {
		return err
	}
	for _, m := range in.Members {
		voting := m.Voting == nil || *m.Voting
		if err := q.AddBodyMember(ctx, govsql.AddBodyMemberParams{BodyID: bodyID, MemberID: m.MemberID, Voting: voting}); err != nil {
			return err
		}
	}
	return nil
}

func memberIDs(ms []MemberInput) []string {
	out := make([]string, len(ms))
	for i, m := range ms {
		out[i] = m.MemberID
	}
	return out
}

// CreateBody crea un organo (permesso portfolio.admin).
func (s *Service) CreateBody(ctx context.Context, tx pgx.Tx, actor engine.Actor, in BodyInput) (*Body, error) {
	if err := requireAdmin(ctx, tx, actor); err != nil {
		return nil, err
	}
	if err := in.normalize(); err != nil {
		return nil, err
	}
	id := db.NewID()
	if err := s.writeBody(ctx, tx, id, in, true); err != nil {
		return nil, err
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "governance.body.create", EntityType: "governance_body", EntityID: id,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP},
		struct {
			Kind    string `json:"kind"`
			Members int    `json:"members"`
			Quorum  *int   `json:"quorum"`
		}{in.Kind, len(in.Members), in.Quorum}); err != nil {
		return nil, err
	}
	return s.body(ctx, tx, actor, id)
}

// UpdateBody modifica un organo (permesso portfolio.admin).
func (s *Service) UpdateBody(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, patch BodyPatch) (*Body, error) {
	if err := engine.RequireConfigure(ctx, tx, actor, engine.AreaGovernance, engine.KindGovernanceBody, id); err != nil {
		return nil, err
	}
	in, err := patch.merge(ctx, tx, id)
	if err != nil {
		return nil, err
	}
	if err := in.normalize(); err != nil {
		return nil, err
	}
	if err := s.writeBody(ctx, tx, id, in, false); err != nil {
		return nil, err
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "governance.body.update", EntityType: "governance_body", EntityID: id,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP},
		struct {
			Kind           string `json:"kind"`
			Members        int    `json:"members"`
			Quorum         *int   `json:"quorum"`
			Archived       bool   `json:"archived"`
			InlineDecision *bool  `json:"inline_decision"`
			Bookable       *bool  `json:"bookable"`
		}{in.Kind, len(in.Members), in.Quorum, in.Archived, in.InlineDecision, in.Bookable}); err != nil {
		return nil, err
	}
	return s.body(ctx, tx, actor, id)
}

func (s *Service) writeBody(ctx context.Context, tx pgx.Tx, id string, in BodyInput, create bool) error {
	if err := writeBodyRow(ctx, govsql.New(tx), id, in, create); err != nil {
		if strings.Contains(err.Error(), "foreign key") {
			return engine.NotFound("chair_id", "", "presidente o segretario inesistente")
		}
		return err
	}
	if err := s.writeMembers(ctx, tx, id, in); err != nil {
		return err
	}
	q := govsql.New(tx)
	if in.Groups != nil {
		if err := q.ClearBodyGroups(ctx, id); err != nil {
			return err
		}
		seen := map[string]bool{}
		for _, g := range *in.Groups {
			if g.GroupID == "" || seen[g.GroupID] {
				continue
			}
			seen[g.GroupID] = true
			voting := g.Voting == nil || *g.Voting
			if err := q.AddBodyGroup(ctx, govsql.AddBodyGroupParams{BodyID: id, GroupID: g.GroupID, Voting: voting}); err != nil {
				return err
			}
		}
		if len(seen) > 0 {
			n, err := q.CountBodyGroups(ctx, id)
			if err != nil {
				return err
			}
			if int(n) != len(seen) {
				return engine.NotFound("groups", "group", "gruppo inesistente")
			}
		}
	}
	if in.Quorum != nil {
		voting, err := q.CountVotingMembers(ctx, id)
		if err != nil {
			return err
		}
		if int64(*in.Quorum) > voting {
			return engine.OutOfRange("quorum", 1, int(voting), "il quorum va da 1 al numero dei membri votanti (%d)", voting)
		}
	}
	return nil
}

// writeBodyRow scrive la riga dell'organo. In modifica le opzioni assenti restano invariate; ratify_offsession_from
// segna da quando l'impostazione si accende: le decisioni fuori seduta di prima non si ratificano.
func writeBodyRow(ctx context.Context, q *govsql.Queries, id string, in BodyInput, create bool) error {
	var quorum *int16
	if in.Quorum != nil {
		v, err := sqlval.Int16(*in.Quorum)
		if err != nil {
			return err
		}
		quorum = &v
	}
	opt := func(v *int) *int32 {
		if v == nil {
			return nil
		}
		n := int32(*v)
		return &n
	}
	if create {
		return q.InsertBody(ctx, govsql.InsertBodyParams{ID: id, Name: in.Name, Kind: in.Kind, Description: in.Description, ChairID: in.ChairID,
			SecretaryID: sqlval.OptionalString(in.SecretaryID), Quorum: quorum, ApprovalLimitCents: in.ApprovalLimitCents, Archived: in.Archived,
			InlineDecision: in.InlineDecision, AutoAgenda: in.AutoAgenda, SampleSize: opt(in.SampleSize), RatifyOffsession: in.RatifyOffsession,
			Bookable: in.Bookable, SlotMinutes: opt(in.SlotMinutes), OutcomeDays: opt(in.OutcomeDays)})
	}
	return q.UpdateBody(ctx, govsql.UpdateBodyParams{ID: id, Name: in.Name, Kind: in.Kind, Description: in.Description, ChairID: in.ChairID,
		SecretaryID: sqlval.OptionalString(in.SecretaryID), Quorum: quorum, ApprovalLimitCents: in.ApprovalLimitCents, Archived: in.Archived,
		InlineDecision: in.InlineDecision, AutoAgenda: in.AutoAgenda, SampleSize: opt(in.SampleSize), RatifyOffsession: in.RatifyOffsession,
		Bookable: in.Bookable, SlotMinutes: opt(in.SlotMinutes), OutcomeDays: opt(in.OutcomeDays)})
}

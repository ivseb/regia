// Package governance è la governance del portafoglio (demand.md §7; piano, passo 9):
// organi collegiali (comitato investimenti, steering, CAB...) con presidente, segretario,
// membri e quorum; sedute con ordine del giorno proposto dalle approvazioni attive,
// decisioni che chiudono i passi di approvazione dell'organo, presenze e verbale immutabile.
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
	"regia/internal/platform/audit"
	"regia/internal/platform/db"
	"regia/internal/platform/rbac"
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
	s.Compose(s.composeRatify) // ondata 4: le decisioni prese fuori seduta tornano in seduta per la ratifica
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
	CanEdit            bool    `json:"can_edit"`
	ChairID            *string `json:"chair_id"`
	Chair              *string `json:"chair"`
	ChairAway          *Away   `json:"chair_away,omitempty"`
	SecretaryID        *string `json:"secretary_id"`
	Secretary          *string `json:"secretary"`
	SecretaryAway      *Away   `json:"secretary_away,omitempty"`
	Quorum             *int    `json:"quorum"`          // votanti presenti richiesti; nil = maggioranza
	QuorumRequired     int     `json:"quorum_required"` // valore effettivo
	ApprovalLimitCents *int64  `json:"approval_limit_cents"`
	// InlineDecision: i membri possono decidere dall'elenco senza aprire il pacchetto della richiesta.
	InlineDecision bool `json:"inline_decision"`
	// AutoAgenda: Regia iscrive da sola alla prossima seduta ciò che attende una decisione dell'organo e,
	// alla convocazione, aggiunge i punti che dipendono dai dati (ordine del giorno composto).
	AutoAgenda bool `json:"auto_agenda"`
	// SampleSize: quanti elementi a campione l'organo rivede a ogni seduta (0 = nessuno).
	SampleSize int `json:"sample_size"`
	// RatifyOffsession: le decisioni prese fuori seduta tornano alla seduta successiva per la ratifica (ratifica.go).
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
	rows, err := tx.Query(ctx, `
		select b.id, b.name, b.kind, b.description, b.chair_id, c.display_name, b.secretary_id, sec.display_name,
		       b.quorum, b.approval_limit_cents, b.inline_decision, b.auto_agenda, b.sample_size, b.archived, b.ratify_offsession,
		       b.bookable, b.slot_minutes, b.outcome_days,
		       (select count(distinct coalesce(rq.element_id, rq.id)) from approval_step_assignees a
		          join approval_steps st on st.tenant_id = a.tenant_id and st.id = a.step_id and st.decision = 'pending'
		          join approval_requests rq on rq.tenant_id = st.tenant_id and rq.id = st.request_id and rq.status = 'pending'
		          where a.tenant_id = b.tenant_id and a.body_id = b.id),
		       (select min(m.scheduled_at) from meetings m where m.tenant_id = b.tenant_id and m.body_id = b.id
		          and m.status in ('planned','convened') and m.scheduled_at >= now() - interval '12 hours')
		from governance_bodies b
		left join members c on c.tenant_id = b.tenant_id and c.id = b.chair_id
		left join members sec on sec.tenant_id = b.tenant_id and sec.id = b.secretary_id
		where $1 or not b.archived
		order by b.archived, b.name`, archived)
	if err != nil {
		return nil, err
	}
	var out []Body
	for rows.Next() {
		var b Body
		if err := rows.Scan(&b.ID, &b.Name, &b.Kind, &b.Description, &b.ChairID, &b.Chair, &b.SecretaryID, &b.Secretary,
			&b.Quorum, &b.ApprovalLimitCents, &b.InlineDecision, &b.AutoAgenda, &b.SampleSize, &b.Archived, &b.RatifyOffsession,
			&b.Bookable, &b.SlotMinutes, &b.OutcomeDays, &b.Pending, &b.NextMeeting); err != nil {
			rows.Close()
			return nil, err
		}
		b.KindName = KindName(b.Kind)
		out = append(out, b)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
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
		out[i].CanManage = actor.Has(rbac.PortfolioAdmin) || isOfficer(out[i], actor.MemberID)
	}
	if out == nil {
		out = []Body{}
	}
	return out, nil
}

// awayNow: chi ha adesso una sostituzione in corso (la più lunga, se sono più d'una) e chi lo sostituisce.
func awayNow(ctx context.Context, tx pgx.Tx) (map[string]*Away, error) {
	rows, err := tx.Query(ctx, `select distinct on (d.from_member_id) d.from_member_id::text,
			to_char(d.valid_to at time zone coalesce((select t.default_timezone from tenants t where t.id = d.tenant_id), 'Europe/Rome'), 'YYYY-MM-DD'), m.display_name
		from delegations d join members m on m.tenant_id = d.tenant_id and m.id = d.to_member_id
		where d.valid_from <= now() and d.valid_to > now()
		order by d.from_member_id, d.valid_to desc`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]*Away{}
	for rows.Next() {
		var id string
		var a Away
		if err := rows.Scan(&id, &a.Until, &a.Substitute); err != nil {
			return nil, err
		}
		out[id] = &a
	}
	return out, rows.Err()
}

func isOfficer(b Body, memberID string) bool {
	return (b.ChairID != nil && *b.ChairID == memberID) || (b.SecretaryID != nil && *b.SecretaryID == memberID)
}

func bodyMembers(ctx context.Context, tx pgx.Tx, bodyID string) ([]Member, error) {
	rows, err := tx.Query(ctx, `select bm.member_id, m.display_name, bm.voting from governance_body_members bm
		join members m on m.tenant_id = bm.tenant_id and m.id = bm.member_id
		where bm.body_id = $1 order by m.display_name`, bodyID)
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rows, pgx.RowToStructByPos[Member])
	if out == nil {
		out = []Member{}
	}
	return out, err
}

func bodyGroups(ctx context.Context, tx pgx.Tx, bodyID string) ([]BodyGroup, error) {
	rows, err := tx.Query(ctx, `select bg.group_id, g.name, bg.voting,
			(select count(*) from group_effective_members(bg.group_id))::int
		from governance_body_groups bg join groups g on g.tenant_id = bg.tenant_id and g.id = bg.group_id
		where bg.body_id = $1 order by lower(g.name)`, bodyID)
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rows, pgx.RowToStructByPos[BodyGroup])
	if out == nil {
		out = []BodyGroup{}
	}
	return out, err
}

func effectiveMembers(ctx context.Context, tx pgx.Tx, bodyID string) ([]EffectiveMember, error) {
	rows, err := tx.Query(ctx, `select e.member_id, m.display_name, e.voting, g.name
		from body_effective_members($1) e
		join members m on m.id = e.member_id and m.status = 'active'
		left join groups g on g.id = e.via_group
		order by m.display_name`, bodyID)
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rows, pgx.RowToStructByPos[EffectiveMember])
	if out == nil {
		out = []EffectiveMember{}
	}
	return out, err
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
	err := tx.QueryRow(ctx, `select name,kind,description,coalesce(chair_id::text,''),coalesce(secretary_id::text,''),
 quorum,approval_limit_cents,archived from governance_bodies where id::text=$1 for update`, id).Scan(
		&in.Name, &in.Kind, &in.Description, &in.ChairID, &in.SecretaryID, &in.Quorum, &in.ApprovalLimitCents, &in.Archived)
	if errors.Is(err, pgx.ErrNoRows) {
		return in, engine.ErrNotFound
	}
	if err != nil {
		return in, err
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
		rows, err := tx.Query(ctx, `select member_id::text,voting from governance_body_members where body_id=$1`, id)
		if err != nil {
			return in, err
		}
		in.Members, err = pgx.CollectRows(rows, pgx.RowToStructByPos[MemberInput])
		if err != nil {
			return in, err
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
	// Con i gruppi i votanti dipendono dai loro membri: il limite si controlla dopo la scrittura.
	if in.Quorum != nil && in.Groups != nil && len(*in.Groups) == 0 && *in.Quorum > voting {
		return engine.OutOfRange("quorum", 1, voting, "il quorum va da 1 al numero dei membri votanti (%d)", voting)
	}
	return nil
}

func (s *Service) writeMembers(ctx context.Context, tx pgx.Tx, bodyID string, in BodyInput) error {
	for _, id := range append([]string{in.ChairID, in.SecretaryID}, memberIDs(in.Members)...) {
		if id == "" {
			continue
		}
		var ok bool
		if err := tx.QueryRow(ctx, "select exists (select 1 from members where id::text = $1 and status = 'active')", id).Scan(&ok); err != nil {
			return err
		}
		if !ok {
			return engine.InvalidCode("validation.member_not_found", "members", "membro inesistente o non attivo")
		}
	}
	if _, err := tx.Exec(ctx, "delete from governance_body_members where body_id = $1", bodyID); err != nil {
		return err
	}
	for _, m := range in.Members {
		voting := m.Voting == nil || *m.Voting
		if _, err := tx.Exec(ctx, `insert into governance_body_members (tenant_id, body_id, member_id, voting) values (app_tenant(), $1, $2, $3)`,
			bodyID, m.MemberID, voting); err != nil {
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
	if err := audit.Append(ctx, tx, audit.Event{Action: "governance.body.create", EntityType: "governance_body", EntityID: id,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP,
		Payload: map[string]any{"kind": in.Kind, "members": len(in.Members), "quorum": in.Quorum}}); err != nil {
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
	if err := audit.Append(ctx, tx, audit.Event{Action: "governance.body.update", EntityType: "governance_body", EntityID: id,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP,
		Payload: map[string]any{"kind": in.Kind, "members": len(in.Members), "quorum": in.Quorum, "archived": in.Archived, "inline_decision": in.InlineDecision, "bookable": in.Bookable}}); err != nil {
		return nil, err
	}
	return s.body(ctx, tx, actor, id)
}

func (s *Service) writeBody(ctx context.Context, tx pgx.Tx, id string, in BodyInput, create bool) error {
	// ratify_offsession_from: da quando l'impostazione si accende; le decisioni fuori seduta di prima non si ratificano.
	q := `update governance_bodies set name = $2, kind = $3, description = $4, chair_id = $5, secretary_id = $6, quorum = $7,
		approval_limit_cents = $8, archived = $9, inline_decision = coalesce($10, inline_decision),
		auto_agenda = coalesce($11, auto_agenda), sample_size = coalesce($12, sample_size),
		ratify_offsession_from = case when $13::boolean is true and not ratify_offsession then now()
		                              when $13::boolean is false then null else ratify_offsession_from end,
		ratify_offsession = coalesce($13, ratify_offsession),
		bookable = coalesce($14, bookable), slot_minutes = coalesce($15, slot_minutes), outcome_days = coalesce($16, outcome_days) where id = $1`
	if create {
		q = `insert into governance_bodies (tenant_id, id, name, kind, description, chair_id, secretary_id, quorum, approval_limit_cents, archived, inline_decision,
				auto_agenda, sample_size, ratify_offsession, ratify_offsession_from, bookable, slot_minutes, outcome_days)
			values (app_tenant(), $1, $2, $3, $4, $5, $6, $7, $8, $9, coalesce($10, true), coalesce($11, false), coalesce($12, 0),
				coalesce($13, false), case when $13::boolean is true then now() end, coalesce($14, false), coalesce($15, 30), coalesce($16, 10))`
	}
	if _, err := tx.Exec(ctx, q, id, in.Name, in.Kind, in.Description, in.ChairID, nullable(in.SecretaryID), in.Quorum,
		in.ApprovalLimitCents, in.Archived, in.InlineDecision, in.AutoAgenda, in.SampleSize, in.RatifyOffsession,
		in.Bookable, in.SlotMinutes, in.OutcomeDays); err != nil {
		if strings.Contains(err.Error(), "foreign key") {
			return engine.NotFound("chair_id", "", "presidente o segretario inesistente")
		}
		return err
	}
	if err := s.writeMembers(ctx, tx, id, in); err != nil {
		return err
	}
	if in.Groups != nil {
		if _, err := tx.Exec(ctx, "delete from governance_body_groups where body_id = $1", id); err != nil {
			return err
		}
		seen := map[string]bool{}
		for _, g := range *in.Groups {
			if g.GroupID == "" || seen[g.GroupID] {
				continue
			}
			seen[g.GroupID] = true
			voting := g.Voting == nil || *g.Voting
			if _, err := tx.Exec(ctx, `insert into governance_body_groups (tenant_id, body_id, group_id, voting)
				select app_tenant(), $1, g.id, $3 from groups g where g.id::text = $2`, id, g.GroupID, voting); err != nil {
				return err
			}
		}
		if len(seen) > 0 {
			var n int
			if err := tx.QueryRow(ctx, "select count(*) from governance_body_groups where body_id = $1", id).Scan(&n); err != nil {
				return err
			}
			if n != len(seen) {
				return engine.NotFound("groups", "group", "gruppo inesistente")
			}
		}
	}
	if in.Quorum != nil {
		var voting int
		if err := tx.QueryRow(ctx, "select count(*) from body_effective_members($1) where voting", id).Scan(&voting); err != nil {
			return err
		}
		if *in.Quorum > voting {
			return engine.OutOfRange("quorum", 1, voting, "il quorum va da 1 al numero dei membri votanti (%d)", voting)
		}
	}
	return nil
}

func nullable(s string) any {
	if s == "" {
		return nil
	}
	return s
}

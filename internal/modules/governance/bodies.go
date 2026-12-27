package governance

import (
	"context"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/modules/governance/internal/govsql"
	"regia/internal/platform/rbac"
)

// Service gestisce gli organi (comitati, CAB), le loro sedute e l'ordine del giorno.
// Le decisioni passano dalle approvazioni del nucleo; i moduli possono aggiungere punti
// all'agenda (Compose) e reagire alle decisioni (OnDecision).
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

// New costruisce il servizio; con ap non nil iscrive in seduta le richieste di
// approvazione che si aprono per un organo. Le decisioni prese fuori seduta
// tornano in seduta per la ratifica.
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
	// CalendarBy: chi gestisce il calendario delle sedute, tutti i membri o solo presidente e segretario (calendar.go).
	CalendarBy string `json:"calendar_by"`
	// Effective: membri effettivi, calcolati ora (diretti più gruppi); il quorum li usa.
	Effective   []EffectiveMember `json:"effective"`
	Pending     int               `json:"pending"` // richieste con un passo attivo assegnato all'organo
	NextMeeting *time.Time        `json:"next_meeting"`
	CanManage   bool              `json:"can_manage"`
	// CanSchedule: chi guarda crea, sposta e annulla le sedute dal calendario.
	CanSchedule bool `json:"can_schedule"`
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
	// Chi ha l'incarico di gestirli li legge anche senza altri ruoli.
	if !actor.Has(rbac.ElementRead) {
		if err := engine.RequireAnyConfigureArea(ctx, tx, actor, engine.AreaGovernance); err != nil {
			return nil, err
		}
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
		out[i].CanSchedule = out[i].CanManage || (out[i].CalendarBy == CalendarByMembers && sits(out[i].Effective, actor.MemberID))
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
		SlotMinutes: int(r.SlotMinutes), OutcomeDays: int(r.OutcomeDays), CalendarBy: r.CalendarBy, Pending: int(r.Pending), NextMeeting: r.NextMeeting}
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

func sits(members []EffectiveMember, memberID string) bool {
	return memberID != "" && slices.ContainsFunc(members, func(m EffectiveMember) bool { return m.MemberID == memberID })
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

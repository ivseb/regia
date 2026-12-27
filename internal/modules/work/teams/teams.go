package teams

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/work/core"
	"regia/internal/modules/work/internal/timesql"
	"regia/internal/platform/audit"
	"regia/internal/platform/db"
	"regia/internal/platform/sqlval"
)

// Membri dei team, capacità e assenze.
// La capacità di un team è la somma, per ogni membro, delle ore a settimana della persona per
// la quota di allocazione: la calcola unit_weekly_hours, che il carico dei team (planning.Load)
// e la scheda Team in Architettura leggono; le assenze riducono le singole settimane del carico.

// TeamMember è una persona in un team.
type TeamMember struct {
	MemberID    string  `json:"member_id"`
	Name        string  `json:"name"`
	Email       *string `json:"email"`
	Lead        bool    `json:"lead"`
	Role        *string `json:"role"` // funzione (backend, analista…), libera
	Allocation  int     `json:"allocation_pct"`
	PersonHours float64 `json:"person_hours"` // ore a settimana della persona
	Hours       float64 `json:"hours"`        // ore effettive nel team: ore × allocazione
	AbsentNow   bool    `json:"absent_now"`
}

// TeamView è un team con le sue persone.
type TeamView struct {
	ID        string       `json:"id"`
	Name      string       `json:"name"`
	LeadID    *string      `json:"lead_id"`
	Lead      *string      `json:"lead"`
	SpaceKey  *string      `json:"space_key"`
	Members   []TeamMember `json:"members"`
	Hours     float64      `json:"hours"`         // capacità a settimana
	Days      float64      `json:"capacity_days"` // la stessa in giorni di otto ore
	CanManage bool         `json:"can_manage"`
}

func canManageTeams(actor engine.Actor) bool {
	return actor.Has("architecture.write") || actor.Has("tenant.admin")
}

// Teams elenca i team con le persone, per tutti quelli che leggono.
func (s *Service) Teams(ctx context.Context, tx pgx.Tx, actor engine.Actor) ([]TeamView, error) {
	if !actor.HasSomewhere("element.read") {
		return nil, engine.ErrForbidden
	}
	q := timesql.New(tx)
	list, err := q.TeamList(ctx)
	if err != nil {
		return nil, err
	}
	teams := make([]TeamView, len(list))
	idx := map[string]int{}
	for i, t := range list {
		teams[i] = TeamView{ID: t.ID, Name: t.Name, LeadID: t.LeadID, Lead: t.Lead, SpaceKey: t.SpaceKey, Members: []TeamMember{},
			CanManage: canManageTeams(actor) || sqlval.Deref(t.LeadID) == actor.MemberID}
		idx[t.ID] = i
	}
	people, err := q.TeamPeople(ctx)
	if err != nil {
		return nil, err
	}
	for _, p := range people {
		i, ok := idx[p.TeamID]
		if !ok {
			continue
		}
		tm := TeamMember{MemberID: p.MemberID, Name: p.Name, Email: p.Email, Role: p.Role, Allocation: int(p.Allocation), PersonHours: p.PersonHours,
			AbsentNow: p.AbsentNow, Lead: sqlval.Deref(teams[i].LeadID) == p.MemberID}
		tm.Hours = tm.PersonHours * float64(tm.Allocation) / 100
		teams[i].Members = append(teams[i].Members, tm)
		teams[i].Hours += tm.Hours
	}
	for i := range teams {
		teams[i].Days = teams[i].Hours / 8
		// Il responsabile viene prima, poi in ordine alfabetico.
		slices.SortStableFunc(teams[i].Members, func(a, b TeamMember) int {
			if a.Lead != b.Lead {
				if a.Lead {
					return -1
				}
				return 1
			}
			return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
		})
	}
	return teams, nil
}

// canManageTeam: chi gestisce i team o il responsabile di quel team.
func canManageTeam(ctx context.Context, tx pgx.Tx, actor engine.Actor, teamID string) (bool, error) {
	if canManageTeams(actor) {
		return true, nil
	}
	return timesql.New(tx).ManagesTeam(ctx, timesql.ManagesTeamParams{TeamID: teamID, MemberID: actor.MemberID})
}

// TeamMemberInput aggiunge o aggiorna una persona nel team. Senza lead il referente del team resta com'è:
// chi è già referente e viene aggiunto fra le persone non deve perdere l'incarico.
type TeamMemberInput struct {
	MemberID   string `json:"member_id"`
	Lead       *bool  `json:"lead"`
	Role       string `json:"role"`
	Allocation *int   `json:"allocation_pct"`
}

// SaveTeamMember aggiunge la persona al team o ne cambia funzione e allocazione; la funzione
// è un attributo della persona (members.job_profile). Chi è
// indicato come responsabile diventa il lead del team (uno solo).
func (s *Service) SaveTeamMember(ctx context.Context, tx pgx.Tx, actor engine.Actor, teamID string, in TeamMemberInput) error {
	if ok, err := canManageTeam(ctx, tx, actor, teamID); err != nil || !ok {
		return core.FirstErr(err, engine.ErrForbidden)
	}
	if in.Allocation != nil && (*in.Allocation < 0 || *in.Allocation > 100) {
		return engine.OutOfRange("allocation_pct", 0, 100, "l'allocazione è tra 0 e 100")
	}
	if len(strings.TrimSpace(in.Role)) > 60 {
		return engine.TooLong("role", 60, "ruolo troppo lungo (massimo 60 caratteri)")
	}
	q := timesql.New(tx)
	ok, err := q.AssignableMember(ctx, in.MemberID)
	if err != nil {
		return err
	}
	if !ok {
		return engine.NotFound("member_id", "member", "persona inesistente o non attiva")
	}
	if ok, err = q.TeamActive(ctx, teamID); err != nil {
		return err
	}
	if !ok {
		return engine.ErrNotFound
	}
	pct := 100
	if in.Allocation != nil {
		pct = *in.Allocation
	}
	if err := q.UpsertTeamMember(ctx, timesql.UpsertTeamMemberParams{TeamID: teamID, MemberID: in.MemberID, Allocation: int16(pct), SetAllocation: in.Allocation != nil}); err != nil {
		return err
	}
	// La funzione decide la tariffa delle ore in tutta l'organizzazione: chi guida un solo team
	// la indica se manca, la cambia solo chi gestisce tutti i team.
	if role := strings.TrimSpace(in.Role); role != "" {
		if err := q.SetJobProfile(ctx, timesql.SetJobProfileParams{MemberID: in.MemberID, Role: role, Overwrite: canManageTeams(actor)}); err != nil {
			return err
		}
	}
	switch {
	case in.Lead == nil:
	case *in.Lead:
		err = q.SetTeamLead(ctx, timesql.SetTeamLeadParams{TeamID: teamID, MemberID: in.MemberID})
	default:
		err = q.ClearTeamLead(ctx, timesql.ClearTeamLeadParams{TeamID: teamID, MemberID: in.MemberID})
	}
	if err != nil {
		return err
	}
	return audit.AppendPayload(ctx, tx, audit.Event{Action: "team.member", EntityType: "team", EntityID: teamID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP},
		teamMemberAudit{MemberID: in.MemberID, Lead: in.Lead, Allocation: pct})
}

// RemoveTeamMember toglie la persona dal team (e dal ruolo di responsabile).
func (s *Service) RemoveTeamMember(ctx context.Context, tx pgx.Tx, actor engine.Actor, teamID, memberID string) error {
	if ok, err := canManageTeam(ctx, tx, actor, teamID); err != nil || !ok {
		return core.FirstErr(err, engine.ErrForbidden)
	}
	q := timesql.New(tx)
	removed, err := q.DeleteTeamMember(ctx, timesql.DeleteTeamMemberParams{TeamID: teamID, MemberID: memberID})
	if err != nil {
		return err
	}
	if removed == 0 {
		return engine.ErrNotFound
	}
	if err := q.ClearTeamLeadText(ctx, timesql.ClearTeamLeadTextParams{TeamID: teamID, MemberID: memberID}); err != nil {
		return err
	}
	return audit.AppendPayload(ctx, tx, audit.Event{Action: "team.member.remove", EntityType: "team", EntityID: teamID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, memberRefAudit{MemberID: memberID})
}

// ---------------------------------------------------------------------------
// Assenze

// Absence è un'assenza semplice.
type Absence struct {
	ID          string   `json:"id"`
	MemberID    string   `json:"member_id"`
	Member      string   `json:"member"`
	From        string   `json:"from"`
	To          string   `json:"to"`
	Kind        string   `json:"kind"`          // vuoto per chi non può leggere il motivo
	HoursPerDay *float64 `json:"hours_per_day"` // null = tutta la giornata
	Note        *string  `json:"note"`
}

// AbsenceInput: giorni interi, o poche ore al giorno.
type AbsenceInput struct {
	MemberID    string   `json:"member_id"` // vuoto = chi scrive
	From        string   `json:"from"`
	To          string   `json:"to"`
	Kind        string   `json:"kind"`
	HoursPerDay *float64 `json:"hours_per_day"`
	Note        string   `json:"note"`
}

// AbsencesOf elenca le assenze di una persona che toccano l'intervallo.
func AbsencesOf(ctx context.Context, tx pgx.Tx, memberID string, from, to time.Time) ([]Absence, error) {
	rows, err := timesql.New(tx).AbsencesOf(ctx, timesql.AbsencesOfParams{MemberID: memberID, FromDate: from, ToDate: to})
	if err != nil {
		return nil, err
	}
	out := make([]Absence, len(rows))
	for i, r := range rows {
		out[i] = Absence(r)
	}
	return out, nil
}

// AbsenceMinutes: i minuti di assenza del giorno d (al massimo quelli di una giornata).
func AbsenceMinutes(abs []Absence, d time.Time, perDay int) int {
	ds := d.Format(time.DateOnly)
	total := 0
	for _, a := range abs {
		if ds < a.From || ds > a.To {
			continue
		}
		if a.HoursPerDay == nil {
			total = perDay
			break
		}
		total += int(*a.HoursPerDay * 60)
	}
	return min(total, perDay)
}

// ListAbsences elenca le assenze di una persona, o di tutti, nel periodo. Le date le vede chi pianifica; il motivo e la
// nota possono dire della salute e li legge solo chi le può registrare: agli altri arrivano vuoti.
func (s *Service) ListAbsences(ctx context.Context, tx pgx.Tx, actor engine.Actor, memberID, fromS, toS string) ([]Absence, error) {
	if !actor.Has("element.read") {
		return nil, engine.ErrForbidden
	}
	from, err := time.Parse(time.DateOnly, fromS)
	if err != nil {
		from = time.Now().AddDate(0, 0, -7)
	}
	to, err := time.Parse(time.DateOnly, toS)
	if err != nil {
		to = from.AddDate(0, 3, 0)
	}
	rows, err := timesql.New(tx).ListAbsences(ctx, timesql.ListAbsencesParams{FromDate: from, ToDate: to, MemberID: sqlval.OptionalString(memberID)})
	if err != nil {
		return nil, err
	}
	out := make([]Absence, len(rows))
	reads := map[string]bool{}
	for i, r := range rows {
		out[i] = Absence(r)
		ok, seen := reads[r.MemberID]
		if !seen {
			if ok, err = canEditAbsences(ctx, tx, actor, r.MemberID); err != nil {
				return nil, err
			}
			reads[r.MemberID] = ok
		}
		if !ok {
			out[i].Kind, out[i].Note = "", nil
		}
	}
	return out, nil
}

// canEditAbsences: la persona stessa, chi gestisce i team, il responsabile di un suo team.
func canEditAbsences(ctx context.Context, tx pgx.Tx, actor engine.Actor, memberID string) (bool, error) {
	if memberID == actor.MemberID || canManageTeams(actor) {
		return true, nil
	}
	return timesql.New(tx).IsTeamLeadOfMember(ctx, timesql.IsTeamLeadOfMemberParams{MemberID: memberID, LeadID: actor.MemberID})
}

// CreateAbsence registra un'assenza.
func (s *Service) CreateAbsence(ctx context.Context, tx pgx.Tx, actor engine.Actor, in AbsenceInput) (*Absence, error) {
	if in.MemberID == "" {
		in.MemberID = actor.MemberID
	}
	if ok, err := canEditAbsences(ctx, tx, actor, in.MemberID); err != nil || !ok {
		return nil, core.FirstErr(err, engine.ErrForbidden)
	}
	from, err1 := time.Parse(time.DateOnly, in.From)
	to, err2 := time.Parse(time.DateOnly, FirstNonEmpty(in.To, in.From))
	if err1 != nil || err2 != nil {
		return nil, engine.DateInvalid("from", "date non valide (AAAA-MM-GG)")
	}
	if to.Before(from) || to.Sub(from) > 366*24*time.Hour {
		return nil, engine.InvalidCode("validation.work.absence_range", "to", "il periodo va dal primo all'ultimo giorno, al massimo un anno")
	}
	kind := FirstNonEmpty(in.Kind, "vacation")
	if !slices.Contains([]string{"vacation", "sick", "leave", "other"}, kind) {
		return nil, engine.InvalidCode("validation.work.absence_kind", "kind", "tipo di assenza: vacation, sick, leave o other")
	}
	if in.HoursPerDay != nil && (*in.HoursPerDay <= 0 || *in.HoursPerDay > 24) {
		return nil, engine.OutOfRange("hours_per_day", 0, 24, "le ore al giorno sono tra 0 e 24 (vuoto = tutta la giornata)")
	}
	note := strings.TrimSpace(in.Note)
	if len(note) > 300 {
		return nil, engine.TooLong("note", 300, "nota troppo lunga (massimo 300 caratteri)")
	}
	id := db.NewID()
	q := timesql.New(tx)
	if err := q.InsertAbsence(ctx, timesql.InsertAbsenceParams{ID: id, MemberID: in.MemberID, FromDate: from, ToDate: to, Kind: kind,
		HoursPerDay: in.HoursPerDay, Note: sqlval.OptionalString(note), CreatedBy: sqlval.OptionalString(actor.MemberID)}); err != nil {
		if strings.Contains(err.Error(), "foreign key") {
			return nil, engine.InvalidCode("validation.member_not_found", "member_id", "persona inesistente")
		}
		return nil, err
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "absence.create", EntityType: "member", EntityID: in.MemberID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP},
		absenceAudit{From: from.Format(time.DateOnly), To: to.Format(time.DateOnly), Kind: kind}); err != nil {
		return nil, err
	}
	row, err := q.AbsenceByID(ctx, id)
	out := Absence(row)
	return &out, err
}

// DeleteAbsence cancella un'assenza.
func (s *Service) DeleteAbsence(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string) error {
	q := timesql.New(tx)
	memberID, err := q.AbsenceMember(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return engine.ErrNotFound
	}
	if err != nil {
		return err
	}
	if ok, err := canEditAbsences(ctx, tx, actor, memberID); err != nil || !ok {
		return core.FirstErr(err, engine.ErrForbidden)
	}
	if err := q.DeleteAbsence(ctx, id); err != nil {
		return err
	}
	return audit.Append(ctx, tx, audit.Event{Action: "absence.delete", EntityType: "member", EntityID: memberID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP})
}

// FirstNonEmpty dà il primo valore che non è vuoto, senza gli spazi ai bordi.
func FirstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

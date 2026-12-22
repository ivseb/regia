package governance

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/governance/internal/govsql"
	"regia/internal/platform/audit"
	"regia/internal/platform/i18n"
)

// L'ordine del giorno composto da Regia. Per gli organi con «ordine del giorno automatico»:
//   - quando nasce un passo di approvazione dell'organo, l'elemento si iscrive alla prossima seduta;
//   - alla convocazione, Regia aggiunge i punti che dipendono dai dati: li indicano i moduli con Compose
//     (per esempio le proposte di revoca dei modelli di change, o le emergenze da rivedere a posteriori).
//
// Ogni punto ha uno scopo (a che titolo è all'ordine del giorno) e l'elenco si può ricomporre senza
// duplicare niente: un elemento sta una sola volta in una seduta.

// Scopi di un punto dell'ordine del giorno.
const (
	PurposeDecision   = "decision"
	PurposePostReview = "retrospective_review"
	PurposeSample     = "sample"
	PurposeInfo       = "information"
	PurposeRevoke     = "revocation"
	// PurposeRatify: decisioni prese dall'organo fuori seduta, da ratificare (ratification.go).
	PurposeRatify = "ratification"
)

// PurposeOrder è l'ordine in cui l'interfaccia raggruppa i punti.
var PurposeOrder = []string{PurposeDecision, PurposeRatify, PurposePostReview, PurposeSample, PurposeInfo, PurposeRevoke}

// Purposes sono i nomi italiani degli scopi.
var Purposes = map[string]string{
	PurposeDecision:   "Decisione",
	PurposePostReview: "Revisione a posteriori",
	PurposeSample:     "Controllo a campione",
	PurposeInfo:       "Informazione",
	PurposeRevoke:     "Proposta di revoca",
	PurposeRatify:     "Ratifica",
}

// PurposeOutcomes sono gli esiti ammessi per scopo; vuoto = tutti quelli di Outcomes.
var purposeOutcomes = map[string][]string{
	PurposePostReview: {"approved", "rejected", "deferred"},
	PurposeSample:     {"approved", "rejected", "deferred"},
	PurposeRevoke:     {"approved", "rejected", "deferred"},
	PurposeRatify:     {"approved", "rejected", "deferred"},
	PurposeInfo:       {"informational"},
}

// PurposeOutcomeNames sono le etichette degli esiti per scopo, dove cambiano («confermata» invece di
// «approvata»). Chiave: scopo, poi esito.
var PurposeOutcomeNames = map[string]map[string]string{
	PurposePostReview: {"approved": "confermata", "rejected": "non confermata", "deferred": "rinviata"},
	PurposeSample:     {"approved": "conforme", "rejected": "non conforme", "deferred": "rinviato"},
	PurposeRevoke:     {"approved": "modello revocato", "rejected": "modello mantenuto", "deferred": "rinviata"},
	PurposeRatify:     {"approved": "ratificata", "rejected": "non ratificata", "deferred": "rinviata"},
}

func init() {
	i18n.RegisterPhrases([][2]string{
		{"Decisione", "Decision"},
		{"Revisione a posteriori", "Post-implementation review"},
		{"Controllo a campione", "Sample check"},
		{"Informazione", "For information"},
		{"Proposta di revoca", "Revocation proposal"},
		{"confermata", "confirmed"},
		{"non confermata", "not confirmed"},
		{"conforme", "compliant"},
		{"non conforme", "not compliant"},
		{"rinviato", "postponed"},
		{"modello revocato", "model revoked"},
		{"modello mantenuto", "model kept"},
		{"Ratifica", "Ratification"},
		{"ratificata", "ratified"},
		{"non ratificata", "not ratified"},
	})
}

// ValidPurpose: lo scopo è uno di quelli noti.
func ValidPurpose(p string) bool { _, ok := Purposes[p]; return ok }

// checkOutcome: l'esito è ammesso per lo scopo del punto.
func checkOutcome(purpose, decision string) error {
	if allowed, ok := purposeOutcomes[purpose]; ok && !slices.Contains(allowed, decision) {
		return engine.InvalidParams("validation.cab.outcome_not_allowed", "decision",
			map[string]any{"purpose": Purposes[purpose]}, "per un punto «%s» la decisione non può essere questa", strings.ToLower(Purposes[purpose]))
	}
	return nil
}

// AgendaPoint è un punto che un modulo propone per la seduta.
type AgendaPoint struct {
	ElementID string
	Purpose   string
}

// ComposeContext dice per quale seduta si compone l'ordine del giorno.
type ComposeContext struct {
	BodyID     string
	BodyKind   string
	BodyName   string
	SampleSize int
	MeetingID  string
	At         time.Time
	// Since: la seduta precedente dell'organo (non annullata); nil se è la prima.
	Since *time.Time
}

// Composer è il compositore di un modulo: restituisce i punti che l'organo deve vedere alla seduta.
type Composer func(ctx context.Context, tx pgx.Tx, actor engine.Actor, c ComposeContext) ([]AgendaPoint, error)

// Compose registra il compositore di un modulo.
func (s *Service) Compose(fn Composer) { s.composers = append(s.composers, fn) }

// ItemDecision è la decisione appena registrata su un punto.
type ItemDecision struct {
	MeetingID string
	BodyID    string
	BodyKind  string
	ElementID string
	Purpose   string
	Outcome   string
	Note      string
}

// DecisionHook reagisce a una decisione su un punto di un certo scopo, nella stessa transazione.
type DecisionHook func(ctx context.Context, tx pgx.Tx, actor engine.Actor, d ItemDecision) error

// OnDecision registra la reazione alle decisioni sui punti di uno scopo.
func (s *Service) OnDecision(purpose string, fn DecisionHook) {
	if s.hooks == nil {
		s.hooks = map[string][]DecisionHook{}
	}
	s.hooks[purpose] = append(s.hooks[purpose], fn)
}

// enrollOnOpen: all'apertura di una richiesta con un passo di un organo con ordine del giorno automatico,
// l'elemento va alla prossima seduta (pianificata o convocata) come punto proposto. Senza seduta resta tra
// le proposte, come sempre.
func (s *Service) enrollOnOpen(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, _ string, bodyIDs []string) error {
	for _, bid := range bodyIDs {
		q := govsql.New(tx)
		body, err := q.AutoAgendaBody(ctx, bid)
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && !body.AutoAgenda) {
			continue
		}
		if err != nil {
			return err
		}
		next, err := q.NextOpenMeeting(ctx, bid)
		if errors.Is(err, pgx.ErrNoRows) {
			continue
		}
		if err != nil {
			return err
		}
		// Già in una seduta aperta dell'organo (con l'esito ancora da dare): non si iscrive due volte.
		already, err := q.ElementInOpenMeeting(ctx, govsql.ElementInOpenMeetingParams{ElementID: el.ID, BodyID: bid})
		if err != nil {
			return err
		}
		if already {
			continue
		}
		if _, err := s.addItemIfAbsent(ctx, tx, actor, next.ID, body.Name, next.ScheduledAt, el.ID, PurposeDecision); err != nil {
			return err
		}
	}
	return nil
}

// agendaActivity è il fatto che compare nella storia della richiesta iscritta all'ordine del giorno.
type agendaActivity struct {
	MeetingID   string    `json:"meeting_id"`
	Body        string    `json:"body"`
	ScheduledAt time.Time `json:"scheduled_at"`
	Purpose     string    `json:"purpose"`
}

// addItemIfAbsent iscrive il punto come proposto dal sistema, se l'elemento non c'è già: dice se l'ha aggiunto.
func (s *Service) addItemIfAbsent(ctx context.Context, tx pgx.Tx, actor engine.Actor, meetingID, body string, at time.Time, elementID, purpose string) (bool, error) {
	n, err := govsql.New(tx).AddAgendaItem(ctx, govsql.AddAgendaItemParams{MeetingID: meetingID, ElementID: elementID, Purpose: purpose})
	if err != nil || n == 0 {
		return false, err
	}
	return true, engine.AddActivity(ctx, tx, elementID, actor.MemberID, "meeting", "agenda",
		agendaActivity{MeetingID: meetingID, Body: body, ScheduledAt: at, Purpose: purpose}, nil)
}

// ComposeAgenda compone l'ordine del giorno della seduta: le richieste in attesa dell'organo e i punti dei
// moduli. È idempotente. Vale solo per gli organi con ordine del giorno automatico; restituisce quanti punti
// ha aggiunto. Lo chiamano la convocazione e «Ricomponi».
func (s *Service) ComposeAgenda(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string) (*Meeting, error) {
	m, err := s.head(ctx, tx, actor, id, true)
	if err != nil {
		return nil, err
	}
	if !m.CanManage {
		return nil, engine.ErrForbidden
	}
	if m.Status == Minuted || m.Status == Cancelled {
		return nil, engine.InvalidParams("validation.governance.agenda_closed", "status", map[string]any{"status": StatusNames[m.Status]}, "la seduta è %s: l'ordine del giorno è chiuso", StatusNames[m.Status])
	}
	if _, err := s.composeAgenda(ctx, tx, actor, m); err != nil {
		return nil, err
	}
	return s.Meeting(ctx, tx, actor, id)
}

func (s *Service) composeAgenda(ctx context.Context, tx pgx.Tx, actor engine.Actor, m *Meeting) (int, error) {
	q := govsql.New(tx)
	settings, err := q.BodyComposeSettings(ctx, m.BodyID)
	if err != nil {
		return 0, err
	}
	auto, ratify, sample := settings.AutoAgenda, settings.RatifyOffsession, int(settings.SampleSize)
	if !auto && !ratify {
		return 0, nil
	}
	since, err := q.PreviousMeetingAt(ctx, govsql.PreviousMeetingAtParams{BodyID: m.BodyID, MeetingID: m.ID, Before: m.ScheduledAt})
	if err != nil {
		return 0, err
	}
	added := 0
	var ps []Proposal
	if auto { // le proposte e i compositori dei moduli valgono con l'ordine del giorno automatico; la ratifica anche senza
		if ps, err = proposals(ctx, tx, m.BodyID, m.ID); err != nil {
			return 0, err
		}
	}
	for _, p := range ps {
		ok, err := s.addItemIfAbsent(ctx, tx, actor, m.ID, m.Body, m.ScheduledAt, p.ElementID, PurposeDecision)
		if err != nil {
			return 0, err
		}
		if ok {
			added++
		}
	}
	c := ComposeContext{BodyID: m.BodyID, BodyKind: m.BodyKind, BodyName: m.Body, SampleSize: sample, MeetingID: m.ID, At: m.ScheduledAt, Since: since}
	composers := s.composers
	if !auto {
		composers = []Composer{s.composeRatify}
	}
	for _, fn := range composers {
		pts, err := fn(ctx, tx, actor, c)
		if err != nil {
			return 0, err
		}
		for _, p := range pts {
			if !ValidPurpose(p.Purpose) {
				return 0, fmt.Errorf("scopo di un punto dell'ordine del giorno non valido: %q", p.Purpose)
			}
			ok, err := s.addItemIfAbsent(ctx, tx, actor, m.ID, m.Body, m.ScheduledAt, p.ElementID, p.Purpose)
			if err != nil {
				return 0, err
			}
			if ok {
				added++
			}
		}
	}
	if added > 0 {
		if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "governance.meeting.compose", EntityType: "meeting", EntityID: m.ID,
			ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, struct {
			Added int `json:"added"`
		}{added}); err != nil {
			return 0, err
		}
	}
	return added, nil
}

// afterDecision chiama le reazioni dello scopo.
func (s *Service) afterDecision(ctx context.Context, tx pgx.Tx, actor engine.Actor, d ItemDecision) error {
	for _, fn := range s.hooks[d.Purpose] {
		if err := fn(ctx, tx, actor, d); err != nil {
			return err
		}
	}
	return nil
}

// PostReviewState: l'esito della revisione a posteriori di un elemento, dall'ultima seduta che l'ha decisa.
// «» se non è mai stato un punto di revisione, «da fare» se il punto non è ancora deciso, poi «confermata»,
// «negativa» (non confermata) o «da fare» se rinviata. Alimenta il fatto «post_review».
func PostReviewState(ctx context.Context, tx pgx.Tx, elementID string) (string, error) {
	outcome, err := govsql.New(tx).PostReviewOutcome(ctx, elementID)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	switch {
	case outcome == nil || *outcome == "deferred":
		return "da fare", nil
	case *outcome == "approved":
		return "confermata", nil
	default:
		return "negativa", nil
	}
}

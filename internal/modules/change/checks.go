package change

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/change/internal/changemgmtsql"
	"regia/internal/platform/audit"
	"regia/internal/platform/clip"
	"regia/internal/platform/db"
	"regia/internal/platform/sqlval"
)

// Verifiche dopo il rilascio: nascono quando il change entra in «In osservazione» dall'elenco di partenza
// dell'organizzazione; ognuna si chiude con un esito. Il passaggio «Consegna all'esercizio» le chiede tutte
// chiuse e senza esiti negativi (fatti open_verifications e failed_verifications).

// Esiti ammessi di una verifica.
var Outcomes = []string{"todo", "ok", "ko", "not_applicable"}

// Verification è una voce delle verifiche dopo il rilascio.
type Verification struct {
	ID      string     `json:"id"`
	Ordinal int        `json:"ordinal"`
	Item    string     `json:"item"`
	Outcome string     `json:"outcome"`
	Note    string     `json:"note"`
	By      *string    `json:"by"`
	At      *time.Time `json:"at"`
}

// Verifications è la risposta di GET /api/v1/changes/{ref}/verifications.
type Verifications struct {
	Change string         `json:"change"`
	State  string         `json:"state"`
	Items  []Verification `json:"items"`
	// Open: le voci senza esito (da fare). Delivered: il change è già consegnato all'esercizio (o chiuso): una voce
	// ancora senza esito allora è una consegna fatta a verifiche aperte, e la pagina lo dice.
	Open      int  `json:"open"`
	Failed    int  `json:"failed"`
	Delivered bool `json:"delivered"`
	CanEdit   bool `json:"can_edit"`
}

// VerificationInput: con ID aggiorna esito e nota di una voce; senza ID aggiunge una voce (Item);
// Remove toglie una voce non ancora decisa.
type VerificationInput struct {
	ID      string  `json:"id"`
	Item    string  `json:"item"`
	Outcome *string `json:"outcome"`
	Note    *string `json:"note"`
	Remove  bool    `json:"remove"`
}

// seedVerifications crea le voci all'ingresso in osservazione (una volta sola: un secondo ingresso dopo un
// rollback annullato non le duplica).
func (s *Service) seedVerifications(ctx context.Context, tx pgx.Tx, ev engine.TransitionEvent) error {
	id, err := s.rowFor(ctx, tx, ev.Element)
	if err != nil {
		return err
	}
	q := changemgmtsql.New(tx)
	n, err := q.CountVerifications(ctx, id)
	if err != nil || n > 0 {
		return err
	}
	tmpl, err := q.VerificationTemplate(ctx)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	for i, item := range tmpl {
		if err := q.InsertVerification(ctx, changemgmtsql.InsertVerificationParams{ID: db.NewID(), ChangeID: id, Ordinal: int32(i + 1), Item: clip.Runes(strings.TrimSpace(item), 300)}); err != nil {
			return err
		}
	}
	return nil
}

// resolve trova l'elemento del change (per chiave, id o numero dell'anagrafica) e la sua riga.
func (s *Service) resolve(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) (*engine.Element, string, error) {
	ref = strings.TrimSpace(ref)
	el, err := s.eng.Get(ctx, tx, actor, ref)
	if errors.Is(err, engine.ErrNotFound) {
		// Il numero dell'anagrafica (anche esterno) o un alias.
		elementID, qerr := changemgmtsql.New(tx).ElementByNumber(ctx, ref)
		if qerr == nil && elementID != nil {
			el, err = s.eng.Get(ctx, tx, actor, *elementID)
		}
	}
	if err != nil {
		return nil, "", err
	}
	if el.TypeKey != TypeKey {
		return nil, "", engine.ErrNotFound
	}
	id, err := s.rowFor(ctx, tx, el)
	return el, id, err
}

// canWork: chi può registrare le verifiche: scrive sugli elementi o ha uno dei ruoli del change.
func (s *Service) canWork(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element) (bool, error) {
	if actor.Has("element.write") {
		return true, nil
	}
	return engine.HasRole(ctx, tx, el.ID, actor.MemberID, []string{RoleChangeManager, RoleApplicationOwn, RoleOperationsOwn})
}

// Verifications legge le verifiche di un change.
func (s *Service) Verifications(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) (*Verifications, error) {
	el, id, err := s.resolve(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	return s.verificationsOf(ctx, tx, actor, el, id)
}

func (s *Service) verificationsOf(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, id string) (*Verifications, error) {
	rows, err := changemgmtsql.New(tx).VerificationRows(ctx, id)
	if err != nil {
		return nil, err
	}
	items := make([]Verification, 0, len(rows))
	for _, r := range rows {
		items = append(items, Verification{ID: r.ID, Ordinal: int(r.Ordinal), Item: r.Item, Outcome: r.Outcome, Note: r.Note, By: r.By, At: r.At})
	}
	out := &Verifications{Change: el.Key, State: el.State, Items: items, Delivered: el.State == PhaseHandedOver || el.State == PhaseClosed}
	for _, v := range items {
		switch v.Outcome {
		case "todo":
			out.Open++
		case "ko":
			out.Failed++
		}
	}
	if out.CanEdit, err = s.canWork(ctx, tx, actor, el); err != nil {
		return nil, err
	}
	out.CanEdit = out.CanEdit && el.State == PhaseObserving
	return out, nil
}

// SaveVerifications aggiorna le voci mentre il change è in osservazione.
func (s *Service) SaveVerifications(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string, in []VerificationInput) (*Verifications, error) {
	el, id, err := s.resolve(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	if ok, err := s.canWork(ctx, tx, actor, el); err != nil {
		return nil, err
	} else if !ok {
		return nil, engine.ErrForbidden
	}
	if el.State != PhaseObserving {
		return nil, engine.InvalidCode("validation.change.verifications_closed", "state",
			"le verifiche si registrano mentre il change è in osservazione (ora è «%s»)", el.State)
	}
	if len(in) > 100 {
		return nil, engine.InvalidValue("items", "al massimo 100 voci per volta")
	}
	if err := validateVerificationInputs(in); err != nil {
		return nil, err
	}
	changed := 0
	q := changemgmtsql.New(tx)
	for _, x := range in {
		if err := applyVerification(ctx, q, actor, id, x); err != nil {
			return nil, err
		}
		changed++
	}
	if changed > 0 {
		if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "devsecops.change.verifications", EntityType: TypeKey, EntityID: el.ID,
			ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, itemsAudit{Items: changed}); err != nil {
			return nil, err
		}
	}
	return s.verificationsOf(ctx, tx, actor, el, id)
}

// validateVerificationInputs controlla esiti e lunghezza delle note prima di scrivere qualsiasi voce.
func validateVerificationInputs(in []VerificationInput) error {
	for _, x := range in {
		if x.Outcome != nil && !slices.Contains(Outcomes, *x.Outcome) {
			return engine.InvalidCode("validation.change.verification_outcome", "outcome", "esito non ammesso (%s)", strings.Join(Outcomes, ", "))
		}
		note := ""
		if x.Note != nil {
			note = *x.Note
		}
		if len([]rune(note)) > 2000 {
			return engine.TooLong("note", 2000, "nota troppo lunga")
		}
	}
	return nil
}

// applyVerification aggiunge, toglie o decide una voce secondo i campi compilati.
func applyVerification(ctx context.Context, q *changemgmtsql.Queries, actor engine.Actor, id string, x VerificationInput) error {
	switch {
	case x.ID == "" && !x.Remove:
		item := strings.TrimSpace(x.Item)
		if item == "" {
			return engine.Required("item", "scrivi la voce da verificare")
		}
		if len([]rune(item)) > 300 {
			return engine.TooLong("item", 300, "voce troppo lunga")
		}
		outcome := "todo"
		if x.Outcome != nil {
			outcome = *x.Outcome
		}
		return q.AddVerification(ctx, changemgmtsql.AddVerificationParams{ID: db.NewID(), ChangeID: id, Item: item, Outcome: outcome,
			Note: deref2(x.Note), DecidedBy: sqlval.OptionalString(actor.MemberID)})
	case x.Remove:
		n, err := q.RemoveVerification(ctx, changemgmtsql.RemoveVerificationParams{ID: x.ID, ChangeID: id})
		if err != nil {
			return err
		}
		if n == 0 {
			return engine.InvalidCode("validation.change.verification_remove", "id", "si toglie solo una voce non ancora decisa")
		}
		return nil
	default:
		n, err := q.DecideVerification(ctx, changemgmtsql.DecideVerificationParams{ID: x.ID, ChangeID: id, Outcome: x.Outcome, Note: x.Note,
			DecidedBy: sqlval.OptionalString(actor.MemberID)})
		if err != nil {
			return err
		}
		if n == 0 {
			return engine.NotFound("id", "", "voce inesistente")
		}
		return nil
	}
}

func deref2(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// Settings sono le impostazioni dell'organizzazione.
type Settings struct {
	VerificationTemplate []string `json:"verification_template"`
}

// GetSettings legge l'elenco di partenza delle verifiche.
func (s *Service) GetSettings(ctx context.Context, tx pgx.Tx, actor engine.Actor) (*Settings, error) {
	if !actor.Has("element.read") {
		return nil, engine.ErrForbidden
	}
	if err := s.ensureReady(ctx, tx); err != nil {
		return nil, err
	}
	out := &Settings{VerificationTemplate: []string{}}
	tmpl, err := changemgmtsql.New(tx).VerificationTemplateForSettings(ctx)
	if err != nil {
		return nil, err
	}
	if tmpl != nil {
		out.VerificationTemplate = tmpl
	}
	return out, nil
}

// SaveSettings scrive l'elenco di partenza (solo chi amministra l'organizzazione).
func (s *Service) SaveSettings(ctx context.Context, tx pgx.Tx, actor engine.Actor, in Settings) (*Settings, error) {
	if !actor.Has("tenant.admin") {
		return nil, engine.ErrForbidden
	}
	if err := s.ensureReady(ctx, tx); err != nil {
		return nil, err
	}
	clean := []string{}
	for _, it := range in.VerificationTemplate {
		it = strings.TrimSpace(it)
		if it == "" {
			continue
		}
		if len([]rune(it)) > 300 {
			return nil, engine.TooLong("verification_template", 300, "voce troppo lunga")
		}
		clean = append(clean, it)
	}
	if len(clean) > 30 {
		return nil, engine.InvalidValue("verification_template", "al massimo 30 voci")
	}
	q := changemgmtsql.New(tx)
	if err := q.SetVerificationTemplate(ctx, clean); err != nil {
		return nil, err
	}
	tid, err := q.CurrentTenant(ctx)
	if err != nil {
		return nil, err
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "devsecops.change.settings", EntityType: "tenant", EntityID: tid,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, settingsAudit{Verifications: len(clean)}); err != nil {
		return nil, err
	}
	return &Settings{VerificationTemplate: clean}, nil
}

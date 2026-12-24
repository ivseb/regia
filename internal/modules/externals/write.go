package externals

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/externals/internal/externalsql"
	"regia/internal/platform/audit"
	"regia/internal/platform/sqlval"
)

const maxAddresses = 50

// Input è la descrizione di un servizio. Provider è il nome di chi lo vende, libero.
type Input struct {
	Name           string   `json:"name"`
	Provider       string   `json:"provider"`
	Way            string   `json:"way"`
	Purpose        string   `json:"purpose"`
	People         string   `json:"people"`
	DataLevel      string   `json:"data_level"`
	Data           string   `json:"data"`
	Region         string   `json:"region"`
	OwnerID        string   `json:"owner_id"`
	Agreement      string   `json:"agreement"`
	AgreementRef   string   `json:"agreement_ref"`
	AgreementUntil string   `json:"agreement_until"`
	Addresses      []string `json:"addresses"`
	// ProviderID collega il fornitore del registro; assente, il collegamento resta com'è.
	ProviderID *string `json:"provider_id"`
	// Applications sono le applicazioni che lo usano (chiave o identificativo): si leggono solo quando il servizio nasce.
	Applications []string `json:"applications"`
}

func (in *Input) clean() error {
	texts := []struct {
		field string
		v     *string
		most  int
	}{
		{"name", &in.Name, 200}, {"provider", &in.Provider, 200}, {"purpose", &in.Purpose, 500}, {"people", &in.People, 200},
		{"data", &in.Data, 500}, {"agreement_ref", &in.AgreementRef, 200},
	}
	for _, t := range texts {
		if *t.v = strings.TrimSpace(*t.v); utf8.RuneCountInString(*t.v) > t.most {
			return engine.InvalidValue(t.field, "al massimo %d caratteri", t.most)
		}
	}
	if in.Name == "" {
		return engine.Required("name", "serve il nome del servizio")
	}
	choices := []struct {
		field, v string
		among    []string
	}{
		{"way", in.Way, []string{"saas", "call", "page"}}, {"data_level", in.DataLevel, []string{"", "none", "usage", "personal", "sensitive"}},
		{"region", in.Region, []string{"", "eu", "outside"}}, {"agreement", in.Agreement, []string{"", "contract", "terms", "none"}},
	}
	for _, c := range choices {
		if !slices.Contains(c.among, c.v) {
			return engine.InvalidValue(c.field, "valore non ammesso: %q", c.v)
		}
	}
	var err error
	in.Addresses, err = cleanAddresses(in.Addresses)
	return err
}

// Create aggiunge un servizio. Chi guida un team può farlo per le sue applicazioni.
func (s *Service) Create(ctx context.Context, tx pgx.Tx, actor engine.Actor, in Input) (*Item, error) {
	q := externalsql.New(tx)
	if err := in.clean(); err != nil {
		return nil, err
	}
	if !manages(actor) {
		leads := false
		var err error
		if actor.MemberID != "" {
			leads, err = q.LeadsTeam(ctx, actor.MemberID)
		}
		if err != nil {
			return nil, err
		}
		if !leads {
			return nil, engine.ErrForbidden
		}
		if len(in.Applications) == 0 {
			return nil, engine.Required("applications", "indica quale delle tue applicazioni lo usa")
		}
	}
	id, err := q.InsertService(ctx, externalsql.InsertServiceParams{Name: in.Name, Addresses: []string{}, RecordedBy: sqlval.OptionalString(actor.MemberID), Recorded: true})
	if err != nil {
		return nil, err
	}
	if err := s.save(ctx, tx, q, actor, id, in); err != nil {
		return nil, err
	}
	for _, app := range in.Applications {
		if err := s.addUse(ctx, q, actor, id, app); err != nil {
			return nil, err
		}
	}
	if err := audit.AppendPayload(ctx, tx, event(actor, "create", id), saved{Name: in.Name, Applications: len(in.Applications)}); err != nil {
		return nil, err
	}
	return s.one(ctx, tx, actor, id)
}

// Update descrive un servizio; uno trovato da una pipeline da qui in poi è censito.
func (s *Service) Update(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, in Input) (*Item, error) {
	q := externalsql.New(tx)
	if _, err := s.lock(ctx, tx, q, actor, id); err != nil {
		return nil, err
	}
	if err := in.clean(); err != nil {
		return nil, err
	}
	if err := s.save(ctx, tx, q, actor, id, in); err != nil {
		return nil, err
	}
	return s.done(ctx, tx, actor, id, "update", saved{Name: in.Name})
}

func (s *Service) save(ctx context.Context, tx pgx.Tx, q *externalsql.Queries, actor engine.Actor, id string, in Input) error {
	if err := freeAddresses(ctx, q, id, in.Addresses); err != nil {
		return err
	}
	p := externalsql.SaveServiceParams{ID: id, Name: in.Name, Provider: in.Provider, Way: in.Way, Purpose: in.Purpose, People: in.People, DataLevel: in.DataLevel,
		Data: in.Data, Region: in.Region, Agreement: in.Agreement, AgreementRef: in.AgreementRef, Addresses: in.Addresses, By: sqlval.OptionalString(actor.MemberID)}
	if in.OwnerID != "" {
		if err := activeMember(ctx, q, "owner_id", in.OwnerID); err != nil {
			return err
		}
		p.OwnerID = &in.OwnerID
	}
	if in.AgreementUntil != "" {
		until, err := time.Parse(time.DateOnly, in.AgreementUntil)
		if err != nil {
			return engine.InvalidValue("agreement_until", "la data si scrive AAAA-MM-GG")
		}
		p.AgreementUntil = &until
	}
	if in.ProviderID != nil {
		p.SetProvider = true
		if *in.ProviderID != "" {
			if !engine.IsUUID(*in.ProviderID) {
				return engine.InvalidValue("provider_id", "fornitore sconosciuto")
			}
			ok, err := q.IsProvider(ctx, *in.ProviderID)
			if err != nil {
				return err
			}
			if !ok {
				return engine.InvalidValue("provider_id", "fornitore sconosciuto")
			}
			p.ProviderID = in.ProviderID
		}
	}
	return q.SaveService(ctx, p)
}

// freeAddresses: un indirizzo appartiene a un servizio solo, altrimenti una pipeline non saprebbe a quale assegnarlo.
func freeAddresses(ctx context.Context, q *externalsql.Queries, id string, addresses []string) error {
	known, err := q.KnownAddresses(ctx)
	if err != nil {
		return err
	}
	for _, k := range known {
		if k.ID != id && slices.Contains(addresses, k.Address) {
			return engine.InvalidValue("addresses", "%s è già l'indirizzo di «%s»: se sono lo stesso servizio, uniscili", k.Address, k.Name)
		}
	}
	return nil
}

func activeMember(ctx context.Context, q *externalsql.Queries, field, id string) error {
	if !engine.IsUUID(id) {
		return engine.InvalidValue(field, "persona sconosciuta")
	}
	ok, err := q.ActiveMember(ctx, id)
	if err != nil {
		return err
	}
	if !ok {
		return engine.InvalidValue(field, "persona sconosciuta o non più attiva")
	}
	return nil
}

// lock blocca il servizio per chi lo cambia: chi cura il censimento, chi ne risponde e la persona a cui è stato chiesto.
func (s *Service) lock(ctx context.Context, tx pgx.Tx, q *externalsql.Queries, actor engine.Actor, id string) (externalsql.LockServiceRow, error) {
	if !engine.IsUUID(id) {
		return externalsql.LockServiceRow{}, engine.ErrNotFound
	}
	row, err := q.LockService(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return row, engine.ErrNotFound
	}
	if err != nil {
		return row, err
	}
	if manages(actor) {
		return row, nil
	}
	x, err := s.one(ctx, tx, actor, id)
	if errors.Is(err, engine.ErrNotFound) || err == nil && !x.Edits {
		return row, engine.ErrForbidden
	}
	return row, err
}

// addUse registra che un'applicazione usa il servizio: lo dice chi cura il censimento o chi risponde dell'applicazione.
func (s *Service) addUse(ctx context.Context, q *externalsql.Queries, actor engine.Actor, id, ref string) error {
	app, err := s.application(ctx, q, actor, ref)
	if err != nil {
		return err
	}
	_, err = q.AddUse(ctx, externalsql.AddUseParams{ServiceID: id, ApplicationID: app, By: sqlval.OptionalString(actor.MemberID)})
	return err
}

func (s *Service) application(ctx context.Context, q *externalsql.Queries, actor engine.Actor, ref string) (string, error) {
	app, err := q.Application(ctx, ref)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", engine.InvalidValue("application", "applicazione sconosciuta: %s", ref)
	}
	if err != nil {
		return "", err
	}
	if !manages(actor) && (actor.MemberID == "" || app.LeadID != actor.MemberID) {
		return "", engine.ErrForbidden
	}
	return app.ID, nil
}

// Use dice che un'applicazione usa il servizio, o che non lo usa più. Ciò che trova una pipeline non si cancella a parole:
// sparisce quando un controllo non lo trova.
func (s *Service) Use(ctx context.Context, tx pgx.Tx, actor engine.Actor, id, ref string, uses bool) (*Item, error) {
	q := externalsql.New(tx)
	if !engine.IsUUID(id) {
		return nil, engine.ErrNotFound
	}
	if _, err := q.LockService(ctx, id); errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.ErrNotFound
	} else if err != nil {
		return nil, err
	}
	if uses {
		if err := s.addUse(ctx, q, actor, id, ref); err != nil {
			return nil, err
		}
		return s.done(ctx, tx, actor, id, "use", used{Application: ref, Uses: true})
	}
	app, err := s.application(ctx, q, actor, ref)
	if err != nil {
		return nil, err
	}
	if _, err := q.RemoveUse(ctx, externalsql.RemoveUseParams{ServiceID: id, ApplicationID: app}); err != nil {
		return nil, err
	}
	return s.done(ctx, tx, actor, id, "use", used{Application: ref})
}

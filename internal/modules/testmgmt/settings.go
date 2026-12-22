package testmgmt

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/testmgmt/internal/testsql"
	"regia/internal/platform/audit"
	"regia/internal/platform/sqlval"
)

// Strumento dei test (migrazione 0127): quali origini contano per certificazione, gate ed
// evidenze. «alm» = solo ALM; «native» = solo Regia (con lo storico importato); «both» = tutto.
const (
	SourceALM    = "alm"
	SourceNative = "native"
	SourceBoth   = "both"
)

var sources = []string{SourceALM, SourceNative, SourceBoth}

// AppSource è la scelta di un'applicazione diversa da quella dell'organizzazione.
type AppSource struct {
	Application Ref       `json:"application"`
	Source      string    `json:"source"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// Settings sono le impostazioni della gestione dei test.
type Settings struct {
	Source       string      `json:"source"`
	JUnitSpace   *string     `json:"junit_space"` // chiave dello spazio dei casi automatici
	Applications []AppSource `json:"applications"`
	ALM          struct {
		Integrations int `json:"integrations"`
		TestSets     int `json:"test_sets"`
	} `json:"alm"`
	Native struct {
		Cases  int `json:"cases"`
		Cycles int `json:"cycles"`
	} `json:"native"`
	UpdatedAt *time.Time `json:"updated_at"`
	Can       Can        `json:"can"`
	// ExitDefaults: i criteri di uscita per tipo di ciclo in vigore (predefiniti del codice e scelte dell'organizzazione).
	ExitDefaults map[string]ExitCriteria `json:"exit_defaults"`
}

// GetSettings restituisce lo strumento dei test, le eccezioni per applicazione e quanto c'è già
// da ciascuna fonte.
func (s *Service) GetSettings(ctx context.Context, tx pgx.Tx, actor engine.Actor) (*Settings, error) {
	if !canRead(actor) {
		return nil, engine.ErrForbidden
	}
	st := &Settings{Source: SourceBoth, Applications: []AppSource{}, Can: can(actor), ExitDefaults: map[string]ExitCriteria{}}
	q := testsql.New(tx)
	cur, err := q.GetTestingSettings(ctx)
	switch {
	case err == nil:
		st.Source, st.JUnitSpace, st.UpdatedAt = cur.Source, cur.JunitSpace, &cur.UpdatedAt
	case !errors.Is(err, pgx.ErrNoRows):
		return nil, err
	}
	for _, k := range CycleKinds {
		c, err := effectiveCriteria(ctx, tx, k, nil)
		if err != nil {
			return nil, err
		}
		st.ExitDefaults[k] = c
	}
	apps, err := q.ListAppSources(ctx)
	if err != nil {
		return nil, err
	}
	st.Applications = make([]AppSource, len(apps))
	for i, a := range apps {
		st.Applications[i] = AppSource{Application: Ref{ID: a.ApplicationID, Key: a.Ref, Title: a.Title}, Source: a.Source, UpdatedAt: a.UpdatedAt}
	}
	counts, err := q.SourceCounts(ctx)
	if err != nil {
		return nil, err
	}
	st.ALM.Integrations, st.ALM.TestSets = int(counts.Integrations), int(counts.TestSets)
	st.Native.Cases, st.Native.Cycles = int(counts.Cases), int(counts.Cycles)
	return st, nil
}

// SettingsInput cambia lo strumento dei test dell'organizzazione.
type SettingsInput struct {
	Source     *string `json:"source"`
	JUnitSpace *string `json:"junit_space"` // "" = nessuno
	// ExitDefaults: criteri di uscita predefiniti per tipo di ciclo; un tipo con {} torna ai predefiniti del codice.
	ExitDefaults map[string]*ExitCriteria `json:"exit_defaults"`
}

func checkSource(src string) error {
	if !slices.Contains(sources, src) {
		return engine.InvalidCode("validation.testing.source", "source", "strumento dei test non valido: alm, native o both")
	}
	return nil
}

// SaveSettings salva lo strumento dei test dell'organizzazione (testing.admin o tenant.admin).
func (s *Service) SaveSettings(ctx context.Context, tx pgx.Tx, actor engine.Actor, in SettingsInput) (*Settings, error) {
	if !can(actor).Admin {
		return nil, engine.ErrForbidden
	}
	q := testsql.New(tx)
	if err := q.EnsureSettingsRow(ctx); err != nil {
		return nil, err
	}
	// Le chiavi cambiano con i tipi di ciclo configurati (exit_defaults_<tipo>), quindi la traccia resta una mappa.
	payload := map[string]any{}
	if in.Source != nil {
		if err := checkSource(*in.Source); err != nil {
			return nil, err
		}
		if err := q.SetSettingsSource(ctx, *in.Source); err != nil {
			return nil, err
		}
		payload["source"] = *in.Source
	}
	if in.JUnitSpace != nil {
		var sp *string
		if strings.TrimSpace(*in.JUnitSpace) != "" {
			x, _, err := s.spaceOf(ctx, tx, actor, *in.JUnitSpace)
			if err != nil {
				return nil, err
			}
			if err := ensureCaseType(ctx, tx, x.ID); err != nil {
				return nil, err
			}
			sp = &x.ID
		}
		if err := q.SetSettingsJunitSpace(ctx, sp); err != nil {
			return nil, err
		}
		payload["junit_space"] = *in.JUnitSpace
	}
	for kind, c := range in.ExitDefaults {
		if !validKind(kind) || c == nil {
			return nil, engine.InvalidCode("validation.testing.cycle_kind", "exit_defaults", "tipo di ciclo non valido")
		}
		if err := c.validate(); err != nil {
			return nil, err
		}
		raw, _ := json.Marshal(c)
		if string(raw) == "{}" {
			if err := q.ClearExitDefault(ctx, kind); err != nil {
				return nil, err
			}
			continue
		}
		if err := q.SetExitDefault(ctx, testsql.SetExitDefaultParams{Kind: kind, Criteria: raw}); err != nil {
			return nil, err
		}
		payload["exit_defaults_"+kind] = true
	}
	if err := q.TouchSettings(ctx, sqlval.OptionalString(actor.MemberID)); err != nil {
		return nil, err
	}
	if err := audit.Append(ctx, tx, audit.Event{Action: "testing.settings.update", EntityType: "testing_settings",
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP, Payload: payload}); err != nil {
		return nil, err
	}
	return s.GetSettings(ctx, tx, actor)
}

// SetAppSource sceglie lo strumento dei test di un'applicazione ("" = come l'organizzazione).
func (s *Service) SetAppSource(ctx context.Context, tx pgx.Tx, actor engine.Actor, appRef, src string) (*Settings, error) {
	if !can(actor).Admin {
		return nil, engine.ErrForbidden
	}
	app, err := s.appOf(ctx, tx, actor, appRef)
	if err != nil {
		return nil, err
	}
	if src == "" {
		if err := testsql.New(tx).ClearAppSource(ctx, app.ID); err != nil {
			return nil, err
		}
	} else {
		if err := checkSource(src); err != nil {
			return nil, err
		}
		if err := testsql.New(tx).SetAppSource(ctx, testsql.SetAppSourceParams{ApplicationID: app.ID, Source: src, MemberID: sqlval.OptionalString(actor.MemberID)}); err != nil {
			return nil, err
		}
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "testing.settings.application", EntityType: "testing_settings", EntityID: app.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, struct {
		Application string `json:"application"`
		Source      string `json:"source"`
	}{app.Key, src}); err != nil {
		return nil, err
	}
	return s.GetSettings(ctx, tx, actor)
}

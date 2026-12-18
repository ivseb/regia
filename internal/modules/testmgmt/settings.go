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
	err := tx.QueryRow(ctx, `select t.source, sp.key, t.updated_at from testing_settings t left join spaces sp on sp.tenant_id = t.tenant_id and sp.id = t.junit_space_id`).
		Scan(&st.Source, &st.JUnitSpace, &st.UpdatedAt)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	for _, k := range CycleKinds {
		c, err := effectiveCriteria(ctx, tx, k, nil)
		if err != nil {
			return nil, err
		}
		st.ExitDefaults[k] = c
	}
	rows, err := tx.Query(ctx, `select a.application_id, coalesce(e.ref, ''), e.title, a.source, a.updated_at
		from testing_app_source a join elements e on e.tenant_id = a.tenant_id and e.id = a.application_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
		join spaces sa on sa.tenant_id = e.tenant_id and sa.id = e.space_id order by e.title`)
	if err != nil {
		return nil, err
	}
	if st.Applications, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (AppSource, error) {
		var x AppSource
		err := r.Scan(&x.Application.ID, &x.Application.Key, &x.Application.Title, &x.Source, &x.UpdatedAt)
		return x, err
	}); err != nil {
		return nil, err
	}
	if err := tx.QueryRow(ctx, `select (select count(*) from integrations where kind = 'alm'), (select count(*) from test_sets where origin = 'alm'),
			(select count(*) from ext_test_case x join elements e on e.tenant_id = x.tenant_id and e.id = x.element_id where e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))),
			(select count(*) from test_sets where origin <> 'alm')`).
		Scan(&st.ALM.Integrations, &st.ALM.TestSets, &st.Native.Cases, &st.Native.Cycles); err != nil {
		return nil, err
	}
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
	if _, err := tx.Exec(ctx, `insert into testing_settings (tenant_id) values (app_tenant()) on conflict do nothing`); err != nil {
		return nil, err
	}
	payload := map[string]any{}
	if in.Source != nil {
		if err := checkSource(*in.Source); err != nil {
			return nil, err
		}
		if _, err := tx.Exec(ctx, `update testing_settings set source = $1`, *in.Source); err != nil {
			return nil, err
		}
		payload["source"] = *in.Source
	}
	if in.JUnitSpace != nil {
		var sp any
		if strings.TrimSpace(*in.JUnitSpace) != "" {
			x, _, err := s.spaceOf(ctx, tx, actor, *in.JUnitSpace)
			if err != nil {
				return nil, err
			}
			if err := ensureCaseType(ctx, tx, x.ID); err != nil {
				return nil, err
			}
			sp = x.ID
		}
		if _, err := tx.Exec(ctx, `update testing_settings set junit_space_id = $1`, sp); err != nil {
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
			_, err := tx.Exec(ctx, `update testing_settings set exit_defaults = exit_defaults - $1::text`, kind)
			if err != nil {
				return nil, err
			}
			continue
		}
		if _, err := tx.Exec(ctx, `update testing_settings set exit_defaults = jsonb_set(exit_defaults, array[$1::text], $2::jsonb)`, kind, string(raw)); err != nil {
			return nil, err
		}
		payload["exit_defaults_"+kind] = true
	}
	if _, err := tx.Exec(ctx, `update testing_settings set updated_by = $1, updated_at = now()`, sqlval.Nullable(actor.MemberID)); err != nil {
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
		if _, err := tx.Exec(ctx, `delete from testing_app_source where application_id = $1`, app.ID); err != nil {
			return nil, err
		}
	} else {
		if err := checkSource(src); err != nil {
			return nil, err
		}
		if _, err := tx.Exec(ctx, `insert into testing_app_source (tenant_id, application_id, source, updated_by) values (app_tenant(), $1, $2, $3)
			on conflict (tenant_id, application_id) do update set source = excluded.source, updated_by = excluded.updated_by, updated_at = now()`,
			app.ID, src, sqlval.Nullable(actor.MemberID)); err != nil {
			return nil, err
		}
	}
	if err := audit.Append(ctx, tx, audit.Event{Action: "testing.settings.application", EntityType: "testing_settings", EntityID: app.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP, Payload: map[string]any{"application": app.Key, "source": src}}); err != nil {
		return nil, err
	}
	return s.GetSettings(ctx, tx, actor)
}

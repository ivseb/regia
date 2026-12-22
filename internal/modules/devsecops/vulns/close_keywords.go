package vulns

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/contract"
	"regia/internal/modules/devsecops/core"
	"regia/internal/modules/devsecops/internal/vulnsql"
	"regia/internal/platform/sqlval"
)

// Chiusura con le parole chiave: «fixes HL-12» in un commit del branch predefinito (o nel
// titolo di una PR unita) porta l'elemento nella fase finale. Spenta per default; si accende
// per il tenant e si forza a sì o a no per spazio. Il passaggio è quello del processo: deve
// esistere dalla fase attuale, valgono le guardie e i campi obbligatori; i passaggi di
// sistema restano esclusi. Se non è possibile, resta una nota nella storia dell'elemento.

// ReleaseSettings sono le impostazioni dei rilasci del tenant.
type ReleaseSettings struct {
	CloseOnKeywords bool        `json:"close_on_keywords"`
	CertSections    []string    `json:"cert_sections"`
	Spaces          []SpaceFlag `json:"spaces"` // eccezioni per spazio
	UpdatedAt       *time.Time  `json:"updated_at"`
	CanConfigure    bool        `json:"can_configure"`
}

// SpaceFlag è l'eccezione di uno spazio (Close: sì o no; senza riga lo spazio eredita).
type SpaceFlag struct {
	Key   string `json:"key"`
	Name  string `json:"name"`
	Close bool   `json:"close_on_keywords"`
}

// CertSections sono le sezioni della certificazione del rilascio, nell'ordine predefinito.
var CertSections = []string{"change", "releases", "items", "tests", "sonar", "security", "gate"}

// LoadReleaseSettings legge le impostazioni dei rilasci con le eccezioni per spazio; senza riga
// salvata valgono la chiusura per parole chiave spenta e l'ordine predefinito delle sezioni.
func LoadReleaseSettings(ctx context.Context, tx pgx.Tx) (ReleaseSettings, error) {
	st := ReleaseSettings{CertSections: append([]string(nil), CertSections...), Spaces: []SpaceFlag{}}
	q := vulnsql.New(tx)
	row, err := q.ReleaseSettings(ctx)
	if err == nil {
		st.CloseOnKeywords, st.CertSections, st.UpdatedAt = row.CloseOnKeywords, row.CertSections, &row.UpdatedAt
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return st, err
	}
	flags, err := q.SpaceCloseFlags(ctx)
	if err != nil {
		return st, err
	}
	for _, f := range flags {
		st.Spaces = append(st.Spaces, SpaceFlag{Key: f.Key, Name: f.Name, Close: f.CloseOnKeywords})
	}
	return st, nil
}

// ReleaseSettingsOf restituisce le impostazioni (lettura: element.read).
func (s *Service) ReleaseSettingsOf(ctx context.Context, tx pgx.Tx, actor engine.Actor) (*ReleaseSettings, error) {
	if !actor.Has(core.PermRead) {
		return nil, engine.ErrForbidden
	}
	st, err := LoadReleaseSettings(ctx, tx)
	if err != nil {
		return nil, err
	}
	st.CanConfigure = core.CanConfigure(actor)
	return &st, nil
}

// ReleaseSettingsInput: le eccezioni per spazio si indicano tutte (sostituiscono le
// precedenti); Close nil = lo spazio eredita.
type ReleaseSettingsInput struct {
	CloseOnKeywords bool     `json:"close_on_keywords"`
	CertSections    []string `json:"cert_sections"`
	Spaces          []struct {
		Key   string `json:"key"`
		Close *bool  `json:"close_on_keywords"`
	} `json:"spaces"`
}

// SaveReleaseSettings salva le impostazioni dei rilasci (catalogo o amministratore).
func (s *Service) SaveReleaseSettings(ctx context.Context, tx pgx.Tx, actor engine.Actor, in ReleaseSettingsInput) (*ReleaseSettings, error) {
	if !core.CanConfigure(actor) {
		return nil, engine.ErrForbidden
	}
	sections := []string{}
	seen := map[string]bool{}
	for _, k := range in.CertSections {
		k = strings.ToLower(strings.TrimSpace(k))
		if seen[k] {
			continue
		}
		known := false
		for _, c := range CertSections {
			known = known || c == k
		}
		if !known {
			return nil, engine.InvalidValue("cert_sections", "sezione sconosciuta: %s", k)
		}
		seen[k] = true
		sections = append(sections, k)
	}
	if in.CertSections == nil {
		sections = append(sections, CertSections...)
	}
	q := vulnsql.New(tx)
	if err := q.SaveReleaseSettings(ctx, vulnsql.SaveReleaseSettingsParams{CloseOnKeywords: in.CloseOnKeywords, CertSections: sections,
		UpdatedBy: sqlval.OptionalString(actor.MemberID)}); err != nil {
		return nil, err
	}
	if in.Spaces != nil {
		if err := q.ClearSpaceCloseFlags(ctx); err != nil {
			return nil, err
		}
		for _, sp := range in.Spaces {
			if sp.Close == nil {
				continue
			}
			written, err := q.SetSpaceCloseFlag(ctx, vulnsql.SetSpaceCloseFlagParams{Key: strings.TrimSpace(sp.Key), CloseOnKeywords: *sp.Close})
			if err != nil {
				return nil, err
			}
			if written == 0 {
				return nil, engine.InvalidValue("spaces", "spazio sconosciuto: %s", sp.Key)
			}
		}
	}
	if err := vulnAudit(ctx, tx, actor, "devsecops.release_settings", "devsecops_release_settings", "", struct {
		CloseOnKeywords bool     `json:"close_on_keywords"`
		CertSections    []string `json:"cert_sections"`
		Spaces          int      `json:"spaces"`
	}{in.CloseOnKeywords, sections, len(in.Spaces)}); err != nil {
		return nil, err
	}
	return s.ReleaseSettingsOf(ctx, tx, actor)
}

// CloseEnabled: la chiusura con le parole chiave vale per lo spazio indicato?
func CloseEnabled(ctx context.Context, tx pgx.Tx, spaceID string) (bool, error) {
	return vulnsql.New(tx).CloseOnKeywordsEnabled(ctx, spaceID)
}

// CloseByCommit porta l'elemento nella fase finale per un commit con «fixes KEY». Non
// restituisce mai un errore di processo: un passaggio non possibile lascia una nota nella
// storia. Gli errori del database sì.
func (s *Service) CloseByCommit(ctx context.Context, tx pgx.Tx, actor engine.Actor, elementID string, c contract.Commit, sha string, ck contract.CloseKey) error {
	el, err := s.Eng.Get(ctx, tx, actor, elementID)
	if err != nil {
		if errors.Is(err, engine.ErrNotFound) || errors.Is(err, engine.ErrForbidden) {
			return nil
		}
		return err
	}
	if el.StateCategory == "done" || el.StateCategory == "cancelled" {
		return nil
	}
	short := sha
	if len(short) > 7 {
		short = short[:7]
	}
	note := &vulnCloseNote{SHA: sha, URL: CleanURL(c.URL), Keyword: ck.Keyword, Key: ck.Ref.String(), Source: c.Source}
	if c.PRNumber > 0 {
		note.PRNumber = c.PRNumber
	}
	done, forward, err := s.doneTransitions(ctx, tx, actor, el)
	if err != nil {
		return err
	}
	to := ""
	switch {
	case len(done) == 1:
		to = done[0]
	case len(forward) == 1:
		to = forward[0]
	}
	if to == "" {
		note.Reason = "not_allowed"
		if len(done) > 1 {
			note.Reason = "ambiguous"
		}
		return engine.AddActivity(ctx, tx, el.ID, actor.MemberID, "commit", "close_skipped", note, nil)
	}
	comment := "Chiuso dal commit " + short + " (" + ck.Keyword + " " + ck.Ref.String() + ")"
	return s.transitionClosing(ctx, tx, actor, el, to, comment, note)
}

// doneTransitions elenca i passaggi disponibili che portano in una fase finale, e tra
// questi quelli in avanti.
func (s *Service) doneTransitions(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element) (done, forward []string, err error) {
	avail, err := s.Eng.Available(ctx, tx, actor, el)
	if err != nil {
		return nil, nil, err
	}
	for _, tv := range avail {
		if len(tv.Blocked) > 0 {
			continue
		}
		cat, err := vulnsql.New(tx).DoneTransitionCategory(ctx, vulnsql.DoneTransitionCategoryParams{CurrentStateID: el.StateID, Name: tv.To})
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return nil, nil, err
		}
		if cat != "done" {
			continue
		}
		done = append(done, tv.To)
		if tv.Forward {
			forward = append(forward, tv.To)
		}
	}
	return done, forward, nil
}

// transitionClosing esegue il passaggio in un savepoint: un errore del motore (guardia,
// campo) non deve annullare la sincronizzazione.
func (s *Service) transitionClosing(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, to, comment string, note *vulnCloseNote) error {
	sp, err := tx.Begin(ctx)
	if err != nil {
		return err
	}
	if _, err := s.Eng.Transition(ctx, sp, actor, el.ID, to, comment, engine.TransitionOpts{}); err != nil {
		if rbErr := sp.Rollback(ctx); rbErr != nil {
			return rbErr
		}
		var ve *engine.ValidationError
		if errors.As(err, &ve) || errors.Is(err, engine.ErrForbidden) {
			note.Reason = "not_allowed"
			return engine.AddActivity(ctx, tx, el.ID, actor.MemberID, "commit", "close_skipped", note, nil)
		}
		return err
	}
	if err := sp.Commit(ctx); err != nil {
		return err
	}
	note.To = to
	return engine.AddActivity(ctx, tx, el.ID, actor.MemberID, "commit", "closed", note, nil)
}

package governance

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"sort"
	"strings"
	"time"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
	"regia/internal/engine"
	"regia/internal/modules/change"
	"regia/internal/modules/devsecops"
	"regia/internal/platform/auth"
	"regia/internal/platform/rbac"
)

type cabFile struct {
	Version    string `json:"version"`
	sections   map[string]string
	Change     *change.View                 `json:"change"`
	Releases   []devsecops.CABRelease       `json:"releases"`
	Conflicts  []devsecops.CalendarConflict `json:"conflicts"`
	Sessions   []cabTask                    `json:"sessions"`
	References []string                     `json:"references,omitempty"`
	ReviewedAt *time.Time                   `json:"reviewed_at,omitempty"`
	Previous   string                       `json:"previous,omitempty"`
	Changed    []string                     `json:"changed,omitempty"`
}

type cabTask = devsecops.CABTask

func (s *Server) cabTasks(ctx context.Context, tx pgx.Tx, a engine.Actor, ref string) ([]cabTask, error) {
	// Basta leggere in un'unità: ogni compito passa poi dal controllo di lettura del suo elemento.
	if !a.HasSomewhere(rbac.ElementRead) {
		return nil, engine.ErrForbidden
	}
	items, err := devsecops.CABTasks(ctx, tx, ref, a.MemberID)
	if err != nil {
		return nil, err
	}
	if ref != "" {
		return items, nil
	}
	out := []cabTask{}
	for _, it := range items {
		if _, err := s.Engine.Get(ctx, tx, a, it.Key); err == nil {
			out = append(out, it)
		} else if !errors.Is(err, engine.ErrForbidden) && !errors.Is(err, engine.ErrNotFound) {
			return nil, err
		}
	}
	return out, nil
}

// cabInbox elenca i compiti del CAB per chi chiama, limitati agli elementi che può leggere.
func (s *Server) cabInbox(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (itemsOut[cabTask], error) {
		items, err := s.cabTasks(r.Context(), tx, shared.ActorOf(r, p), "")
		return itemsOut[cabTask]{items}, err
	})
}

func sectionHash(x any) (string, error) {
	b, err := json.Marshal(x)
	if err != nil {
		return "", err
	}
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:]), nil
}

func (s *Server) cabEvidence(ctx context.Context, tx pgx.Tx, a engine.Actor, ref string) (*cabFile, error) {
	if s.Change == nil || s.DevSecOps == nil {
		return nil, engine.ErrNotFound
	}
	c, err := s.Change.View(ctx, tx, a, ref)
	if err != nil {
		return nil, err
	}
	// La richiesta rimane nel proprio modulo. Le prove CAB usano la scheda change.
	c.Request = nil
	x := &cabFile{Change: c, sections: map[string]string{}, Conflicts: []devsecops.CalendarConflict{}}
	if x.Releases, err = s.DevSecOps.CABReleases(ctx, tx, a, c.ID); err != nil {
		return nil, err
	}
	if x.Sessions, err = s.cabTasks(ctx, tx, a, c.Key); err != nil {
		return nil, err
	}
	if start, err := time.Parse(time.RFC3339, c.WindowStart); err == nil {
		x.Conflicts, err = s.DevSecOps.VisibleChangeConflicts(ctx, tx, a, c.Key, start)
		if err != nil {
			return nil, err
		}
	}
	// Un ticket collegato all'esterno continua a identificare il medesimo
	// passaggio anche se il numero esterno è diventato un alias.
	if a.Has(rbac.VulnRead) {
		refs := []string{strings.ToUpper(c.Number), strings.ToUpper(c.Key)}
		for _, alias := range c.Aliases {
			refs = append(refs, strings.ToUpper(alias))
		}
		x.References, err = devsecops.HandoffTickets(ctx, tx, refs)
		if err != nil {
			return nil, err
		}
	}
	// L'impronta è indipendente dai comandi disponibili al lettore. Il riepilogo
	// dei riferimenti esterni è riservato ai profili autorizzati a leggere le CVE.
	for _, section := range []struct {
		key   string
		value []any
	}{
		{"change", []any{c.Key, c.Number, c.Title, c.Class, c.State, c.Model, c.Impact, c.Exposure, c.Risk, c.Applications, c.Scope.Revision, c.Scope.Review}},
		{"window", []any{c.WindowStart, c.WindowEnd, c.Rollback, x.Conflicts}},
		{"owners", []any{c.ChangeManager, c.AppOwner, c.OpsOwner, c.Conditions}},
		{"releases", []any{x.Releases, c.Scope.Stamp}},
		{"checks", []any{c.Verifications, c.Outcome, c.Authorization, c.HandedOver, c.Decisions}},
	} {
		if x.sections[section.key], err = sectionHash(section.value); err != nil {
			return nil, err
		}
	}
	if x.Version, err = sectionHash(x.sections); err != nil {
		return nil, err
	}
	var old map[string]string
	x.Previous, x.ReviewedAt, old, err = devsecops.LastCABReview(ctx, tx, c.ID, a.MemberID)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	if x.Previous != "" {
		for key, val := range x.sections {
			if old[key] != val {
				x.Changed = append(x.Changed, key)
			}
		}
		sort.Strings(x.Changed)
	}
	return x, nil
}

// cabFileView restituisce il fascicolo di un change per il CAB (dettagli del change, rilasci, conflitti di calendario, sedute) con la sua versione.
func (s *Server) cabFileView(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*cabFile, error) {
		return s.cabEvidence(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"))
	})
}

// cabFileReview registra che chi chiama ha esaminato il fascicolo di un change nella versione indicata. Se il fascicolo nel frattempo è cambiato la richiesta è rifiutata.
func (s *Server) cabFileReview(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Version string `json:"version"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		a := shared.ActorOf(r, p)
		x, err := s.cabEvidence(r.Context(), tx, a, r.PathValue("ref"))
		if err != nil {
			return nil, err
		}
		return map[string]bool{"ok": true}, saveCABReview(r.Context(), tx, a, x, "", in.Version)
	})
}

func (s *Server) pinCABDecision(ctx context.Context, tx pgx.Tx, a engine.Actor, id, ref, version string) error {
	el, err := s.Engine.Get(ctx, tx, a, ref)
	if err != nil {
		return err
	}
	if el.TypeKey != "change" {
		return nil
	}
	x, err := s.cabEvidence(ctx, tx, a, ref)
	if err != nil {
		return err
	}
	if x.Change.Scope != nil && x.Change.Scope.Review != "" {
		return engine.Invalid("scope", "Il perimetro del change è cambiato. Prima di decidere serve una nuova richiesta.")
	}
	return saveCABReview(ctx, tx, a, x, id, version)
}

func saveCABReview(ctx context.Context, tx pgx.Tx, a engine.Actor, x *cabFile, meeting, version string) error {
	if a.MemberID == "" {
		return engine.ErrForbidden
	}
	if version == "" || version != x.Version {
		return engine.InvalidValue("evidence_version", "Il fascicolo è cambiato. Aggiorna le prove prima di procedere.")
	}
	return devsecops.InsertCABReview(ctx, tx, x.Change.ID, a.MemberID, meeting, x.Version, x.sections)
}

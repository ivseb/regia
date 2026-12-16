package api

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

	"github.com/jackc/pgx/v5"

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
type cabTask struct {
	Meeting string    `json:"meeting"`
	Body    string    `json:"body"`
	At      time.Time `json:"at"`
	Key     string    `json:"key"`
	Title   string    `json:"title"`
	Purpose string    `json:"purpose"`
	Outcome string    `json:"outcome"`
	Version string    `json:"version,omitempty"`
}

func (s *Server) cabTasks(ctx context.Context, tx pgx.Tx, a engine.Actor, ref string) ([]cabTask, error) {
	if !a.Has(rbac.ElementRead) {
		return nil, engine.ErrForbidden
	}
	rows, err := tx.Query(ctx, `select m.id::text,b.name,m.scheduled_at,e.ref,e.title,i.purpose,coalesce(i.outcome,''),
 coalesce((select v.version from cab_reviews v join changes c on c.id=v.change_id and c.tenant_id=v.tenant_id
 where v.meeting_id=m.id and c.element_id=e.id order by v.reviewed_at desc limit 1),'')
 from meetings m join governance_bodies b on b.tenant_id=m.tenant_id and b.id=m.body_id
 join meeting_items i on i.tenant_id=m.tenant_id and i.meeting_id=m.id
 join elements e on e.id=i.element_id and e.tenant_id=i.tenant_id and e.deleted_at is null
 join element_types t on t.id=e.type_id and t.tenant_id=e.tenant_id and t.key='change'
 where b.kind=any($1) and m.status<>'cancelled' and
 (($2<>'' and e.ref=$2) or ($2='' and i.outcome is null and m.status in ('planned','convened','held') and
 (b.chair_id::text=$3 or b.secretary_id::text=$3 or exists(select 1 from meeting_attendance ma where ma.meeting_id=m.id and ma.member_id::text=$3))))
 order by m.scheduled_at desc,m.id,e.ref limit 200`, cabKinds, ref, a.MemberID)
	if err != nil {
		return nil, err
	}
	items, err := pgx.CollectRows(rows, pgx.RowToStructByPos[cabTask])
	if err != nil {
		return nil, err
	}
	if ref != "" {
		return items, nil
	}
	out := []cabTask{}
	for _, it := range items {
		if _, err := s.eng.Get(ctx, tx, a, it.Key); err == nil {
			out = append(out, it)
		} else if !errors.Is(err, engine.ErrForbidden) && !errors.Is(err, engine.ErrNotFound) {
			return nil, err
		}
	}
	return out, nil
}
func (s *Server) cabInbox(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := s.cabTasks(r.Context(), tx, actorOf(r, p), "")
		return map[string]any{"items": items}, err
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
	if s.chg == nil || s.dso == nil {
		return nil, engine.ErrNotFound
	}
	c, err := s.chg.View(ctx, tx, a, ref)
	if err != nil {
		return nil, err
	}
	// La richiesta rimane nel proprio modulo. Le prove CAB usano la scheda change.
	c.Request = nil
	x := &cabFile{Change: c, sections: map[string]string{}, Conflicts: []devsecops.CalendarConflict{}}
	if x.Releases, err = s.dso.CABReleases(ctx, tx, a, c.ID); err != nil {
		return nil, err
	}
	if x.Sessions, err = s.cabTasks(ctx, tx, a, c.Key); err != nil {
		return nil, err
	}
	if start, err := time.Parse(time.RFC3339, c.WindowStart); err == nil {
		x.Conflicts, err = s.dso.VisibleChangeConflicts(ctx, tx, a, c.Key, start)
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
		rows, err := tx.Query(ctx, `select distinct ticket from cve_handoffs where upper(change_ref)=any($1) and ticket<>'' order by ticket`, refs)
		if err != nil {
			return nil, err
		}
		x.References, err = pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			return nil, err
		}
	}
	// L'impronta è indipendente dai comandi disponibili al lettore. Il riepilogo
	// dei riferimenti esterni è riservato ai profili autorizzati a leggere le CVE.
	for key, value := range map[string]any{
		"change":   []any{c.Key, c.Number, c.Title, c.Class, c.State, c.Model, c.Impact, c.Exposure, c.Risk, c.Applications, c.Scope.Revision, c.Scope.Review},
		"window":   []any{c.WindowStart, c.WindowEnd, c.Rollback, x.Conflicts},
		"owners":   []any{c.ChangeManager, c.AppOwner, c.OpsOwner, c.Conditions},
		"releases": []any{x.Releases, c.Scope.Stamp},
		"checks":   []any{c.Verifications, c.Outcome, c.Authorization, c.HandedOver, c.Decisions},
	} {
		if x.sections[key], err = sectionHash(value); err != nil {
			return nil, err
		}
	}
	if x.Version, err = sectionHash(x.sections); err != nil {
		return nil, err
	}
	var old map[string]string
	err = tx.QueryRow(ctx, `select version,reviewed_at,sections from cab_reviews where change_id=$1 and member_id::text=$2 order by reviewed_at desc,id limit 1`, c.ID, a.MemberID).Scan(&x.Previous, &x.ReviewedAt, &old)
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
func (s *Server) cabFileView(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*cabFile, error) {
		return s.cabEvidence(r.Context(), tx, actorOf(r, p), r.PathValue("ref"))
	})
}
func (s *Server) cabFileReview(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Version string `json:"version"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		a := actorOf(r, p)
		x, err := s.cabEvidence(r.Context(), tx, a, r.PathValue("ref"))
		if err != nil {
			return nil, err
		}
		return map[string]bool{"ok": true}, saveCABReview(r.Context(), tx, a, x, "", in.Version)
	})
}

func (s *Server) pinCABDecision(ctx context.Context, tx pgx.Tx, a engine.Actor, id, ref, version string) error {
	el, err := s.eng.Get(ctx, tx, a, ref)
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
	_, err := tx.Exec(ctx, `insert into cab_reviews(tenant_id,change_id,member_id,meeting_id,version,sections)
 values(app_tenant(),$1,$2,nullif($3,'')::uuid,$4,$5)`, x.Change.ID, a.MemberID, meeting, x.Version, x.sections)
	return err
}

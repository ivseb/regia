package api

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/change"
	"regia/internal/modules/sectest"
	"regia/internal/platform/audit"
	"regia/internal/platform/auth"
	"regia/internal/platform/rbac"
)

// L'incarico è un canale separato dal perimetro applicativo del fornitore.
// Ai destinatari non si restituiscono neppure i riferimenti degli elementi interni.
func (s *Server) supplierSecurityRoutes(mux *http.ServeMux) {
	if s.sec == nil || s.chg == nil {
		return
	}
	const atTest = "/api/v1/security-tests/{ref}/supplier-work"
	const portal = "/api/v1/supplier-portal/security-work"
	mux.HandleFunc("GET "+atTest, inTenant(s.securityWork))
	mux.HandleFunc("POST "+atTest, inTenant(s.createSecurityWork))
	mux.HandleFunc("POST "+atTest+"/{id}/{decision}", inTenant(s.reviewSecurityWork))
	mux.HandleFunc("GET "+portal, inTenant(s.externalWork))
	mux.HandleFunc("POST "+portal+"/{id}/{decision}", inTenant(s.deliverWork))
	mux.HandleFunc("GET /api/v1/changes/{ref}/external-reports", inTenant(s.approvedReports))
}

type workOption struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}
type workItem struct {
	ID          string     `json:"id"`
	Scope       string     `json:"scope"`
	Materials   string     `json:"materials"`
	ExpiresAt   time.Time  `json:"expires_at"`
	TakenAt     *time.Time `json:"taken_at"`
	SubmittedAt *time.Time `json:"submitted_at"`
	Report      string     `json:"report"`
}
type internalWork struct {
	workItem
	Person     string     `json:"person"`
	Change     string     `json:"change"`
	Test       string     `json:"test"`
	ApprovedAt *time.Time `json:"approved_at"`
	RevokedAt  *time.Time `json:"revoked_at"`
	Approver   string     `json:"approver"`
	Active     bool       `json:"active"`
	OtherID    string     `json:"-"`
}

const activePeopleSQL = `
 select sm.tenant_id, sm.member_id, sm.supplier_id, s.name || ' · ' || m.display_name as person
 from supplier_members sm
 join members m on m.tenant_id=sm.tenant_id and m.id=sm.member_id and m.member_type='supplier'
  and m.status='active' and (m.access_until is null or m.access_until > clock_timestamp())
 join suppliers s on s.tenant_id=sm.tenant_id and s.id=sm.supplier_id and s.archived_at is null`

// Lo stesso vincolo applicativo vale per l'elenco, per il conferimento e per il portale.
const workLinkSQL = `
 select distinct x.tenant_id, x.element_id as test_id, c.id as change_id, c.ref, c.title, x.stage
 from ext_security_test x
 join elements t on t.tenant_id=x.tenant_id and t.id=x.element_id and t.deleted_at is null and not t.is_draft
 join relations r on r.tenant_id=x.tenant_id and r.target_id=any(x.application_ids)
 join elements app on app.tenant_id=x.tenant_id and app.id=r.target_id and app.deleted_at is null
 join relation_types rt on rt.tenant_id=r.tenant_id and rt.id=r.type_id and rt.key='change_concerns'
 join elements c on c.tenant_id=r.tenant_id and c.id=r.source_id and c.deleted_at is null and not c.is_draft
 join element_types ct on ct.tenant_id=c.tenant_id and ct.id=c.type_id and ct.key='change'
 where x.stage <> 'cancelled'`

const activeWork = `w.revoked_at is null and w.approved_at is null and w.expires_at > clock_timestamp()
 and exists (select 1 from (` + activePeopleSQL + `) u where u.tenant_id=w.tenant_id and u.supplier_id=w.supplier_id and u.member_id=w.recipient_id)
 and exists (select 1 from (` + workLinkSQL + `) lk where lk.tenant_id=w.tenant_id and lk.test_id=w.test_id and lk.change_id=w.change_id and lk.stage <> 'concluded')`
const workColumns = `w.id::text, w.scope, w.materials, w.expires_at, w.taken_at, w.submitted_at, coalesce(w.report,'')`

func securityWorkAllowed(ctx context.Context, tx pgx.Tx, p *auth.Principal) error {
	focus, features, err := cveFocus(ctx, tx, p)
	if err != nil {
		return err
	}
	if focus && (!slices.Contains(features, "security_tests") || !slices.Contains(features, "changes")) {
		return engine.ErrNotFound
	}
	return nil
}

func (s *Server) workTest(r *http.Request, tx pgx.Tx, p *auth.Principal) (*sectest.View, error) {
	if err := securityWorkAllowed(r.Context(), tx, p); err != nil {
		return nil, err
	}
	v, err := s.sec.View(r.Context(), tx, actorOf(r, p), r.PathValue("ref"))
	if err != nil {
		return nil, err
	}
	if !v.Can.Findings {
		return nil, engine.ErrForbidden
	}
	return v, nil
}

func (s *Server) workRecords(ctx context.Context, tx pgx.Tx, a engine.Actor, id string, atChange bool) ([]internalWork, error) {
	filter, other := "w.test_id=$1", "w.change_id"
	if atChange {
		filter, other = "w.change_id=$1 and w.approved_at is not null", "w.test_id"
	}
	rows, err := tx.Query(ctx, `select `+workColumns+`, s.name || ' · ' || m.display_name, c.ref,t.ref,w.approved_at,w.revoked_at,coalesce(am.display_name,''), `+activeWork+`, `+other+`::text
 from supplier_security_work w
 join elements c on c.tenant_id=w.tenant_id and c.id=w.change_id and c.deleted_at is null
 join elements t on t.tenant_id=w.tenant_id and t.id=w.test_id and t.deleted_at is null
 join members m on m.tenant_id=w.tenant_id and m.id=w.recipient_id
 join suppliers s on s.tenant_id=w.tenant_id and s.id=w.supplier_id
 left join members am on am.tenant_id=w.tenant_id and am.id=w.approved_by
 where `+filter+` order by w.created_at desc limit 200`, id)
	if err != nil {
		return nil, err
	}
	records, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (internalWork, error) {
		var x internalWork
		err := row.Scan(&x.ID, &x.Scope, &x.Materials, &x.ExpiresAt, &x.TakenAt, &x.SubmittedAt, &x.Report, &x.Person, &x.Change, &x.Test, &x.ApprovedAt, &x.RevokedAt, &x.Approver, &x.Active, &x.OtherID)
		return x, err
	})
	if err != nil {
		return nil, err
	}
	// Più incarichi puntano spesso allo stesso collaudo o cambiamento: la lettura si controlla una volta sola.
	out, readable := []internalWork{}, map[string]bool{}
	for _, rec := range records {
		ok, seen := readable[rec.OtherID]
		if !seen {
			if ok, err = s.eng.CanRead(ctx, tx, a, rec.OtherID); err != nil {
				return nil, err
			}
			readable[rec.OtherID] = ok
		}
		if ok {
			out = append(out, rec)
		}
	}
	return out, nil
}

func (s *Server) securityWork(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	w.Header().Set("Cache-Control", "private, no-store")
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		ctx, a := r.Context(), actorOf(r, p)
		test, err := s.workTest(r, tx, p)
		if err != nil {
			return nil, err
		}
		history, err := s.workRecords(ctx, tx, a, test.ID, false)
		if err != nil {
			return nil, err
		}
		rows, err := tx.Query(ctx, `select member_id::text,person from (`+activePeopleSQL+`) u order by lower(person),member_id`)
		if err != nil {
			return nil, err
		}
		people, err := pgx.CollectRows(rows, pgx.RowToStructByPos[workOption])
		if err != nil {
			return nil, err
		}
		rows, err = tx.Query(ctx, `select change_id::text,ref || ' · ' || title from (`+workLinkSQL+`) lk where test_id=$1 and stage <> 'concluded' order by ref`, test.ID)
		if err != nil {
			return nil, err
		}
		candidates, err := pgx.CollectRows(rows, pgx.RowToStructByPos[workOption])
		if err != nil {
			return nil, err
		}
		choices := []workOption{}
		for _, c := range candidates {
			ok, err := s.eng.CanRead(ctx, tx, a, c.ID)
			if err != nil {
				return nil, err
			}
			if ok {
				choices = append(choices, c)
			}
		}
		return map[string]any{"items": history, "people": people, "changes": choices}, nil
	})
}

func workAudit(ctx context.Context, tx pgx.Tx, r *http.Request, p *auth.Principal, action, id, testID string) error {
	return audit.Append(ctx, tx, audit.Event{Action: "sectest.supplier." + action, EntityType: "security_test", EntityID: testID,
		ActorAccountID: p.AccountID, ActorMemberID: p.MemberID, IP: clientIP(r), Payload: map[string]any{"assignment_id": id}})
}
func validateWorkText(field, text string, max int, required bool) error {
	if required && text == "" {
		return engine.Required(field, "il testo è obbligatorio")
	}
	if utf8.RuneCountInString(text) > max {
		return engine.TooLong(field, max, "testo troppo lungo")
	}
	return nil
}

func (s *Server) createSecurityWork(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		ChangeID  string    `json:"change_id"`
		MemberID  string    `json:"member_id"`
		Scope     string    `json:"scope"`
		Materials string    `json:"materials"`
		ExpiresAt time.Time `json:"expires_at"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (any, error) {
		ctx := r.Context()
		test, err := s.workTest(r, tx, p)
		if err != nil {
			return nil, err
		}
		if test.Stage == sectest.StageConcluded {
			return nil, engine.ErrConflict
		}
		in.Scope, in.Materials = strings.TrimSpace(in.Scope), strings.TrimSpace(in.Materials)
		if err := validateWorkText("scope", in.Scope, 2000, true); err != nil {
			return nil, err
		}
		if err := validateWorkText("materials", in.Materials, 10000, false); err != nil {
			return nil, err
		}
		now := time.Now()
		if !in.ExpiresAt.After(now) || in.ExpiresAt.After(now.Add(366*24*time.Hour)) {
			return nil, engine.InvalidValue("expires_at", "scadenza futura entro 366 giorni")
		}
		if !engine.IsUUID(in.MemberID) || !engine.IsUUID(in.ChangeID) {
			return nil, engine.ErrNotFound
		}
		ch, err := s.eng.Get(ctx, tx, actorOf(r, p), in.ChangeID)
		if err != nil {
			return nil, err
		}
		if ch.TypeKey != change.TypeKey {
			return nil, engine.ErrNotFound
		}
		// Serializza anche il doppio invio della scheda.
		if _, err := tx.Exec(ctx, `select 1 from ext_security_test where element_id=$1 for update`, test.ID); err != nil {
			return nil, err
		}
		var id string
		err = tx.QueryRow(ctx, `insert into supplier_security_work (tenant_id,test_id,change_id,supplier_id,recipient_id,scope,materials,expires_at,created_by)
     select u.tenant_id,lk.test_id,lk.change_id,u.supplier_id,u.member_id,$4,$5,$6,$7
     from (`+activePeopleSQL+`) u join (`+workLinkSQL+`) lk on lk.tenant_id=u.tenant_id
     where u.member_id=$1 and lk.test_id=$2 and lk.change_id=$3 and lk.stage <> 'concluded'
       and not exists(select 1 from supplier_security_work w where w.recipient_id=$1 and w.test_id=$2 and w.change_id=$3
          and w.revoked_at is null and w.approved_at is null and (w.expires_at>now() or w.submitted_at is not null))
     returning id::text`, in.MemberID, test.ID, ch.ID, in.Scope, in.Materials, in.ExpiresAt, p.MemberID).Scan(&id)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, engine.ErrConflict
		}
		if err != nil {
			return nil, err
		}
		return map[string]string{"id": id}, workAudit(ctx, tx, r, p, "assign", id, test.ID)
	})
}

func (s *Server) reviewSecurityWork(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (any, error) {
		ctx := r.Context()
		test, err := s.workTest(r, tx, p)
		if err != nil {
			return nil, err
		}
		id, decision := r.PathValue("id"), r.PathValue("decision")
		if !engine.IsUUID(id) {
			return nil, engine.ErrNotFound
		}
		var changeID string
		err = tx.QueryRow(ctx, `select change_id::text from supplier_security_work where id=$1 and test_id=$2 for update`, id, test.ID).Scan(&changeID)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, engine.ErrNotFound
		}
		if err != nil {
			return nil, err
		}
		if _, err := s.eng.Get(ctx, tx, actorOf(r, p), changeID); err != nil {
			return nil, err
		}
		set, guard := "revoked_at=now(),revoked_by=$3", ""
		switch decision {
		case "approve":
			set = "approved_at=now(),approved_by=$3"
			guard = ` and w.submitted_at is not null and exists(select 1 from (` + workLinkSQL + `) lk where lk.test_id=w.test_id and lk.change_id=w.change_id)`
		case "revoke":
		default:
			return nil, engine.ErrNotFound
		}
		cmd, err := tx.Exec(ctx, `update supplier_security_work w set `+set+` where w.id=$1 and w.test_id=$2 and w.revoked_at is null and w.approved_at is null`+guard, id, test.ID, p.MemberID)
		if err != nil {
			return nil, err
		}
		if cmd.RowsAffected() != 1 {
			return nil, engine.ErrConflict
		}
		return nil, workAudit(ctx, tx, r, p, decision, id, test.ID)
	})
}

func (s *Server) approvedReports(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	w.Header().Set("Cache-Control", "private, no-store")
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		ctx, a := r.Context(), actorOf(r, p)
		if err := securityWorkAllowed(ctx, tx, p); err != nil {
			return nil, err
		}
		el, err := s.eng.Get(ctx, tx, a, r.PathValue("ref"))
		if err != nil {
			return nil, err
		}
		if el.TypeKey != change.TypeKey {
			return nil, engine.ErrNotFound
		}
		if !a.Has(rbac.ElementRead) || (!a.Has(rbac.DevsecopsVuln) && !a.Has(rbac.TenantAdmin)) {
			return map[string]any{"items": []internalWork{}}, nil
		}
		records, err := s.workRecords(ctx, tx, a, el.ID, true)
		return map[string]any{"items": records}, err
	})
}

func (s *Server) externalWork(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	if !s.onlySuppliers(w, r, p) {
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		rows, err := tx.Query(r.Context(), `select `+workColumns+` from supplier_security_work w
   where w.recipient_id=$1 and `+activeWork+` order by w.expires_at,w.created_at`, p.MemberID)
		if err != nil {
			return nil, err
		}
		items, err := pgx.CollectRows(rows, pgx.RowToStructByPos[workItem])
		return map[string]any{"items": items, "now": time.Now().UTC()}, err
	})
}

func (s *Server) deliverWork(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	if !s.onlySuppliers(w, r, p) {
		return
	}
	var in struct {
		Report string `json:"report"`
	}
	decision, id := r.PathValue("decision"), r.PathValue("id")
	if decision == "return" && !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (any, error) {
		ctx := r.Context()
		args := []any{p.MemberID, id}
		var set, guard string
		switch decision {
		case "take":
			set, guard = "taken_at=now()", "w.taken_at is null"
		case "return":
			in.Report = strings.TrimSpace(in.Report)
			if err := validateWorkText("report", in.Report, 30000, true); err != nil {
				return nil, err
			}
			args = append(args, in.Report)
			set, guard = "submitted_at=now(),report=$3", "w.taken_at is not null and w.submitted_at is null"
		default:
			return nil, engine.ErrNotFound
		}
		var testID string
		err := tx.QueryRow(ctx, `update supplier_security_work w set `+set+`
   where w.recipient_id=$1 and w.id=$2 and `+guard+` and `+activeWork+` returning w.test_id::text`, args...).Scan(&testID)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, engine.ErrNotFound
		}
		if err != nil {
			return nil, err
		}
		return nil, workAudit(ctx, tx, r, p, decision, id, testID)
	})
}

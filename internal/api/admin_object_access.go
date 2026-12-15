package api

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/requirements"
	"regia/internal/platform/admin"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
)

// Il motivo è un codice localizzato nella scheda della persona e nella verifica inversa.
type accessDecision struct {
	Allowed bool   `json:"allowed"`
	Reason  string `json:"reason"`
	Detail  string `json:"detail,omitempty"`
}

type fieldAccess struct {
	Key     string         `json:"key"`
	Name    string         `json:"name"`
	Visible bool           `json:"visible"`
	Write   accessDecision `json:"write"`
}

type objectPerson struct {
	Channels   map[string]accessDecision `json:"channels"`
	Fields     []fieldAccess             `json:"fields"`
	ID         string                    `json:"member_id"`
	Name       string                    `json:"name"`
	MemberType string                    `json:"-"`
	Account    string                    `json:"-"`
	Active     bool                      `json:"-"`
	Read       accessDecision            `json:"read"`
	Write      accessDecision            `json:"write"`
	Sign       accessDecision            `json:"sign"`
	Export     accessDecision            `json:"export"`
	Sources    []string                  `json:"sources"`
}

const objectAccessPage = 12

// adminObjectAccess serve sia la scheda della persona (member_id) sia il controllo
// inverso su un elemento. I permessi si ricalcolano ad ogni interrogazione.
func (s *Server) adminObjectAccess(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	ctx := r.Context()
	params := r.URL.Query()
	member := params.Get("member_id")
	filter := strings.TrimSpace(params.Get("q"))
	offset, _ := strconv.Atoi(params.Get("offset"))
	if offset < 0 || offset > 1_000_000 || len(filter) > 250 || (member != "" && !admin.ValidID(member)) {
		writeProblem(w, r, http.StatusBadRequest, "validation", "Filtro non valido.")
		return
	}
	var out struct {
		PageSize int            `json:"page_size"`
		Key      string         `json:"key"`
		Title    string         `json:"title"`
		Items    []objectPerson `json:"items"`
		More     bool           `json:"more"`
	}
	out.PageSize = objectAccessPage
	err := s.db.InTenant(ctx, p.TenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		// Chi amministra deve poter aprire l'oggetto prima di chiederne la diagnosi.
		el, err := s.eng.Get(ctx, tx, actorOf(r, p), r.PathValue("ref"))
		if err != nil {
			return err
		}
		if el.Key == "" {
			return engine.ErrNotFound
		}
		out.Key, out.Title = el.Key, el.Title
		off, err := offModules(ctx, tx)
		if err != nil {
			return err
		}
		scope, err := s.channelScope(ctx, tx, el, off)
		if err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `select id, display_name, member_type, coalesce(account_id::text,''),
			status='active' and account_id is not null and (access_until is null or access_until > now())
			from members where ($1 = '' or id = nullif($1,'')::uuid)
			  and ($2 = '' or strpos(lower(display_name),lower($2)) > 0 or strpos(lower(email),lower($2)) > 0)
			order by lower(display_name),id offset $3 limit $4`, member, filter, offset, objectAccessPage+1)
		if err != nil {
			return err
		}
		out.Items, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (objectPerson, error) {
			var m objectPerson
			err := row.Scan(&m.ID, &m.Name, &m.MemberType, &m.Account, &m.Active)
			return m, err
		})
		if err != nil {
			return err
		}
		if member != "" && len(out.Items) == 0 {
			return engine.ErrNotFound
		}
		if len(out.Items) > objectAccessPage {
			out.Items = out.Items[:objectAccessPage]
			out.More = true
		}
		for i := range out.Items {
			m := &out.Items[i]
			if _, err := tx.Exec(ctx, `select set_config('app.viewer',$1,true),set_config('app.member_id',$1,true)`, m.ID); err != nil {
				return err
			}
			if err := s.objectDecisions(db.WithViewer(ctx, m.ID), tx, p.TenantID, el, m, scope); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		s.engineError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) objectDecisions(ctx context.Context, tx pgx.Tx, tenant string, el *engine.Element, m *objectPerson, scope accessScope) error {
	m.Sources = []string{}
	m.Fields = []fieldAccess{}
	m.Channels = map[string]accessDecision{}
	for k, reason := range scope.reasons {
		m.Channels[k] = accessDecision{Reason: reason}
	}
	m.Write = accessDecision{Reason: "hidden"}
	m.Sign = m.Write
	m.Export = m.Write
	switch el.TypeKey {
	case requirements.RequestType, requirements.ProjectType, requirements.WorkPackageType, requirements.ImpactType:
		if scope.csvOff {
			m.Export.Reason = "disabled"
		}
	default:
		m.Export.Reason = "na"
	}
	switch {
	case !m.Active:
		m.Read.Reason = "inactive"
		return nil
	case m.MemberType == "supplier":
		m.Read.Reason = "supplier"
		return nil
	}
	perms, err := auth.MemberPermissions(ctx, tx, auth.Membership{TenantID: tenant, MemberID: m.ID, MemberType: m.MemberType})
	if err != nil {
		return err
	}
	a := engine.Actor{Person: true, MemberID: m.ID, AccountID: m.Account, Permissions: perms}
	rights, err := s.eng.Rights(ctx, tx, a, el.SpaceID)
	if err != nil {
		return err
	}
	obj, err := s.eng.Get(ctx, tx, a, el.ID)
	if err != nil {
		var byType *engine.TypeReadError
		switch {
		case errors.As(err, &byType):
			m.Read = accessDecision{Reason: "type", Detail: byType.Perm}
		case errors.Is(err, engine.ErrNotFound), errors.Is(err, engine.ErrForbidden):
			m.Read.Reason = "denied"
			if rights.Restricted && !rights.Read {
				m.Read.Reason = "restricted"
			} else if el.Confidential {
				m.Read.Reason = "confidential"
			}
		default:
			return err
		}
		return nil
	}
	m.Read = accessDecision{Allowed: true, Reason: "role"}
	switch {
	case a.Has("*"):
		m.Read.Reason = "admin"
	case rights.Restricted || !a.Has("element.read") && rights.Read:
		m.Read.Reason = "space"
	case !a.Has("element.read") || !engine.CanReadType(a, obj.TypeKey):
		m.Read.Reason = "involved"
	}
	err = s.eng.ManualEditAccess(ctx, tx, a, obj)
	var invalid *engine.ValidationError
	switch {
	case err == nil:
		m.Write = accessDecision{Allowed: true, Reason: "role"}
		switch {
		case a.Has("*"):
			m.Write.Reason = "admin"
		case rights.Restricted || !a.Has("element.write") && rights.Write:
			m.Write.Reason = "space"
		case !a.Has("element.write"):
			m.Write.Reason = "reporter"
		}
	case errors.Is(err, engine.ErrForbidden):
		m.Write.Reason = "denied"
	case errors.As(err, &invalid):
		m.Write.Reason = "locked"
	default:
		return err
	}
	m.Sign.Reason = "none"
	approvals, err := s.approvals.ForElement(ctx, tx, a, obj.ID)
	if err != nil {
		return err
	}
	for _, req := range approvals {
		if req.Status != "pending" {
			continue
		}
		if m.Sign.Reason == "none" {
			m.Sign.Reason = "notYourTurn"
		}
		for _, step := range req.Steps {
			if step.CanDecide {
				m.Sign = accessDecision{Allowed: true, Reason: "assigned", Detail: step.Approver}
				if step.ByAdmin {
					m.Sign.Reason = "override"
				} else if step.OnBehalfOf != nil {
					m.Sign.Reason = "delegation"
					m.Sign.Detail = *step.OnBehalfOf
				}
				break
			}
			if step.NotYou != "" || step.YouSigned {
				m.Sign.Reason = "independent"
			}
		}
		if m.Sign.Allowed {
			break
		}
	}
	if m.Export.Reason == "hidden" {
		_, _, err := s.req.MatrixScope(ctx, tx, a, obj.ID)
		switch {
		case err == nil:
			m.Export = accessDecision{Allowed: true, Reason: "matrix"}
		case errors.Is(err, engine.ErrForbidden), errors.Is(err, engine.ErrNotFound):
			m.Export.Reason = "denied"
		default:
			return err
		}
	}
	if err := s.channelDecisions(ctx, tx, a, obj, m, scope); err != nil {
		return err
	}
	// Solo le fonti pertinenti all’oggetto, al suo spazio e ai permessi di lettura e modifica.
	rows, err := tx.Query(ctx, `
		with mg as (select member_groups($1) as id), sources as (
		  select r.name as role, g.name as grp
		    from role_assignments ra join roles r on r.id = ra.role_id
		    left join groups g on g.id = ra.group_id
		    where (ra.space_id=$2 or ra.space_id is null and not $5)
		    and (ra.member_id=$1 or ra.group_id in (select id from mg))
		    and r.permissions && array['*','element.read','element.write',$4]
		  union
		  select sr.name,g.name from stakeholders sh join stakeholder_roles sr on sr.id = sh.role_id
		    left join groups g on g.id=sh.group_id
		    where sh.element_id=$3 and (sh.member_id=$1 or sh.group_id in (select id from mg))
		  union
		  select g.name,null from element_visibility v join groups g on g.id=v.group_id
		    join elements e on e.confidential_root_id=v.element_id
		    where e.id=$3 and v.group_id in (select id from mg)
		)
		select distinct concat_ws(' → ',grp,role) from sources order by 1`, m.ID, el.SpaceID, el.ID, engine.ReadPermissionOf(el.TypeKey), rights.Restricted && !a.Has("*"))
	if err != nil {
		return err
	}
	m.Sources, err = pgx.CollectRows(rows, pgx.RowTo[string])
	return err
}

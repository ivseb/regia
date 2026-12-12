package api

import (
	"context"
	"net/http"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"regia/internal/engine"
	"regia/internal/modules/grc"
	"regia/internal/platform/audit"
	"regia/internal/platform/auth"
)

// Passaggio di consegne prima della sospensione (verifica di usabilità, G36).
//
// Quando una persona lascia l'azienda l'amministratore la sospende. Prima Regia mostra cosa
// resterebbe senza responsabile: i ruoli sugli elementi aperti (sponsor, PM, titolare del
// rischio...), i controlli di cui è responsabile, i passi di approvazione che aspettano lei, i
// team, gli spazi, le unità organizzative e i team valutatori che guida, le deleghe della
// configurazione e le sostituzioni in cui è il sostituto. Nello stesso passo si passa tutto a
// un'altra persona.
//
//	GET  /api/v1/admin/members/{id}/handover   l'elenco
//	POST /api/v1/admin/members/{id}/handover   {to, kinds, reason}: riassegna (tranne i ruoli)
//
// I ruoli sugli elementi li cambia l'interfaccia con l'editor dei ruoli, una riga per volta
// (PUT /api/v1/elements/{ref}/stakeholders/{role}): valgono le sue regole (PM, richieste
// riservate). I passi di approvazione passano da approval.Service.Reassign, le sostituzioni da
// RevokeDelegation: storia, avvisi e audit restano quelli di sempre.

// Tipi di voce del passaggio di consegne.
const (
	hoRole       = "role"
	hoControl    = "control"
	hoApproval   = "approval"
	hoBody       = "body" // presidente, segretario o membro di un organo di governo (sedute e voti)
	hoTeam       = "team"
	hoSpace      = "space"
	hoUnit       = "unit"
	hoReviewTeam = "review_team"
	hoConfig     = "config"
	hoDelegation = "delegation"
)

// hoKinds: le voci nell'ordine in cui si mostrano.
var hoKinds = []string{hoRole, hoControl, hoApproval, hoBody, hoTeam, hoSpace, hoUnit, hoReviewTeam, hoConfig, hoDelegation}

// HandoverItem è una cosa che resta alla persona.
type HandoverItem struct {
	Kind  string `json:"kind"`
	ID    string `json:"id"`    // elemento, passo, team, spazio, unità, delega...
	Key   string `json:"key"`   // chiave dell'elemento o dello spazio (per i link)
	Title string `json:"title"` // nome da mostrare
	// Ruolo sull'elemento (kind=role): chiave e nome, se è a titolare unico e quanti altri lo hanno.
	Role     string `json:"role,omitempty"`
	RoleName string `json:"role_name,omitempty"`
	Single   bool   `json:"single,omitempty"`
	Others   int    `json:"others,omitempty"`
	// Detail: tipo dell'elemento, passo dell'approvazione, area della delega, chi è sostituito; per gli organi
	// il ruolo (chair, secretary, member, member_nonvoting).
	Detail string `json:"detail,omitempty"`
}

// Handover è l'elenco completo.
type Handover struct {
	Member string         `json:"member"`
	Items  []HandoverItem `json:"items"`
}

func (s *Server) handoverRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/admin/members/{id}/handover", adminSession(s.adminHandover))
	mux.HandleFunc("POST /api/v1/admin/members/{id}/handover", adminSession(s.adminHandoverApply))
}

func (s *Server) adminHandover(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*Handover, error) {
		return loadHandover(r.Context(), tx, r.PathValue("id"))
	})
}

// handoverQueries: una query per tipo; $1 è la persona. Colonne: id, key, title, detail.
var handoverQueries = map[string]string{
	hoControl: `select x.element_id::text, e.ref, e.title, ''
		from ext_control x join elements e on e.tenant_id = x.tenant_id and e.id = x.element_id
		join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id
		where x.owner_id = $1 and e.deleted_at is null order by sp.key, e.number`,
	// Passi in attesa di lei: per nome, o in un insieme di cui è rimasta l'unica.
	hoApproval: `select st.id::text, coalesce(e.ref, ''), coalesce(e.title, nullif(rq.title, ''), rq.subject), st.ordinal::text
		from approval_steps st
		join approval_requests rq on rq.tenant_id = st.tenant_id and rq.id = st.request_id
		left join elements e on e.tenant_id = rq.tenant_id and e.id = rq.element_id
		left join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id
		where st.decision = 'pending' and rq.status = 'pending'
		  and (st.approver_member_id = $1 or (st.approver_pool and not exists (
		    select 1 from approval_step_members sm where sm.tenant_id = st.tenant_id and sm.step_id = st.id and sm.member_id <> $1)
		    and exists (select 1 from approval_step_members sm where sm.tenant_id = st.tenant_id and sm.step_id = st.id and sm.member_id = $1)))
		order by rq.requested_at, st.ordinal`,
	// Presidente, segretario e membri degli organi (non archiviati): Key è il ruolo, Detail dice se il membro vota.
	hoBody: `select b.id::text, x.role, b.name, x.detail from governance_bodies b
		join lateral (
		  select 'chair' as role, '' as detail, 1 as ord where b.chair_id = $1
		  union all select 'secretary', '', 2 where b.secretary_id = $1
		  union all select 'member', case when m.voting then 'voting' else 'nonvoting' end, 3
		    from governance_body_members m where m.tenant_id = b.tenant_id and m.body_id = b.id and m.member_id = $1
		) x on true
		where not b.archived order by lower(b.name), x.ord`,
	hoTeam:       `select id::text, '', name, '' from teams where lead_id = $1 and not archived order by lower(name)`,
	hoSpace:      `select id::text, key, name, kind from spaces where lead_id = $1 and not archived order by lower(name)`,
	hoUnit:       `select id::text, coalesce(code, ''), name, kind from org_units where manager_id = $1 and not archived order by lower(name)`,
	hoReviewTeam: `select id::text, key, name, '' from review_teams where lead_id = $1 and not archived order by lower(name)`,
	hoConfig: `select id::text, key, case when kind = '' then '' else kind end, area
		from config_owners where member_id = $1 order by area, kind, key`,
	// Sostituzioni in corso o future in cui fa da sostituto: chi la nomina resterebbe scoperto.
	hoDelegation: `select d.id::text, '', m.display_name, to_char(d.valid_to, 'YYYY-MM-DD')
		from delegations d join members m on m.tenant_id = d.tenant_id and m.id = d.from_member_id
		where d.to_member_id = $1 and d.valid_to > now() order by d.valid_from`,
}

func loadHandover(ctx context.Context, tx pgx.Tx, memberID string) (*Handover, error) {
	if !engine.IsUUID(memberID) {
		return nil, engine.ErrNotFound
	}
	h := &Handover{Items: []HandoverItem{}}
	if err := tx.QueryRow(ctx, `select display_name from members where id = $1`, memberID).Scan(&h.Member); err != nil {
		if err == pgx.ErrNoRows {
			return nil, engine.ErrNotFound
		}
		return nil, err
	}
	caps, err := engine.RoleCapsOf(ctx, tx)
	if err != nil {
		return nil, err
	}
	// Ruoli sugli elementi aperti (non chiusi, non eliminati, non bozze).
	rows, err := tx.Query(ctx, `select e.id::text, e.ref, e.title, et.name, r.key, r.name,
		(select count(*) from stakeholders x where x.tenant_id = s.tenant_id and x.element_id = s.element_id and x.role_id = s.role_id
		   and x.member_id is distinct from s.member_id)::int
		from stakeholders s
		join elements e on e.tenant_id = s.tenant_id and e.id = s.element_id
		join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id
		join element_types et on et.tenant_id = e.tenant_id and et.id = e.type_id
		join stakeholder_roles r on r.tenant_id = s.tenant_id and r.id = s.role_id
		left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
		where s.member_id = $1 and e.deleted_at is null and not e.is_draft and coalesce(o.category, '') not in ('done', 'cancelled')
		  and not (r.key = 'control_owner' and exists (select 1 from ext_control x where x.element_id = e.id and x.owner_id = $1))
		order by et.name, sp.key, e.number, r.name`, memberID)
	if err != nil {
		return nil, err
	}
	var it HandoverItem
	if _, err := pgx.ForEachRow(rows, []any{&it.ID, &it.Key, &it.Title, &it.Detail, &it.Role, &it.RoleName, &it.Others}, func() error {
		x := it
		x.Kind = hoRole
		x.Single = caps[x.Role].Single
		h.Items = append(h.Items, x)
		return nil
	}); err != nil {
		return nil, err
	}
	for _, k := range hoKinds[1:] {
		rows, err := tx.Query(ctx, handoverQueries[k], memberID)
		if err != nil {
			return nil, err
		}
		var it HandoverItem
		if _, err := pgx.ForEachRow(rows, []any{&it.ID, &it.Key, &it.Title, &it.Detail}, func() error {
			x := it
			x.Kind = k
			h.Items = append(h.Items, x)
			return nil
		}); err != nil {
			return nil, err
		}
	}
	return h, nil
}

// HandoverInput: a chi passa (To) e quali tipi (Kinds; vuoto = tutti tranne i ruoli).
type HandoverInput struct {
	To     string   `json:"to"`
	Kinds  []string `json:"kinds"`
	Reason string   `json:"reason"`
}

// HandoverResult: quante voci per tipo sono passate.
type HandoverResult struct {
	Moved map[string]int `json:"moved"`
}

func (s *Server) adminHandoverApply(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in HandoverInput
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*HandoverResult, error) {
		return s.applyHandover(r.Context(), tx, actorOf(r, p), r.PathValue("id"), in)
	})
}

func (s *Server) applyHandover(ctx context.Context, tx pgx.Tx, actor engine.Actor, from string, in HandoverInput) (*HandoverResult, error) {
	h, err := loadHandover(ctx, tx, from)
	if err != nil {
		return nil, err
	}
	kinds := in.Kinds
	if len(kinds) == 0 {
		kinds = hoKinds[1:]
	}
	for _, k := range kinds {
		if k == hoRole || !slices.Contains(hoKinds, k) {
			return nil, engine.InvalidValue("kinds", "tipo non ammesso: %s (i ruoli si cambiano uno per uno)", k)
		}
	}
	to := strings.ToLower(strings.TrimSpace(in.To))
	needsTo := slices.ContainsFunc(kinds, func(k string) bool { return k != hoDelegation })
	var toName string
	if needsTo {
		if !engine.IsUUID(to) || to == from {
			return nil, engine.InvalidCode("validation.handover.to", "to", "scegli un'altra persona attiva a cui passare le consegne")
		}
		err := tx.QueryRow(ctx, `select display_name from members where id = $1 and status = 'active'
			and member_type not in ('requester', 'service', 'auditor')`, to).Scan(&toName)
		if err == pgx.ErrNoRows {
			return nil, engine.InvalidCode("validation.handover.to", "to", "scegli un'altra persona attiva a cui passare le consegne")
		}
		if err != nil {
			return nil, err
		}
	}
	reason := strings.TrimSpace(in.Reason)
	if reason == "" {
		reason = "Passaggio di consegne da " + h.Member
	}
	if len(reason) > 500 {
		return nil, engine.TooLong("reason", 500, "motivazione troppo lunga")
	}
	res := &HandoverResult{Moved: map[string]int{}}
	exec := func(kind, sql string) error {
		tag, err := tx.Exec(ctx, sql, from, to)
		if err != nil {
			return err
		}
		if n := int(tag.RowsAffected()); n > 0 {
			res.Moved[kind] += n
		}
		return nil
	}
	for _, k := range kinds {
		switch k {
		case hoControl:
			// Dal modulo: responsabile del controllo e ruolo «control_owner» restano allineati.
			for _, it := range h.Items {
				if it.Kind != hoControl {
					continue
				}
				if s.grc == nil {
					err = exec(k, `update ext_control set owner_id = $2 where owner_id = $1`)
					break
				}
				if _, err = s.grc.UpdateControl(ctx, tx, actor, it.ID, grc.ControlUpdate{OwnerID: &to}); err != nil {
					break
				}
				res.Moved[k]++
			}
		case hoBody:
			// Presidente e segretario passano alla persona nuova; il membro passa con lo stesso diritto di voto
			// (se la persona nuova già siede nell'organo il voto resta quello più ampio). Il presidente è sempre
			// membro votante dell'organo.
			if _, err = tx.Exec(ctx, `update governance_bodies set chair_id = $2 where chair_id = $1 and not archived`, from, to); err != nil {
				break
			}
			if _, err = tx.Exec(ctx, `update governance_bodies set secretary_id = $2 where secretary_id = $1 and not archived`, from, to); err != nil {
				break
			}
			if _, err = tx.Exec(ctx, `insert into governance_body_members (tenant_id, body_id, member_id, voting)
				select m.tenant_id, m.body_id, $2::uuid, m.voting from governance_body_members m
				join governance_bodies b on b.tenant_id = m.tenant_id and b.id = m.body_id and not b.archived
				where m.member_id = $1
				on conflict (tenant_id, body_id, member_id) do update set voting = governance_body_members.voting or excluded.voting`, from, to); err != nil {
				break
			}
			if _, err = tx.Exec(ctx, `insert into governance_body_members (tenant_id, body_id, member_id, voting)
				select b.tenant_id, b.id, $1::uuid, true from governance_bodies b where b.chair_id = $1 and not b.archived
				on conflict (tenant_id, body_id, member_id) do update set voting = true`, to); err != nil {
				break
			}
			_, err = tx.Exec(ctx, `delete from governance_body_members m using governance_bodies b
				where b.tenant_id = m.tenant_id and b.id = m.body_id and not b.archived and m.member_id = $1`, from)
			for _, it := range h.Items {
				if it.Kind == hoBody {
					res.Moved[k]++
				}
			}
		case hoTeam:
			err = exec(k, `update teams set lead_id = $2 where lead_id = $1 and not archived`)
		case hoSpace:
			err = exec(k, `update spaces set lead_id = $2 where lead_id = $1 and not archived`)
		case hoUnit:
			err = exec(k, `update org_units set manager_id = $2 where manager_id = $1 and not archived`)
		case hoReviewTeam:
			err = exec(k, `update review_teams set lead_id = $2 where lead_id = $1 and not archived`)
		case hoConfig:
			// Se la persona nuova ha già la stessa delega, quella vecchia si toglie e basta.
			var tag pgconn.CommandTag
			if tag, err = tx.Exec(ctx, `delete from config_owners o where o.member_id = $1 and exists (select 1 from config_owners x
				where x.tenant_id = o.tenant_id and x.member_id = $2 and x.area = o.area and x.kind = o.kind and x.key = o.key)`, from, to); err == nil {
				if n := int(tag.RowsAffected()); n > 0 {
					res.Moved[k] += n
				}
				err = exec(k, `update config_owners set member_id = $2 where member_id = $1`)
			}
		case hoApproval:
			for _, it := range h.Items {
				if it.Kind != hoApproval {
					continue
				}
				if err = s.approvals.Reassign(ctx, tx, actor, it.ID, to, reason); err != nil {
					break
				}
				res.Moved[k]++
			}
		case hoDelegation:
			for _, it := range h.Items {
				if it.Kind != hoDelegation {
					continue
				}
				if err = s.approvals.RevokeDelegation(ctx, tx, actor, "", it.ID); err != nil {
					break
				}
				res.Moved[k]++
			}
		}
		if err != nil {
			return nil, err
		}
	}
	if err := audit.Append(ctx, tx, audit.Event{Action: "member.handover", EntityType: "member", EntityID: from,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP,
		Payload: map[string]any{"to": to, "to_name": toName, "moved": res.Moved, "reason": reason}}); err != nil {
		return nil, err
	}
	return res, nil
}

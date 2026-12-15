package api

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"regia/internal/engine"
	"regia/internal/platform/audit"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
	"regia/internal/platform/rbac"
)

// Il profilo riduce il perimetro di lavoro. L'abilitazione a leggere CVE viene sempre dal ruolo.
func cveFocus(ctx context.Context, tx pgx.Tx, p *auth.Principal) (bool, error) {
	if p.Can(rbac.TenantAdmin) || !p.Can(rbac.VulnRead) || p.MemberID == "" {
		return false, nil
	}
	var enabled bool
	err := tx.QueryRow(ctx, `select exists(select 1 from cve_profiles
   where group_id is null or group_id in (select member_groups($1)))`, p.MemberID).Scan(&enabled)
	return enabled, err
}

// Soltanto i processi opzionali del pannello. I segnali delle pipeline restano disponibili.
func optionalProcess(method, path string) bool {
	rest := strings.TrimPrefix(path, "/api/v1/")
	if rest == "devsecops/releases" && method == "POST" {
		return false
	}
	for _, prefix := range []string{"devsecops/releases", "devsecops/asset-releases", "devsecops/release-plans", "devsecops/changes", "devsecops/release-settings", "devsecops/gate", "devsecops/ops", "changes", "change-models", "change-blackouts", "security-tests", "ai/release-notes", "release-gate"} {
		if rest == prefix || strings.HasPrefix(rest, prefix+"/") {
			return true
		}
	}
	return strings.HasPrefix(rest, "devsecops/elements/") && strings.HasSuffix(rest, "/gate")
}

func (s *Server) processHidden(w http.ResponseWriter, r *http.Request, p *auth.Principal) bool {
	if !optionalProcess(r.Method, r.URL.Path) || p.Can(rbac.TenantAdmin) || !p.Can(rbac.VulnRead) {
		return false
	}
	var excluded bool
	err := s.db.InTenant(r.Context(), p.TenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		var err error
		excluded, err = cveFocus(r.Context(), tx, p)
		return err
	})
	if err != nil {
		s.engineError(w, r, err)
		return true
	}
	if excluded {
		writeProblem(w, r, http.StatusNotFound, "module.disabled", "processo escluso dal profilo CVE")
	}
	return excluded
}

type cveScope struct {
	Scope string `json:"scope"`
	Group string `json:"group_id"`
}
type cveGap struct {
	ID      string     `json:"id"`
	Started time.Time  `json:"started_at"`
	Resumed *time.Time `json:"resumed_at"`
}

func (s *Server) getCVEProfile(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	ctx := r.Context()
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		scope := cveScope{Scope: "off"}
		var open, unowned, services int
		if err := tx.QueryRow(ctx, `select coalesce((select case when group_id is null then 'all' else 'group' end from cve_profiles),'off'),
   coalesce((select group_id::text from cve_profiles),''),
   (select count(*) from vuln_campaigns where status='open'),
   (select count(*) from vuln_campaigns where status='open' and owner_id is null),
   (select count(*) from services)`).Scan(&scope.Scope, &scope.Group, &open, &unowned, &services); err != nil {
			return nil, err
		}
		rows, err := tx.Query(ctx, `select id,started_at,resumed_at from cve_interruptions where checked_at is null order by started_at desc`)
		if err != nil {
			return nil, err
		}
		gaps, err := pgx.CollectRows(rows, pgx.RowToStructByPos[cveGap])
		return map[string]any{"profile": scope, "open": open, "unowned": unowned, "services": services, "gaps": gaps}, err
	})
}

func (s *Server) setCVEProfile(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in cveScope
	if !decodeJSON(w, r, &in) {
		return
	}
	if (in.Scope != "all" && in.Scope != "group" && in.Scope != "off") || (in.Scope == "group") != (in.Group != "") {
		validationProblem(w, r, "scope", "scegli un profilo e indica il gruppo solo per il pilota")
		return
	}
	ctx := r.Context()
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		if in.Scope == "off" {
			if _, err := tx.Exec(ctx, "delete from cve_profiles where tenant_id=app_tenant()"); err != nil {
				return nil, err
			}
		} else {
			res, err := tx.Exec(ctx, `insert into cve_profiles(tenant_id,group_id)
    select app_tenant(),g.id from (values($1::text)) as target(gid) left join groups g on g.id::text=target.gid and g.system_kind is null where target.gid='' or g.id is not null
    on conflict(tenant_id) do update set group_id=excluded.group_id`, in.Group)
			if err != nil {
				return nil, err
			}
			if res.RowsAffected() != 1 {
				return nil, engine.InvalidValue("group_id", "gruppo non disponibile")
			}
		}
		return in, audit.Append(ctx, tx, audit.Event{Action: "tenant.cve_profile", EntityType: "tenant", EntityID: p.TenantID, ActorAccountID: p.AccountID, ActorMemberID: p.MemberID, IP: clientIP(r), Payload: map[string]any{"scope": in.Scope, "group_id": in.Group}})
	})
}
func (s *Server) checkCVEGap(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Evidence string `json:"evidence"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	note := strings.TrimSpace(in.Evidence)
	if len(note) < 5 || len(note) > 500 {
		validationProblem(w, r, "evidence", "indica il riferimento alla verifica")
		return
	}
	ctx := r.Context()
	tenantJSON(s, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (any, error) {
		id := r.PathValue("id")
		res, err := tx.Exec(ctx, `update cve_interruptions set checked_at=now(),evidence=$2 where id::text=$1 and checked_at is null and resumed_at is not null`, id, note)
		if err != nil {
			return nil, err
		}
		if res.RowsAffected() != 1 {
			return nil, engine.InvalidValue("id", "intervallo non disponibile o sospensione in corso")
		}
		return nil, audit.Append(ctx, tx, audit.Event{Action: "tenant.cve_reconciled", EntityType: "cve_interruption", EntityID: id, ActorAccountID: p.AccountID, ActorMemberID: p.MemberID, IP: clientIP(r), Payload: map[string]any{"evidence": note}})
	})
}

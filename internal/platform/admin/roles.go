package admin

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/platform/db"
	"regia/internal/platform/rbac"
	"regia/internal/platform/separation"
	"regia/internal/platform/sqlval"
)

// Ruoli di tenant. Quelli di sistema (key valorizzata) non si modificano né si
// cancellano: si duplicano in un ruolo personalizzato e si cambia la copia. Così un
// aggiornamento del prodotto può ancora contare sul loro significato.

// Holder è un titolare di un ruolo (membro o gruppo) con l'id dell'assegnazione.
type Holder struct {
	AssignmentID string `json:"assignment_id"`
	ID           string `json:"id"`
	Name         string `json:"name"`
	Status       string `json:"status,omitempty"`
}

// Role è un ruolo di tenant con i titolari.
type Role struct {
	ID          string    `json:"id"`
	Key         *string   `json:"key"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	Permissions []string  `json:"permissions"`
	System      bool      `json:"system"`
	Admin       bool      `json:"admin"`
	Members     []Holder  `json:"members"`
	Groups      []Holder  `json:"groups"`
	CreatedAt   time.Time `json:"created_at"`
	// Notices: gli avvisi sul ruolo che l'amministratore non ha ancora visto (role_notices). Oggi uno solo,
	// module_reads_kept: il ruolo è nato nell'organizzazione e alla separazione delle letture ha tenuto rischi,
	// incidenti, fornitori e vulnerabilità; l'amministratore decide che cosa stringere.
	Notices []string `json:"notices"`
}

// ListRoles elenca i ruoli, prima quelli di sistema.
func (s *Service) ListRoles(ctx context.Context, tenantID string) ([]Role, error) {
	out := []Role{}
	err := s.read(ctx, tenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			select r.id, r.key, r.name, r.description, r.permissions, r.created_at,
			  coalesce((select jsonb_agg(jsonb_build_object('assignment_id', ra.id, 'id', m.id, 'name', m.display_name, 'status', m.status) order by lower(m.display_name))
			            from role_assignments ra join members m on m.tenant_id = ra.tenant_id and m.id = ra.member_id
			            where ra.role_id = r.id and ra.space_id is null and ra.element_id is null and ra.unit_id is null and m.status <> 'anonymized'), '[]'),
			  coalesce((select jsonb_agg(jsonb_build_object('assignment_id', ra.id, 'id', g.id, 'name', g.name) order by lower(g.name))
			            from role_assignments ra join groups g on g.tenant_id = ra.tenant_id and g.id = ra.group_id
			            where ra.role_id = r.id and ra.space_id is null and ra.element_id is null and ra.unit_id is null), '[]'),
			  coalesce((select array_agg(n.kind order by n.kind) from role_notices n
			            where n.tenant_id = r.tenant_id and n.role_id = r.id and n.seen_at is null), '{}')
			from roles r
			where r.scopes && array['org', 'unit']
			order by r.key is null, lower(r.name)`)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var r Role
			var members, groups []byte
			if err := rows.Scan(&r.ID, &r.Key, &r.Name, &r.Description, &r.Permissions, &r.CreatedAt, &members, &groups, &r.Notices); err != nil {
				return err
			}
			_ = json.Unmarshal(members, &r.Members)
			_ = json.Unmarshal(groups, &r.Groups)
			r.System = r.Key != nil
			r.Admin = slices.Contains(r.Permissions, rbac.All) || slices.Contains(r.Permissions, rbac.TenantAdmin)
			if r.Permissions == nil {
				r.Permissions = []string{}
			}
			out = append(out, r)
		}
		return rows.Err()
	})
	return out, err
}

// SeenRoleNotice segna come visto un avviso sul ruolo: resta nell'audit chi lo ha visto e quando.
func (s *Service) SeenRoleNotice(ctx context.Context, a Actor, id, kind string) error {
	if !ValidID(id) {
		return ErrNotFound
	}
	return s.tx(ctx, a, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `update role_notices set seen_at = now(), seen_by = $3 where role_id = $1 and kind = $2 and seen_at is null`,
			id, kind, a.MemberID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		return a.audit(ctx, tx, "role.notice_seen", "role", id, map[string]any{"kind": kind})
	})
}

// RoleInput crea o modifica un ruolo personalizzato.
type RoleInput struct {
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Permissions []string `json:"permissions"`
	// CopyOf: ruolo (anche di sistema) da cui nasce la copia, solo per l'audit.
	CopyOf string `json:"copy_of,omitempty"`
}

func (in *RoleInput) clean() error {
	in.Name = cleanName(in.Name, 80)
	in.Description = strings.TrimSpace(in.Description)
	if in.Name == "" {
		return invalid("name", "serve un nome")
	}
	if len([]rune(in.Description)) > 500 {
		return invalid("description", "descrizione troppo lunga (al massimo 500 caratteri)")
	}
	perms := []string{}
	for _, p := range in.Permissions {
		p = strings.TrimSpace(p)
		if p == rbac.All {
			return invalid("permissions", "il permesso * resta del solo ruolo di sistema «Amministratore del tenant»: duplicalo o scegli i permessi")
		}
		if !rbac.Assignable(p) {
			return invalid("permissions", "permesso sconosciuto: "+p)
		}
		if !slices.Contains(perms, p) {
			perms = append(perms, p)
		}
	}
	if len(perms) == 0 {
		return invalid("permissions", "scegli almeno un permesso")
	}
	slices.Sort(perms)
	in.Permissions = perms
	return nil
}

// CreateRole crea un ruolo personalizzato.
func (s *Service) CreateRole(ctx context.Context, a Actor, in RoleInput) (string, error) {
	if err := in.clean(); err != nil {
		return "", err
	}
	if in.CopyOf != "" && !ValidID(in.CopyOf) {
		return "", invalid("copy_of", "ruolo di partenza inesistente")
	}
	id := db.NewID()
	err := s.tx(ctx, a, func(tx pgx.Tx) error {
		if err := a.canGrant(ctx, tx, in.Permissions); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "insert into roles (tenant_id, id, name, description, permissions) values (app_tenant(), $1, $2, $3, $4)",
			id, in.Name, in.Description, in.Permissions); err != nil {
			if isUnique(err) {
				return invalid("name", "esiste già un ruolo con questo nome")
			}
			return err
		}
		payload := map[string]any{"permissions": in.Permissions}
		if in.CopyOf != "" {
			payload["copy_of"] = in.CopyOf
		}
		return a.audit(ctx, tx, "role.create", "role", id, payload)
	})
	return id, err
}

// UpdateRole modifica un ruolo personalizzato.
func (s *Service) UpdateRole(ctx context.Context, a Actor, id string, in RoleInput) error {
	if !ValidID(id) {
		return ErrNotFound
	}
	if err := in.clean(); err != nil {
		return err
	}
	return s.tx(ctx, a, func(tx pgx.Tx) error {
		var key *string
		var before []string
		if err := tx.QueryRow(ctx, "select key, permissions from roles where id = $1 for update", id).Scan(&key, &before); err != nil {
			return notFound(err)
		}
		if key != nil {
			return conflict("role.system", "i ruoli di sistema non si modificano: duplicalo e cambia la copia")
		}
		// Si cambiano solo ruoli che si potrebbero dare, e solo verso permessi che si hanno.
		if err := a.canGrant(ctx, tx, append(append([]string{}, before...), in.Permissions...)); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "update roles set name = $2, description = $3, permissions = $4 where id = $1",
			id, in.Name, in.Description, in.Permissions); err != nil {
			if isUnique(err) {
				return invalid("name", "esiste già un ruolo con questo nome")
			}
			return err
		}
		if err := ensureAdmin(ctx, tx); err != nil {
			return err
		}
		return a.audit(ctx, tx, "role.update", "role", id, map[string]any{"permissions": in.Permissions, "before": before})
	})
}

// DeleteRole cancella un ruolo personalizzato e le sue assegnazioni.
func (s *Service) DeleteRole(ctx context.Context, a Actor, id string) error {
	if !ValidID(id) {
		return ErrNotFound
	}
	return s.tx(ctx, a, func(tx pgx.Tx) error {
		var key *string
		var name string
		var perms []string
		if err := tx.QueryRow(ctx, "select key, name, permissions from roles where id = $1", id).Scan(&key, &name, &perms); err != nil {
			return notFound(err)
		}
		if key != nil {
			return conflict("role.system", "i ruoli di sistema non si cancellano")
		}
		if err := a.canGrant(ctx, tx, perms); err != nil {
			return err
		}
		var holders int
		if err := tx.QueryRow(ctx, "select count(*) from role_assignments where role_id = $1", id).Scan(&holders); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "delete from roles where id = $1", id); err != nil {
			return err
		}
		if err := ensureAdmin(ctx, tx); err != nil {
			return err
		}
		return a.audit(ctx, tx, "role.delete", "role", id, map[string]any{"assignments_removed": holders})
	})
}

// Assign assegna un ruolo (a livello di tenant) a un membro o a un gruppo. Se il ruolo è incompatibile con
// un altro che la persona ha già (separazione dei compiti) l'incarico si crea con un avviso, oppure, se
// l'organizzazione lo chiede, solo con la motivazione d'ufficio in override.
func (s *Service) Assign(ctx context.Context, a Actor, roleID, memberID, groupID, override string) (string, []separation.Warning, error) {
	if !ValidID(roleID) {
		return "", nil, ErrNotFound
	}
	if (memberID == "") == (groupID == "") {
		return "", nil, invalid("member_id", "indica un membro oppure un gruppo")
	}
	if (memberID != "" && !ValidID(memberID)) || (groupID != "" && !ValidID(groupID)) {
		return "", nil, invalid("member_id", "membro o gruppo inesistente")
	}
	id := db.NewID()
	warnings := []separation.Warning{}
	err := s.tx(ctx, a, func(tx pgx.Tx) error {
		var exists bool
		if err := tx.QueryRow(ctx, `select exists (select 1 from role_assignments where role_id = $1 and space_id is null and element_id is null and unit_id is null
			and member_id is not distinct from $2::uuid and group_id is not distinct from $3::uuid)`,
			roleID, sqlval.NullableTrim(memberID), sqlval.NullableTrim(groupID)).Scan(&exists); err != nil {
			return err
		}
		if exists {
			return conflict("role.already_assigned", "il ruolo è già assegnato")
		}
		var perms []string
		if err := tx.QueryRow(ctx, "select permissions from roles where id = $1", roleID).Scan(&perms); err != nil {
			return invalid("role_id", "ruolo inesistente")
		}
		if err := a.canGrant(ctx, tx, perms); err != nil {
			return err
		}
		if memberID != "" {
			var status, typ string
			if err := tx.QueryRow(ctx, "select status, member_type from members where id = $1", memberID).Scan(&status, &typ); err != nil {
				return invalid("member_id", "membro inesistente")
			}
			if status == "anonymized" {
				return invalid("member_id", "membro inesistente")
			}
			if typ == "supplier" {
				return supplierNoRoles()
			}
		}
		payload := map[string]any{"assignment": id, "member": sqlval.NullableTrim(memberID), "group": sqlval.NullableTrim(groupID)}
		var err error
		if warnings, err = checkSeparation(ctx, tx, roleID, memberID, groupID, override, payload); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "insert into role_assignments (tenant_id, id, role_id, member_id, group_id) values (app_tenant(), $1, $2, $3, $4)",
			id, roleID, sqlval.NullableTrim(memberID), sqlval.NullableTrim(groupID)); err != nil {
			if isFK(err) {
				return invalid("role_id", "ruolo, membro o gruppo inesistente")
			}
			return err
		}
		return a.audit(ctx, tx, "role.assign", "role", roleID, payload)
	})
	return id, warnings, err
}

// Unassign toglie un'assegnazione di ruolo (stesse regole delle revoche della revisione, review.go).
func (s *Service) Unassign(ctx context.Context, a Actor, assignmentID string) error {
	if !ValidID(assignmentID) {
		return ErrNotFound
	}
	return s.tx(ctx, a, func(tx pgx.Tx) error {
		err := a.unassign(ctx, tx, assignmentID, nil)
		if errors.Is(err, ErrGone) {
			return ErrNotFound
		}
		return err
	})
}

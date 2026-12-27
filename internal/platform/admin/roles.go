package admin

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/platform/admin/internal/rolesql"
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
	ID          string   `json:"id"`
	Key         *string  `json:"key"`
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Permissions []string `json:"permissions"`
	// Scopes: dove si assegna il ruolo («org», «unit»…).
	Scopes []string `json:"scopes"`
	System bool     `json:"system"`
	Admin  bool     `json:"admin"`
	// Emergency: chi lo ha può chiedere l'accesso d'emergenza con questo ruolo. ExternalOrg: lo può avere una persona
	// esterna sull'organizzazione. ExpiryMaxDays: l'incarico deve scadere entro tanti giorni (nullo: nessun obbligo).
	Emergency     bool      `json:"emergency"`
	ExternalOrg   bool      `json:"external_org"`
	ExpiryMaxDays *int      `json:"expiry_max_days"`
	Members       []Holder  `json:"members"`
	Groups        []Holder  `json:"groups"`
	CreatedAt     time.Time `json:"created_at"`
	// Notices: gli avvisi sul ruolo che l'amministratore non ha ancora visto (role_notices). Oggi uno solo,
	// module_reads_kept: il ruolo è nato nell'organizzazione e alla separazione delle letture ha tenuto rischi,
	// incidenti, fornitori e vulnerabilità; l'amministratore decide che cosa stringere.
	Notices []string `json:"notices"`
	// ScopedCount: gli incarichi dati su un'unità o su un'area di configurazione, che Members e Groups
	// non elencano: senza, un compito d'unità o un gestore d'area sembrerebbe non averlo nessuno.
	ScopedCount int `json:"scoped_count"`
	// MenuAreas: le aree del menu di chi ha il ruolo. MenuAreasProposed: quelle che propone Regia.
	// MenuAreasChosen: l'organizzazione ha scelto le sue; falso = vale la proposta.
	MenuAreas         []string `json:"menu_areas"`
	MenuAreasProposed []string `json:"menu_areas_proposed"`
	MenuAreasChosen   bool     `json:"menu_areas_chosen"`
}

// ListRoles elenca i ruoli, prima quelli di sistema.
func (s *Service) ListRoles(ctx context.Context, tenantID string) ([]Role, error) {
	out := []Role{}
	err := s.read(ctx, tenantID, func(tx pgx.Tx) error {
		rows, err := rolesql.New(tx).ListRoles(ctx)
		if err != nil {
			return err
		}
		for _, row := range rows {
			r := Role{ID: row.ID, Key: row.Key, Name: row.Name, Description: row.Description, Permissions: row.Permissions,
				CreatedAt: row.CreatedAt, Emergency: row.Emergency, ExternalOrg: row.ExternalOrg, ExpiryMaxDays: optionalDays(row.ExpiryMaxDays),
				Scopes: row.Scopes, Notices: row.Notices, ScopedCount: int(row.ScopedCount)}
			_ = json.Unmarshal(row.Members, &r.Members)
			_ = json.Unmarshal(row.Groups, &r.Groups)
			r.System = r.Key != nil
			r.Admin = slices.Contains(r.Permissions, rbac.All) || slices.Contains(r.Permissions, rbac.TenantAdmin)
			if r.Permissions == nil {
				r.Permissions = []string{}
			}
			r.MenuAreasProposed = rbac.RoleMenuAreas(sqlval.Deref(r.Key), r.Permissions, false)
			r.MenuAreas, r.MenuAreasChosen = r.MenuAreasProposed, false
			if row.MenuAreas != nil {
				r.MenuAreas, r.MenuAreasChosen = row.MenuAreas, true
			}
			out = append(out, r)
		}
		return nil
	})
	return out, err
}

// roleNoticePayload è il registro della presa visione di un avviso sul ruolo.
type roleNoticePayload struct {
	Kind string `json:"kind"`
}

// SeenRoleNotice segna come visto un avviso sul ruolo: resta nell'audit chi lo ha visto e quando.
func (s *Service) SeenRoleNotice(ctx context.Context, a Actor, id, kind string) error {
	if !ValidID(id) {
		return ErrNotFound
	}
	return s.tx(ctx, a, func(tx pgx.Tx) error {
		n, err := rolesql.New(tx).SeenRoleNotice(ctx, rolesql.SeenRoleNoticeParams{RoleID: id, Kind: kind, SeenBy: a.MemberID})
		if err != nil {
			return err
		}
		if n == 0 {
			return ErrNotFound
		}
		return a.audit(ctx, tx, "role.notice_seen", "role", id, roleNoticePayload{Kind: kind})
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

// roleCreatedPayload è il registro della creazione di un ruolo personalizzato.
type roleCreatedPayload struct {
	Permissions []string `json:"permissions"`
	CopyOf      string   `json:"copy_of,omitempty"`
}

// roleUpdatedPayload è il registro della modifica di un ruolo: i permessi nuovi e quelli di prima.
type roleUpdatedPayload struct {
	Permissions []string `json:"permissions"`
	Before      []string `json:"before"`
}

// roleDeletedPayload è il registro della cancellazione di un ruolo.
type roleDeletedPayload struct {
	AssignmentsRemoved int64 `json:"assignments_removed"`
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
		if err := rolesql.New(tx).InsertRole(ctx, rolesql.InsertRoleParams{ID: id, Name: in.Name, Description: in.Description, Permissions: in.Permissions}); err != nil {
			if isUnique(err) {
				return invalid("name", "esiste già un ruolo con questo nome")
			}
			return err
		}
		return a.audit(ctx, tx, "role.create", "role", id, roleCreatedPayload{Permissions: in.Permissions, CopyOf: in.CopyOf})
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
		q := rolesql.New(tx)
		cur, err := q.RoleForUpdate(ctx, id)
		if err != nil {
			return notFound(err)
		}
		if cur.Key != nil {
			return conflict("role.system", "i ruoli di sistema non si modificano: duplicalo e cambia la copia")
		}
		// Si cambiano solo ruoli che si potrebbero dare, e solo verso permessi che si hanno.
		if err := a.canGrant(ctx, tx, append(append([]string{}, cur.Permissions...), in.Permissions...)); err != nil {
			return err
		}
		if givesAdmin(in.Permissions) {
			held, err := q.RoleHeldByUnitGroup(ctx, id)
			if err != nil {
				return err
			}
			if held {
				return ErrUnitAdmin
			}
		}
		if err := q.UpdateRole(ctx, rolesql.UpdateRoleParams{ID: id, Name: in.Name, Description: in.Description, Permissions: in.Permissions}); err != nil {
			if isUnique(err) {
				return invalid("name", "esiste già un ruolo con questo nome")
			}
			return err
		}
		if err := ensureAdmin(ctx, tx); err != nil {
			return err
		}
		return a.audit(ctx, tx, "role.update", "role", id, roleUpdatedPayload{Permissions: in.Permissions, Before: cur.Permissions})
	})
}

// DeleteRole cancella un ruolo personalizzato e le sue assegnazioni.
func (s *Service) DeleteRole(ctx context.Context, a Actor, id string) error {
	if !ValidID(id) {
		return ErrNotFound
	}
	return s.tx(ctx, a, func(tx pgx.Tx) error {
		q := rolesql.New(tx)
		cur, err := q.RoleForDelete(ctx, id)
		if err != nil {
			return notFound(err)
		}
		if cur.Key != nil {
			return conflict("role.system", "i ruoli di sistema non si cancellano")
		}
		if err := a.canGrant(ctx, tx, cur.Permissions); err != nil {
			return err
		}
		holders, err := q.CountRoleAssignments(ctx, id)
		if err != nil {
			return err
		}
		if err := q.DeleteRole(ctx, id); err != nil {
			return err
		}
		if err := ensureAdmin(ctx, tx); err != nil {
			return err
		}
		return a.audit(ctx, tx, "role.delete", "role", id, roleDeletedPayload{AssignmentsRemoved: holders})
	})
}

// Assign assegna un ruolo (a livello di tenant) a un membro o a un gruppo, senza scadenza; override è la
// motivazione d'ufficio per passare un blocco della separazione dei compiti.
func (s *Service) Assign(ctx context.Context, a Actor, roleID, memberID, groupID, override string) (string, []separation.Warning, error) {
	return s.AssignUntil(ctx, a, roleID, memberID, groupID, nil, override)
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

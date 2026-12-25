package admin

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/platform/admin/internal/membersql"
	"regia/internal/platform/admin/internal/rolesql"
	"regia/internal/platform/db"
)

// Gruppi: elenchi piatti di membri a cui dare ruoli e ruoli sugli oggetti.
// "Tutti i membri" è di sistema: lo popola l'app e non si modifica.

// GroupUsage dice dove il gruppo è usato: le regole dei processi lo citano per nome,
// il piano dei documenti dice
// quali scrive o firma, gli elementi e le approvazioni in corso lo hanno come titolare o assegnatario.
type GroupUsage struct {
	Processes []string `json:"processes"`
	Documents []string `json:"documents"`
	Elements  int      `json:"elements"`
	Approvals int      `json:"approvals"`
}

func (u GroupUsage) blocking() []string {
	var out []string
	if len(u.Processes) > 0 {
		out = append(out, "processi: "+strings.Join(u.Processes, ", "))
	}
	if len(u.Documents) > 0 {
		out = append(out, "documenti: "+strings.Join(u.Documents, ", "))
	}
	return out
}

// Group è un gruppo con membri, ruoli e utilizzi.
type Group struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	System bool   `json:"system"`
	// IdPManaged: destinazione di una mappatura dell'IdP, appartenenza in sola lettura.
	IdPManaged bool `json:"idp_managed"`
	// Corporate: i gruppi aziendali da cui arrivano le persone.
	Corporate []CorporateSource `json:"corporate"`
	// Unit: l'unità da cui arrivano le persone, se il gruppo le prende dall'organigramma.
	Unit    *GroupUnit `json:"unit"`
	Members []Holder   `json:"members"`
	Roles   []Holder   `json:"roles"`
	// Suggested: ruoli proposti per i gruppi di partenza, finché non li hanno.
	Suggested []SuggestedRole `json:"suggested_roles"`
	Usage     GroupUsage      `json:"usage"`
	Created   time.Time       `json:"created_at"`
}

// CorporateSource è un gruppo aziendale collegato a un gruppo di Regia.
type CorporateSource struct {
	MappingID string `json:"mapping_id"`
	Name      string `json:"name"`
	// Waiting: scritto a mano e mai arrivato dalla rubrica aziendale. Se resta così, il nome può essere sbagliato.
	Waiting bool `json:"waiting"`
}

func scanUsage(procs, docs []byte, u *GroupUsage) {
	_ = json.Unmarshal(procs, &u.Processes)
	_ = json.Unmarshal(docs, &u.Documents)
	if u.Processes == nil {
		u.Processes = []string{}
	}
	if u.Documents == nil {
		u.Documents = []string{}
	}
}

// ListGroups elenca i gruppi con membri, ruoli e utilizzi. Le regole dei processi si cercano nelle versioni
// pubblicate e nelle bozze dei processi non archiviati (azioni con "group": nome).
func (s *Service) ListGroups(ctx context.Context, tenantID string) ([]Group, error) {
	out := []Group{}
	err := s.read(ctx, tenantID, func(tx pgx.Tx) error {
		q := rolesql.New(tx)
		rows, err := q.ListGroups(ctx)
		if err != nil {
			return err
		}
		roles, err := q.OrganizationRoles(ctx)
		if err != nil {
			return err
		}
		for _, r := range rows {
			g := Group{ID: r.ID, Name: r.Name, System: r.System, Created: r.CreatedAt, IdPManaged: r.IdpManaged}
			g.Usage.Elements, g.Usage.Approvals = int(r.Elements), int(r.Approvals)
			_ = json.Unmarshal(r.Members, &g.Members)
			_ = json.Unmarshal(r.Roles, &g.Roles)
			_ = json.Unmarshal(r.Corporate, &g.Corporate)
			if r.UnitID != "" {
				g.Unit = &GroupUnit{ID: r.UnitID, Name: r.UnitName, IncludeSub: r.UnitSub}
			}
			g.Suggested = suggestedRoles(r.Name, g.Roles, roles)
			scanUsage(r.Processes, r.Documents, &g.Usage)
			out = append(out, g)
		}
		return nil
	})
	return out, err
}

func groupUsage(ctx context.Context, tx pgx.Tx, id string) (name string, system bool, u GroupUsage, err error) {
	r, err := rolesql.New(tx).GroupUsage(ctx, id)
	if err != nil {
		return "", false, u, notFound(err)
	}
	u.Elements, u.Approvals = int(r.Elements), int(r.Approvals)
	scanUsage(r.Processes, r.Documents, &u)
	return r.Name, r.System, u, nil
}

// GroupInput crea o modifica un gruppo.
type GroupInput struct {
	Name string `json:"name"`
}

// groupRenamedPayload è il registro della modifica di un gruppo.
type groupRenamedPayload struct {
	Renamed bool `json:"renamed"`
}

// groupDeletedPayload è il registro della cancellazione di un gruppo.
type groupDeletedPayload struct {
	Members int `json:"members"`
}

// groupMemberPayload è il registro dell'aggiunta o della rimozione di un membro da un gruppo.
type groupMemberPayload struct {
	Member string `json:"member"`
}

// CreateGroup crea un gruppo.
func (s *Service) CreateGroup(ctx context.Context, a Actor, in GroupInput) (string, error) {
	in.Name = cleanName(in.Name, 120)
	if in.Name == "" {
		return "", invalid("name", "serve un nome")
	}
	id := db.NewID()
	err := s.tx(ctx, a, func(tx pgx.Tx) error {
		return insertGroup(ctx, tx, a, id, in.Name)
	})
	return id, err
}

func insertGroup(ctx context.Context, tx pgx.Tx, a Actor, id, name string) error {
	if err := rolesql.New(tx).InsertGroup(ctx, rolesql.InsertGroupParams{ID: id, Name: name}); err != nil {
		if isUnique(err) {
			return invalid("name", "esiste già un gruppo con questo nome")
		}
		return err
	}
	return a.audit(ctx, tx, "group.create", "group", id, struct{}{})
}

// UpdateGroup rinomina un gruppo. Un gruppo citato per nome dalle regole dei
// processi non si rinomina: le regole smetterebbero di trovarlo.
func (s *Service) UpdateGroup(ctx context.Context, a Actor, id string, in GroupInput) error {
	if !ValidID(id) {
		return ErrNotFound
	}
	in.Name = cleanName(in.Name, 120)
	return s.tx(ctx, a, func(tx pgx.Tx) error {
		name, system, usage, err := groupUsage(ctx, tx, id)
		if err != nil {
			return err
		}
		if system {
			return conflict("group.system", "il gruppo «Tutti i membri» è di sistema e non si modifica")
		}
		if in.Name == "" || in.Name == name {
			return nil
		}
		if len(usage.Processes) > 0 && !strings.EqualFold(in.Name, name) {
			return conflict("group.in_use", "il gruppo è citato per nome nelle regole dei processi ("+strings.Join(usage.Processes, ", ")+
				"): aggiorna prima le regole, poi rinominalo")
		}
		if err := rolesql.New(tx).RenameGroup(ctx, rolesql.RenameGroupParams{ID: id, Name: in.Name}); err != nil {
			if isUnique(err) {
				return invalid("name", "esiste già un gruppo con questo nome")
			}
			return err
		}
		return a.audit(ctx, tx, "group.update", "group", id, groupRenamedPayload{Renamed: true})
	})
}

// DeleteGroup cancella un gruppo non di sistema e non usato.
func (s *Service) DeleteGroup(ctx context.Context, a Actor, id string) error {
	if !ValidID(id) {
		return ErrNotFound
	}
	return s.tx(ctx, a, func(tx pgx.Tx) error {
		_, system, usage, err := groupUsage(ctx, tx, id)
		if err != nil {
			return err
		}
		if system {
			return conflict("group.system", "il gruppo «Tutti i membri» è di sistema e non si cancella")
		}
		why := usage.blocking()
		if usage.Elements > 0 {
			why = append(why, "ruoli su elementi")
		}
		if usage.Approvals > 0 {
			why = append(why, "approvazioni in corso")
		}
		if len(why) > 0 {
			return conflict("group.in_use", "il gruppo è in uso ("+strings.Join(why, "; ")+"): toglilo prima da lì")
		}
		if err := a.canGrantGroups(ctx, tx, []string{id}); err != nil {
			return err
		}
		q := rolesql.New(tx)
		members, err := q.CountGroupMembers(ctx, id)
		if err != nil {
			return err
		}
		if err := q.DeleteGroup(ctx, id); err != nil {
			return err
		}
		if err := ensureAdmin(ctx, tx); err != nil {
			return err
		}
		return a.audit(ctx, tx, "group.delete", "group", id, groupDeletedPayload{Members: int(members)})
	})
}

// AddGroupMember aggiunge un membro al gruppo.
func (s *Service) AddGroupMember(ctx context.Context, a Actor, groupID, memberID string) error {
	if !ValidID(groupID) || !ValidID(memberID) {
		return ErrNotFound
	}
	return s.tx(ctx, a, func(tx pgx.Tx) error {
		system, err := membersql.New(tx).GroupIsSystem(ctx, groupID)
		if err != nil {
			return notFound(err)
		}
		if system {
			return conflict("group.system", "«Tutti i membri» comprende già ogni membro")
		}
		if err := checkManualGroups(ctx, tx, []string{groupID}); err != nil {
			return err
		}
		if err := a.canGrantGroups(ctx, tx, []string{groupID}); err != nil {
			return err
		}
		q := rolesql.New(tx)
		supplier, err := q.SupplierMemberExists(ctx, memberID)
		if err != nil {
			return err
		}
		if supplier {
			return supplierNoRoles()
		}
		added, err := q.InsertGroupMember(ctx, rolesql.InsertGroupMemberParams{GroupID: groupID, MemberID: memberID})
		if err != nil {
			return err
		}
		if added == 0 {
			exists, _ := q.GroupMemberExists(ctx, rolesql.GroupMemberExistsParams{GroupID: groupID, MemberID: memberID})
			if exists {
				return nil
			}
			return invalid("member_id", "membro inesistente")
		}
		return a.audit(ctx, tx, "group.member_add", "group", groupID, groupMemberPayload{Member: memberID})
	})
}

// RemoveGroupMember toglie un membro dal gruppo.
func (s *Service) RemoveGroupMember(ctx context.Context, a Actor, groupID, memberID string) error {
	if !ValidID(groupID) || !ValidID(memberID) {
		return ErrNotFound
	}
	return s.tx(ctx, a, func(tx pgx.Tx) error {
		q := membersql.New(tx)
		system, err := q.GroupIsSystem(ctx, groupID)
		if err != nil {
			return notFound(err)
		}
		if system {
			return conflict("group.system", "da «Tutti i membri» non si toglie nessuno: si sospende il membro")
		}
		if err := checkManualGroups(ctx, tx, []string{groupID}); err != nil {
			return err
		}
		if err := a.canGrantGroups(ctx, tx, []string{groupID}); err != nil {
			return err
		}
		removed, err := q.DeleteGroupMember(ctx, membersql.DeleteGroupMemberParams{GroupID: groupID, MemberID: memberID})
		if err != nil {
			return err
		}
		if removed == 0 {
			return ErrNotFound
		}
		if err := ensureAdmin(ctx, tx); err != nil {
			return err
		}
		return a.audit(ctx, tx, "group.member_remove", "group", groupID, groupMemberPayload{Member: memberID})
	})
}

// ErrIdPManaged: l'appartenenza a un gruppo governato dall'IdP la decide solo l'IdP.
var ErrIdPManaged = &Error{Status: 409, Code: "group.idp_managed",
	Msg: "il gruppo è governato dall'IdP aziendale: l'appartenenza si cambia nell'IdP, non in Regia"}

// checkManualGroups rifiuta i gruppi la cui appartenenza non si cambia a mano: quelli dell'IdP e quelli di un'unità.
func checkManualGroups(ctx context.Context, tx pgx.Tx, groupIDs []string) error {
	if len(groupIDs) == 0 {
		return nil
	}
	managed, err := membersql.New(tx).AnyGroupIdPManaged(ctx, groupIDs)
	if err != nil {
		return err
	}
	if managed {
		return ErrIdPManaged
	}
	return checkNotUnitManaged(ctx, tx, groupIDs)
}

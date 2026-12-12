package api

import (
	"context"
	"net/http"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/change"
	"regia/internal/modules/projects"
	"regia/internal/modules/requirements"
	"regia/internal/platform/audit"
	"regia/internal/platform/auth"
)

// Editor dei ruoli (verifica di usabilità, N1): nel pannello «Persone e ruoli» di ogni scheda si
// aggiunge, si sostituisce o si toglie una persona o un gruppo per ruolo.
//
// Chi può cambiare un ruolo:
//   - l'amministratore, sempre;
//   - chi ha element.write, tutti i ruoli;
//   - sulla richiesta: il demand manager e il PMO dell'elemento;
//   - sul progetto: chi lo pianifica (PM e PMO); sul programma: chi lo modifica;
//   - lo sponsor lo cambiano demand manager, PMO o l'amministratore, mai lo sponsor stesso.
//
// Le richieste riservate: chi ha un ruolo sulla richiesta la vede, quindi un ruolo non apre la
// richiesta a chi non la vede già. Prima si aggiunge la persona a «Chi la vede».
// Il PM del progetto (e il program manager) passa da projects.SetManager, come lo strumento AI.
//
// Motivazione (rifiniture dopo la quarta ondata): chi toglie qualcuno da un ruolo, o lo sostituisce
// con un altro, scrive perché. La motivazione finisce nella storia (engine.WithRoleReason) e nel
// registro. Non serve per assegnare un ruolo vuoto o aggiungere un titolare accanto agli altri;
// le assegnazioni delle regole del processo non passano da qui.

func (s *Server) stakeholderRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/elements/{ref}/roles", inTenant(s.elementRoles))
	mux.HandleFunc("PUT /api/v1/elements/{ref}/stakeholders/{role}", inTenant(s.setElementStakeholder))
	mux.HandleFunc("DELETE /api/v1/elements/{ref}/stakeholders/{role}", inTenant(s.removeElementStakeholder))
}

// RoleHolder è chi ha un ruolo: una persona o un gruppo.
type RoleHolder struct {
	MemberID *string `json:"member_id"`
	GroupID  *string `json:"group_id"`
	Name     string  `json:"name"`
}

// RoleSlot è un ruolo dell'elemento nell'editor.
type RoleSlot struct {
	Key      string `json:"key"`
	Name     string `json:"name"`
	Required bool   `json:"required"`
	// Single: un titolare solo (sponsor, referente di business, PM, program manager): si cambia.
	Single  bool         `json:"single"`
	CanEdit bool         `json:"can_edit"`
	Holders []RoleHolder `json:"holders"`
	// PersonOnly: il ruolo va a una persona (il PM e il program manager), non a un gruppo.
	PersonOnly bool `json:"person_only"`
}

// RoleChoice è un altro ruolo che si può aggiungere all'elemento.
type RoleChoice struct {
	Key  string `json:"key"`
	Name string `json:"name"`
}

// ElementRoles è il modello dell'editor.
type ElementRoles struct {
	Roles []RoleSlot `json:"roles"`
	// Others: gli altri ruoli dell'organizzazione, per «Aggiungi un altro ruolo».
	Others []RoleChoice `json:"others"`
	// CanEdit: l'attore può cambiare almeno un ruolo.
	CanEdit bool `json:"can_edit"`
	// Confidential: l'elemento è riservato (vale la regola di «Chi la vede»).
	Confidential bool `json:"confidential"`
}

// typeRoles: i ruoli che l'editor propone per tipo, oltre a quelli del processo e ai già assegnati.
var typeRoles = map[string][]string{
	projects.RequestType:       {"sponsor", "business_owner", "requester", "demand_manager", "pmo", "project_manager"},
	projects.TypeProgram:       {projects.RoleProgramManager, "sponsor", "pmo"},
	projects.TypeProject:       {"pmo"},
	projects.TypeWorkPackage:   {"team_lead", projects.RoleSupplierContact, projects.RoleAreaPM},
	"impact":                   {"team_lead", "technical_analyst", "architect"},
	"application":              {"architect", "technical_analyst", change.RoleApplicationOwn},
	change.TypeKey:             {change.RoleChangeManager, change.RoleApplicationOwn, change.RoleOperationsOwn},
	projects.TypeChangeRequest: {"sponsor"},
	projects.TypeProgressClaim: {projects.RoleSupplierContact},
}

// rolePerm: i fatti che decidono chi cambia un ruolo, letti una volta per elemento.
type rolePerm struct {
	typeKey                               string
	admin, write, sponsor, dmPmo, planner bool
	caps                                  map[string]engine.RoleCaps // le capacità dei ruoli (engine.RoleCapsOf)
	appointer                             map[string]bool            // per i ruoli con «chi lo nomina»: l'attore è tra i nominatori
}

func (s *Server) rolePermOf(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element) (rolePerm, error) {
	p := rolePerm{typeKey: el.TypeKey, admin: actor.Has("tenant.admin"), write: actor.Has("element.write")}
	var err error
	if p.sponsor, err = engine.HasRole(ctx, tx, el.ID, actor.MemberID, []string{"sponsor"}); err != nil {
		return p, err
	}
	if p.caps, err = engine.RoleCapsOf(ctx, tx); err != nil {
		return p, err
	}
	// «dmPmo»: chi ha sull'elemento un ruolo che modifica la domanda (di partenza demand manager e PMO).
	if p.dmPmo, err = engine.HasRole(ctx, tx, el.ID, actor.MemberID, rolesWithIn(p.caps, engine.CapEditsDemand)); err != nil {
		return p, err
	}
	if p.appointer, err = appointerFlags(ctx, tx, actor, el, p.caps); err != nil {
		return p, err
	}
	if projects.ManagerRole(el.TypeKey) != "" {
		if p.planner, err = s.proj.CanSetManager(ctx, tx, actor, el); err != nil {
			return p, err
		}
	}
	return p, nil
}

func (p rolePerm) can(role string) bool {
	switch {
	case p.admin:
		return true
	case len(p.caps[role].AppointedBy) > 0:
		// Il ruolo dichiara chi lo nomina: solo loro (l'amministratore passa sempre).
		return p.appointer[role]
	case role == "sponsor":
		return !p.sponsor && (p.write || p.dmPmo)
	case p.write, p.planner:
		return true
	}
	return p.typeKey == projects.RequestType && p.dmPmo
}

// elementRolesOf costruisce il modello dell'editor per l'attore.
func (s *Server) elementRolesOf(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element) (*ElementRoles, error) {
	perm, err := s.rolePermOf(ctx, tx, actor, el)
	if err != nil {
		return nil, err
	}
	keys := []string{}
	required := map[string]bool{}
	add := func(k ...string) {
		for _, x := range k {
			if x != "" && !slices.Contains(keys, x) {
				keys = append(keys, x)
			}
		}
	}
	// Progetto: i ruoli delle impostazioni dei progetti, con gli obbligatori.
	if el.TypeKey == projects.TypeProject {
		rows, err := tx.Query(ctx, `select r.key, pr.required from project_roles pr
			join stakeholder_roles r on r.tenant_id = pr.tenant_id and r.id = pr.role_id order by pr.ordinal, r.key`)
		if err != nil {
			return nil, err
		}
		var k string
		var req bool
		if _, err := pgx.ForEachRow(rows, []any{&k, &req}, func() error {
			add(k)
			required[k] = req
			return nil
		}); err != nil {
			return nil, err
		}
	}
	if el.TypeKey == projects.TypeProgram {
		required[projects.RoleProgramManager] = true
	}
	add(typeRoles[el.TypeKey]...)
	// I ruoli che il processo cita: passaggi, regole che assegnano un ruolo, iter di approvazione.
	if t, err := engine.LoadType(ctx, tx, el.TypeKey); err == nil && t.Workflow != nil {
		for _, tr := range t.Workflow.Transitions {
			add(tr.Roles...)
		}
		for _, r := range t.Workflow.Rules {
			for _, a := range r.Actions {
				if a.Kind == "assign_role" {
					add(a.Role)
				}
			}
		}
	}
	rows, err := tx.Query(ctx, `select distinct r #>> '{}' from approval_policies p, jsonb_path_query(p.rules, 'lax $.**.role') r
		where p.type_id = $1 and p.active and jsonb_typeof(r) = 'string' order by 1`, el.TypeID)
	if err != nil {
		return nil, err
	}
	policyRoles, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, err
	}
	add(policyRoles...)
	declared := len(keys) > 0 // il tipo prevede dei ruoli, al di là di chi ne ha già uno
	holders, err := engine.Stakeholders(ctx, tx, el.ID)
	if err != nil {
		return nil, err
	}
	for _, h := range holders {
		add(h.Role)
	}
	// Nomi dei ruoli; quelli che l'organizzazione non ha si tralasciano.
	rows, err = tx.Query(ctx, `select key, name from stakeholder_roles order by name`)
	if err != nil {
		return nil, err
	}
	all, err := pgx.CollectRows(rows, pgx.RowToStructByPos[RoleChoice])
	if err != nil {
		return nil, err
	}
	names := map[string]string{}
	for _, r := range all {
		names[r.Key] = r.Name
	}
	manager := projects.ManagerRole(el.TypeKey)
	out := &ElementRoles{Roles: []RoleSlot{}, Others: []RoleChoice{}}
	slots := []RoleSlot{}
	for _, k := range keys {
		name, ok := names[k]
		if !ok {
			continue
		}
		slot := RoleSlot{Key: k, Name: name, Required: required[k], Single: perm.caps[k].Single,
			CanEdit: perm.can(k), Holders: []RoleHolder{}, PersonOnly: k == manager}
		for _, h := range holders {
			if h.Role == k {
				slot.Holders = append(slot.Holders, RoleHolder{MemberID: h.MemberID, GroupID: h.GroupID, Name: h.Name})
			}
		}
		slots = append(slots, slot)
	}
	for _, slot := range dedupeRoleNames(slots) {
		out.CanEdit = out.CanEdit || slot.CanEdit
		out.Roles = append(out.Roles, slot)
	}
	// Gli altri ruoli dell'organizzazione solo per un tipo creato dall'organizzazione che non ne prevede nessuno
	// (senza processo che li citi): altrimenti il menu offrirebbe i ruoli dei rischi, degli incidenti e delle
	// deroghe anche su una richiesta o su una story (verifica di usabilità). Non dipende da out.CanEdit: senza
	// ruoli previsti quello resterebbe falso e il menu non si aprirebbe mai. Un nome compare una volta sola.
	if !declared {
		var custom bool
		if err := tx.QueryRow(ctx, `select not is_system from element_types where id = $1`, el.TypeID).Scan(&custom); err != nil {
			return nil, err
		}
		seen := map[string]bool{}
		for _, slot := range out.Roles {
			seen[strings.ToLower(strings.TrimSpace(slot.Name))] = true
		}
		for _, r := range all {
			n := strings.ToLower(strings.TrimSpace(r.Name))
			if custom && perm.can(r.Key) && !seen[n] {
				seen[n] = true
				out.Others = append(out.Others, r)
				out.CanEdit = true
			}
		}
	}
	if err := tx.QueryRow(ctx, `select confidential_root_id is not null from elements where id = $1`, el.ID).Scan(&out.Confidential); err != nil {
		return nil, err
	}
	return out, nil
}

// dedupeRoleNames toglie i doppioni di nome (due moduli che chiamano «Compliance» due ruoli diversi):
// di un nome resta il ruolo che ha già qualcuno (o è obbligatorio), altrimenti il primo dell'elenco (quello del tipo o del
// processo). Due ruoli omonimi entrambi assegnati restano tutti e due: nasconderne uno ne nasconderebbe i titolari.
func dedupeRoleNames(slots []RoleSlot) []RoleSlot {
	byName := map[string][]int{}
	for i, s := range slots {
		n := strings.ToLower(strings.TrimSpace(s.Name))
		byName[n] = append(byName[n], i)
	}
	keep := make([]bool, len(slots))
	for _, idx := range byName {
		held := false
		for _, i := range idx {
			if len(slots[i].Holders) > 0 || slots[i].Required {
				keep[i], held = true, true
			}
		}
		if !held {
			keep[idx[0]] = true
		}
	}
	out := []RoleSlot{}
	for i, s := range slots {
		if keep[i] {
			out = append(out, s)
		}
	}
	return out
}

// confHolderOK: su un elemento riservato il nuovo titolare deve già vedere la richiesta.
func confHolderOK(ctx context.Context, tx pgx.Tx, elementID, memberID, groupID string) error {
	var root *string
	if err := tx.QueryRow(ctx, `select confidential_root_id::text from elements where id = $1`, elementID).Scan(&root); err != nil {
		return err
	}
	if root == nil {
		return nil
	}
	var ok bool
	var err error
	if memberID != "" {
		err = tx.QueryRow(ctx, `select conf_can_see($1::uuid, $2::uuid)`, *root, memberID).Scan(&ok)
	} else {
		err = tx.QueryRow(ctx, `select exists (select 1 from element_visibility where element_id = $1 and group_id::text = $2)
			or exists (select 1 from stakeholders where element_id = $1 and group_id::text = $2)`, *root, groupID).Scan(&ok)
	}
	if err != nil {
		return err
	}
	if !ok {
		return engine.InvalidCode("validation.stakeholder_confidential", "member_id",
			"la richiesta ha l'accesso ristretto e chi hai scelto non la vede: aggiungilo prima in «Chi la vede»")
	}
	return nil
}

func (s *Server) elementRoles(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*ElementRoles, error) {
		actor := actorOf(r, p)
		el, err := s.eng.Get(r.Context(), tx, actor, r.PathValue("ref"))
		if err != nil {
			return nil, err
		}
		return s.elementRolesOf(r.Context(), tx, actor, el)
	})
}

func (s *Server) setElementStakeholder(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		MemberID string `json:"member_id"`
		GroupID  string `json:"group_id"`
		// Replace: sostituisce chi ha il ruolo (per i ruoli a titolare unico vale sempre).
		Replace bool `json:"replace"`
		// Reason: perché si cambia il ruolo; obbligatoria se qualcuno lo perde.
		Reason string `json:"reason"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*ElementRoles, error) {
		ctx, actor, role := r.Context(), actorOf(r, p), r.PathValue("role")
		el, err := s.eng.Get(ctx, tx, actor, r.PathValue("ref"))
		if err != nil {
			return nil, err
		}
		if (in.MemberID == "") == (in.GroupID == "") {
			return nil, engine.InvalidCode("validation.stakeholder_holder", "member_id", "indica una persona o un gruppo")
		}
		if in.GroupID != "" {
			var ok bool
			if err := tx.QueryRow(ctx, `select exists (select 1 from groups where id::text = $1)`, in.GroupID).Scan(&ok); err != nil {
				return nil, err
			}
			if !ok {
				return nil, engine.InvalidCode("validation.group_not_found", "group_id", "gruppo inesistente")
			}
		}
		perm, err := s.rolePermOf(ctx, tx, actor, el)
		if err != nil {
			return nil, err
		}
		if !perm.can(role) {
			return nil, notAppointerOr(perm, role)
		}
		if err := confHolderOK(ctx, tx, el.ID, in.MemberID, in.GroupID); err != nil {
			return nil, err
		}
		manager := role == projects.ManagerRole(el.TypeKey)
		if manager && in.MemberID == "" {
			// Il PM (o il program manager) è una persona.
			return nil, engine.InvalidCode("validation.projects.manager_required", "member_id", "il responsabile è obbligatorio: indica una persona")
		}
		replace := manager || in.Replace || perm.caps[role].Single
		reason := ""
		if replace {
			// Chi perde il ruolo: i titolari che non sono quello nuovo.
			lost, err := roleLosers(ctx, tx, el.ID, role, in.MemberID, in.GroupID)
			if err != nil {
				return nil, err
			}
			if reason, err = roleReasonOf(in.Reason, len(lost) > 0); err != nil {
				return nil, err
			}
		}
		ctx = engine.WithRoleReason(ctx, reason)
		payload := map[string]any{"key": el.Key, "role": role, "member_id": in.MemberID, "group_id": in.GroupID, "replace": replace}
		if reason != "" {
			payload["reason"] = reason
		}
		if manager {
			// Il PM passa dalla stessa funzione dello strumento AI (che scrive projects.manager nel registro);
			// qui si aggiunge la voce dell'editor quando sostituisce qualcuno, con la motivazione.
			if _, err := s.proj.SetManager(ctx, tx, actor, el.ID, in.MemberID, 0); err != nil {
				return nil, err
			}
			if err := s.docRolesChanged(ctx, tx, actor, el); err != nil {
				return nil, err
			}
			if reason == "" {
				return s.elementRolesOf(ctx, tx, actor, el)
			}
		} else if err := engine.SetStakeholder(ctx, tx, actor, el.ID, role, in.MemberID, in.GroupID, replace); err != nil {
			return nil, err
		} else if err := s.docRolesChanged(ctx, tx, actor, el); err != nil {
			return nil, err
		}
		if el.TypeKey == requirements.TypeKey && role == requirements.RoleVerifier {
			if err := requirements.AlignVerifier(ctx, tx, el.ID); err != nil {
				return nil, err
			}
		}
		if err := audit.Append(ctx, tx, audit.Event{Action: "element.stakeholder.set", EntityType: el.TypeKey, EntityID: el.ID,
			ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP, Payload: payload}); err != nil {
			return nil, err
		}
		return s.elementRolesOf(ctx, tx, actor, el)
	})
}

func (s *Server) removeElementStakeholder(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	// La motivazione arriva nel corpo ({"reason": "…"}) o, per i client semplici, nel parametro reason.
	var in struct {
		Reason string `json:"reason"`
	}
	if r.ContentLength > 0 {
		if !decodeJSON(w, r, &in) {
			return
		}
	}
	if in.Reason == "" {
		in.Reason = r.URL.Query().Get("reason")
	}
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*ElementRoles, error) {
		ctx, actor, role := r.Context(), actorOf(r, p), r.PathValue("role")
		member, group := r.URL.Query().Get("member_id"), r.URL.Query().Get("group_id")
		el, err := s.eng.Get(ctx, tx, actor, r.PathValue("ref"))
		if err != nil {
			return nil, err
		}
		perm, err := s.rolePermOf(ctx, tx, actor, el)
		if err != nil {
			return nil, err
		}
		if !perm.can(role) {
			return nil, notAppointerOr(perm, role)
		}
		reason, err := roleReasonOf(in.Reason, true)
		if err != nil {
			return nil, err
		}
		if err := engine.RemoveStakeholder(engine.WithRoleReason(ctx, reason), tx, actor, el.ID, role, member, group); err != nil {
			return nil, err
		}
		if el.TypeKey == requirements.TypeKey && role == requirements.RoleVerifier {
			if err := requirements.AlignVerifier(ctx, tx, el.ID); err != nil {
				return nil, err
			}
		}
		if err := audit.Append(ctx, tx, audit.Event{Action: "element.stakeholder.remove", EntityType: el.TypeKey, EntityID: el.ID,
			ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP,
			Payload: map[string]any{"key": el.Key, "role": role, "member_id": member, "group_id": group, "reason": reason}}); err != nil {
			return nil, err
		}
		return s.elementRolesOf(ctx, tx, actor, el)
	})
}

// maxRoleReason: la motivazione di un cambio di ruolo (come quella dell'annullamento di una seduta).
const maxRoleReason = 2000

// roleReasonOf controlla la motivazione: obbligatoria se qualcuno perde il ruolo.
func roleReasonOf(reason string, needed bool) (string, error) {
	reason = strings.TrimSpace(reason)
	if needed && reason == "" {
		return "", engine.InvalidCode("validation.stakeholder_reason", "reason",
			"scrivi perché cambi o togli il ruolo: la motivazione resta nella storia")
	}
	if len([]rune(reason)) > maxRoleReason {
		return "", engine.TooLong("reason", maxRoleReason, "motivazione troppo lunga")
	}
	return reason, nil
}

// roleLosers elenca chi ha il ruolo e lo perderebbe sostituendolo con la persona o il gruppo indicati.
func roleLosers(ctx context.Context, tx pgx.Tx, elementID, role, memberID, groupID string) ([]string, error) {
	rows, err := tx.Query(ctx, `select coalesce(sh.member_id::text, sh.group_id::text) from stakeholders sh
		join stakeholder_roles r on r.tenant_id = sh.tenant_id and r.id = sh.role_id
		where sh.element_id = $1 and r.key = $2
		  and not (sh.member_id is not null and sh.member_id::text = $3)
		  and not (sh.group_id is not null and sh.group_id::text = $4)`, elementID, role, memberID, groupID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

// docRolesChanged: un ruolo del progetto è cambiato; i documenti del piano nati senza quel ruolo lo ricevono.
func (s *Server) docRolesChanged(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element) error {
	if s.pdoc == nil || el.TypeKey != projects.TypeProject {
		return nil
	}
	return s.pdoc.RolesChanged(ctx, tx, actor, el.ID)
}

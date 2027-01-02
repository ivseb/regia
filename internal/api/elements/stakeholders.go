package elements

import (
	"context"
	"net/http"
	"slices"
	"strings"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
	"regia/internal/engine"
	"regia/internal/modules/change"
	"regia/internal/modules/projects"
	"regia/internal/modules/requirements"
	"regia/internal/modules/testmgmt"
	"regia/internal/platform/audit"
	"regia/internal/platform/auth"
	"regia/internal/platform/modules"
)

func (s *Server) stakeholderRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/elements/{ref}/roles", shared.InTenant(s.elementRoles))
	mux.HandleFunc("PUT /api/v1/elements/{ref}/stakeholders/{role}", shared.InTenant(s.setElementStakeholder))
	mux.HandleFunc("DELETE /api/v1/elements/{ref}/stakeholders/{role}", shared.InTenant(s.removeElementStakeholder))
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
type RoleChoice = engine.StakeholderRoleChoice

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
		if p.planner, err = s.Projects.CanSetManager(ctx, tx, actor, el); err != nil {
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
	keys, required, err := declaredRoleKeys(ctx, tx, el)
	if err != nil {
		return nil, err
	}
	if el.TypeKey == projects.RequestType {
		// La richiesta chiede di indicare chi conosce il lavoro: quel ruolo si deve poter dare anche se il processo non lo cita.
		keys = addRoleKeys(keys, rolesWithIn(perm.caps, engine.CapVerifiesEstimate)...)
	}
	declared := len(keys) > 0 // il tipo prevede dei ruoli, al di là di chi ne ha già uno
	holders, err := engine.Stakeholders(ctx, tx, el.ID)
	if err != nil {
		return nil, err
	}
	for _, h := range holders {
		keys = addRoleKeys(keys, h.Role)
	}
	// Nomi dei ruoli; quelli che l'organizzazione non ha si tralasciano.
	all, err := engine.StakeholderRoleChoices(ctx, tx)
	if err != nil {
		return nil, err
	}
	names := map[string]string{}
	for _, r := range all {
		names[r.Key] = r.Name
	}
	out := &ElementRoles{Roles: []RoleSlot{}, Others: []RoleChoice{}}
	slots := buildRoleSlots(keys, required, names, holders, perm, projects.ManagerRole(el.TypeKey))
	for _, slot := range dedupeRoleNames(slots) {
		out.CanEdit = out.CanEdit || slot.CanEdit
		out.Roles = append(out.Roles, slot)
	}
	if !declared {
		if err = addOtherRoles(ctx, tx, el, perm, all, out); err != nil {
			return nil, err
		}
	}
	if out.Confidential, err = engine.IsConfidential(ctx, tx, el.ID); err != nil {
		return nil, err
	}
	return out, nil
}

// addRoleKeys accoda le chiavi non vuote che non ci sono ancora, mantenendo l'ordine.
func addRoleKeys(keys []string, k ...string) []string {
	for _, x := range k {
		if x != "" && !slices.Contains(keys, x) {
			keys = append(keys, x)
		}
	}
	return keys
}

// declaredRoleKeys elenca i ruoli che il tipo e il suo processo prevedono, con quelli obbligatori.
func declaredRoleKeys(ctx context.Context, tx pgx.Tx, el *engine.Element) ([]string, map[string]bool, error) {
	keys := []string{}
	required := map[string]bool{}
	// Progetto: i ruoli delle impostazioni dei progetti, con gli obbligatori.
	if el.TypeKey == projects.TypeProject {
		projectRoles, err := engine.ProjectRoles(ctx, tx)
		if err != nil {
			return nil, nil, err
		}
		for _, pr := range projectRoles {
			keys = addRoleKeys(keys, pr.Key)
			required[pr.Key] = pr.Required
		}
	}
	if el.TypeKey == projects.TypeProgram {
		required[projects.RoleProgramManager] = true
	}
	keys = addRoleKeys(keys, typeRoles[el.TypeKey]...)
	if el.TypeKey == "application" {
		signers, err := acceptanceSigners(ctx, tx)
		if err != nil {
			return nil, nil, err
		}
		keys = addRoleKeys(keys, signers...)
	}
	// I ruoli che il processo cita: passaggi, regole che assegnano un ruolo, iter di approvazione.
	if t, err := engine.LoadType(ctx, tx, el.TypeKey); err == nil && t.Workflow != nil {
		for _, tr := range t.Workflow.Transitions {
			keys = addRoleKeys(keys, tr.Roles...)
		}
		for _, r := range t.Workflow.Rules {
			for _, a := range r.Actions {
				if a.Kind == "assign_role" {
					keys = addRoleKeys(keys, a.Role)
				}
			}
		}
	}
	policyRoles, err := engine.ApprovalPolicyRoles(ctx, tx, el.TypeID)
	if err != nil {
		return nil, nil, err
	}
	keys = addRoleKeys(keys, policyRoles...)
	return keys, required, nil
}

// acceptanceSigners elenca i ruoli che firmano i test di accettazione, se l'organizzazione usa i test: per un rilascio
// senza progetto la persona si indica sull'applicazione.
func acceptanceSigners(ctx context.Context, tx pgx.Tx) ([]string, error) {
	off, err := modules.Off(ctx, tx)
	if err != nil || off[modules.Testing] {
		return nil, err
	}
	return testmgmt.AcceptanceRoles(ctx, tx)
}

// buildRoleSlots compone una casella per ogni ruolo noto all'organizzazione, con i suoi titolari e ciò che l'attore può fare.
func buildRoleSlots(keys []string, required map[string]bool, names map[string]string, holders []engine.Stakeholder, perm rolePerm, manager string) []RoleSlot {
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
	return slots
}

// addOtherRoles aggiunge gli altri ruoli dell'organizzazione solo per un tipo creato dall'organizzazione che non ne prevede nessuno
// (senza processo che li citi): altrimenti il menu offrirebbe i ruoli dei rischi, degli incidenti e delle
// deroghe anche su una richiesta o su una story. Non dipende da out.CanEdit: senza
// ruoli previsti quello resterebbe falso e il menu non si aprirebbe mai. Un nome compare una volta sola.
func addOtherRoles(ctx context.Context, tx pgx.Tx, el *engine.Element, perm rolePerm, all []RoleChoice, out *ElementRoles) error {
	custom, err := engine.IsCustomType(ctx, tx, el.TypeID)
	if err != nil {
		return err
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
	return nil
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

// elementRoles restituisce i ruoli di coinvolgimento dell'elemento e chi li ricopre.
func (s *Server) elementRoles(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*ElementRoles, error) {
		actor := shared.ActorOf(r, p)
		el, err := s.Engine.Get(r.Context(), tx, actor, r.PathValue("ref"))
		if err != nil {
			return nil, err
		}
		return s.elementRolesOf(r.Context(), tx, actor, el)
	})
}

// setElementStakeholder assegna un ruolo dell'elemento a una persona (`member_id`) o a un gruppo (`group_id`).
// Con `replace=true` sostituisce chi lo ricopre (per i ruoli a titolare unico vale sempre); se qualcuno perde il ruolo serve la motivazione in `reason`. Il responsabile deve essere una persona.
func (s *Server) setElementStakeholder(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in setStakeholderRequest
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*ElementRoles, error) {
		ctx, actor, role := r.Context(), shared.ActorOf(r, p), r.PathValue("role")
		el, err := s.Engine.Get(ctx, tx, actor, r.PathValue("ref"))
		if err != nil {
			return nil, err
		}
		if err = checkStakeholderHolder(ctx, tx, in); err != nil {
			return nil, err
		}
		perm, err := s.rolePermOf(ctx, tx, actor, el)
		if err != nil {
			return nil, err
		}
		if !perm.can(role) {
			return nil, notAppointerOr(perm, role)
		}
		if err := sponsorNotSelf(ctx, tx, actor, el, perm, role, in); err != nil {
			return nil, err
		}
		if err := engine.ConfidentialHolderOK(ctx, tx, el.ID, in.MemberID, in.GroupID); err != nil {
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
			if reason, err = stakeholderLossReason(ctx, tx, el, role, in); err != nil {
				return nil, err
			}
		}
		ctx = engine.WithRoleReason(ctx, reason)
		payload := stakeholderAddAudit{Key: el.Key, Role: role, MemberID: in.MemberID, GroupID: in.GroupID, Replace: replace, Reason: reason}
		if early, err := s.applyStakeholder(ctx, tx, actor, el, role, in, manager, replace, reason); err != nil {
			return nil, err
		} else if early {
			return s.elementRolesOf(ctx, tx, actor, el)
		}
		if el.TypeKey == requirements.TypeKey && role == requirements.RoleVerifier {
			if err := requirements.AlignVerifier(ctx, tx, el.ID); err != nil {
				return nil, err
			}
		}
		if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "element.stakeholder.set", EntityType: el.TypeKey, EntityID: el.ID,
			ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, payload); err != nil {
			return nil, err
		}
		return s.elementRolesOf(ctx, tx, actor, el)
	})
}

// checkStakeholderHolder verifica che si indichi una persona oppure un gruppo esistente, non entrambi.
func checkStakeholderHolder(ctx context.Context, tx pgx.Tx, in setStakeholderRequest) error {
	if (in.MemberID == "") == (in.GroupID == "") {
		return engine.InvalidCode("validation.stakeholder_holder", "member_id", "indica una persona o un gruppo")
	}
	if in.GroupID != "" {
		ok, err := engine.GroupExists(ctx, tx, in.GroupID)
		if err != nil {
			return err
		}
		if !ok {
			return engine.InvalidCode("validation.group_not_found", "group_id", "gruppo inesistente")
		}
	}
	return nil
}

// stakeholderLossReason chiede la motivazione quando la sostituzione toglie il ruolo a qualcuno.
func stakeholderLossReason(ctx context.Context, tx pgx.Tx, el *engine.Element, role string, in setStakeholderRequest) (string, error) {
	// Chi perde il ruolo: i titolari che non sono quello nuovo.
	lost, err := engine.RoleLosers(ctx, tx, el.ID, role, in.MemberID, in.GroupID)
	if err != nil {
		return "", err
	}
	return roleReasonOf(in.Reason, len(lost) > 0)
}

// applyStakeholder assegna il ruolo; early è vero quando il responsabile cambia senza sostituire nessuno e non c'è altro da registrare.
func (s *Server) applyStakeholder(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, role string, in setStakeholderRequest, manager, replace bool, reason string) (early bool, err error) {
	if manager {
		// Il PM passa dalla stessa funzione dello strumento AI (che scrive projects.manager nel registro);
		// qui si aggiunge la voce dell'editor quando sostituisce qualcuno, con la motivazione.
		if _, err := s.Projects.SetManager(ctx, tx, actor, el.ID, in.MemberID, 0); err != nil {
			return false, err
		}
		if err := s.projectRolesChanged(ctx, tx, actor, el); err != nil {
			return false, err
		}
		return reason == "", nil
	}
	if err := engine.SetStakeholder(ctx, tx, actor, el.ID, role, in.MemberID, in.GroupID, replace); err != nil {
		return false, err
	}
	return false, s.projectRolesChanged(ctx, tx, actor, el)
}

// removeElementStakeholder toglie un ruolo dell'elemento alla persona (`member_id`) o al gruppo (`group_id`) indicati.
// La motivazione arriva nel corpo (`reason`) o nel parametro `reason`.
func (s *Server) removeElementStakeholder(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	// La motivazione arriva nel corpo ({"reason": "…"}) o, per i client semplici, nel parametro reason.
	var in removeStakeholderRequest
	if r.ContentLength > 0 {
		if !shared.DecodeJSON(w, r, &in) {
			return
		}
	}
	if in.Reason == "" {
		in.Reason = r.URL.Query().Get("reason")
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*ElementRoles, error) {
		ctx, actor, role := r.Context(), shared.ActorOf(r, p), r.PathValue("role")
		member, group := r.URL.Query().Get("member_id"), r.URL.Query().Get("group_id")
		el, err := s.Engine.Get(ctx, tx, actor, r.PathValue("ref"))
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
		if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "element.stakeholder.remove", EntityType: el.TypeKey, EntityID: el.ID,
			ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP},
			stakeholderRemoveAudit{Key: el.Key, Role: role, MemberID: member, GroupID: group, Reason: reason}); err != nil {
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

// projectRolesChanged: un ruolo del progetto è cambiato; i documenti del piano e le valutazioni nati senza quel ruolo lo ricevono.
func (s *Server) projectRolesChanged(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element) error {
	if el.TypeKey != projects.TypeProject {
		return nil
	}
	if s.Reviews != nil {
		if err := s.Reviews.RolesChanged(ctx, tx, actor, el.ID); err != nil {
			return err
		}
	}
	if s.DocumentPlan == nil {
		return nil
	}
	return s.DocumentPlan.RolesChanged(ctx, tx, actor, el.ID)
}

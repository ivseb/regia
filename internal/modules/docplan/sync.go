package docplan

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/knowledge"
	"regia/internal/modules/projects"
	"regia/internal/platform/audit"
	"regia/internal/platform/i18n"
	"regia/internal/platform/sqlval"
)

func init() {
	i18n.Register(map[string]i18n.Msg{
		"pianodoc.who": {
			It: "Autore: {author}. Lo approva: {approvers}.",
			En: "Author: {author}. Approved by: {approvers}.",
		},
		"pianodoc.who.noApprover": {
			It: "Autore: {author}. Non ha approvatori: lo completa l'autore.",
			En: "Author: {author}. It has no approvers: the author completes it.",
		},
		"pianodoc.nobody": {It: "nessuno indicato", En: "nobody set"},
	})
}

// SyncResult dice cosa ha cambiato il ricalcolo del piano di un progetto.
type SyncResult struct {
	Created     int  `json:"created"`
	Cancelled   int  `json:"cancelled"`
	Reactivated int  `json:"reactivated"`
	NoSpace     bool `json:"no_space"`
}

type existing struct {
	id, status, pageID string
	noLonger           bool
	phaseID            *string
}

// Sync allinea i documenti del progetto al piano: per ogni riga la cui condizione è vera nasce il deliverable con la
// sua pagina; per ogni riga la cui condizione è falsa il deliverable non ancora approvato diventa «non più richiesto»
// (annullato con nota: la pagina resta dov'è, niente si cancella). Un documento già approvato resta richiesto.
func (s *Service) Sync(ctx context.Context, tx pgx.Tx, actor engine.Actor, proj *engine.Element) (*SyncResult, error) {
	res := &SyncResult{}
	rows, err := s.loadRows(ctx, tx, false)
	if err != nil {
		return nil, err
	}
	cur, err := s.existingDocs(ctx, tx, proj.ID)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 && len(cur) == 0 {
		return res, nil
	}
	act := sysActor(actor)
	var facts engine.Facts
	byKey := map[string]Row{}
	for _, r := range rows {
		byKey[r.Key] = r
	}
	space := ""
	for _, r := range rows {
		required := true
		if r.Condition != "" {
			cond, err := engine.ParseCondition(r.Condition)
			if err != nil {
				continue // una condizione rotta non toglie né aggiunge documenti
			}
			if facts == nil {
				if facts, err = s.eng.ElementFacts(ctx, tx, proj); err != nil {
					return nil, err
				}
			}
			required = cond.Eval(facts)
		}
		d, has := cur[r.Key]
		switch {
		case required && !has:
			if space == "" {
				if space, err = s.spaceKey(ctx, tx); err != nil {
					return nil, err
				}
			}
			if space == "" {
				res.NoSpace = true
				continue
			}
			if facts == nil {
				if facts, err = s.eng.ElementFacts(ctx, tx, proj); err != nil {
					return nil, err
				}
			}
			if err := s.createDoc(ctx, tx, act, proj, r, facts, space); err != nil {
				return nil, err
			}
			res.Created++
		case required && has && d.status == "cancelled" && d.noLonger:
			if err := s.reactivate(ctx, tx, act, proj, r, d); err != nil {
				return nil, err
			}
			res.Reactivated++
		case required && has && d.status != "cancelled":
			// Un documento nato quando il progetto non aveva ancora i ruoli riceve autore e approvatori appena ci sono.
			if d.status != "accepted" {
				if err := s.fillRoles(ctx, tx, act, proj, r, d); err != nil {
					return nil, err
				}
			}
			// Una fase aggiunta dopo: il documento prende la sua fase.
			if _, err := tx.Exec(ctx, `update ext_deliverable set plan_phase_id = (select id from plan_phases where project_id = $2 and lower(name) = lower($3) limit 1)
				where element_id = $1 and (plan_phase_id is null or plan_phase_id is distinct from (select id from plan_phases where project_id = $2 and lower(name) = lower($3) limit 1))`,
				d.id, proj.ID, r.Phase); err != nil {
				return nil, err
			}
		}
	}
	// Righe cadute (condizione falsa, riga archiviata o tolta): il non approvato non è più richiesto.
	for key, d := range cur {
		if d.status == "cancelled" || d.status == "accepted" {
			continue
		}
		r, ok := byKey[key]
		still := false
		if ok {
			still = true
			if r.Condition != "" {
				if cond, err := engine.ParseCondition(r.Condition); err == nil {
					if facts == nil {
						if facts, err = s.eng.ElementFacts(ctx, tx, proj); err != nil {
							return nil, err
						}
					}
					still = cond.Eval(facts)
				}
			}
		}
		if still {
			continue
		}
		if err := s.setStatus(ctx, tx, act, d.id, "cancelled", "non più richiesto dal piano documentale", true); err != nil {
			return nil, err
		}
		if err := engine.AddActivity(ctx, tx, proj.ID, act.MemberID, "pianodoc", "not_required", map[string]any{"row": key, "deliverable": d.id}, nil); err != nil {
			return nil, err
		}
		res.Cancelled++
	}
	return res, nil
}

func (s *Service) existingDocs(ctx context.Context, tx pgx.Tx, projectID string) (map[string]existing, error) {
	rows, err := tx.Query(ctx, `select d.plan_row_key, d.element_id::text, d.status, coalesce(d.kb_page_id::text, ''), d.no_longer_required, d.plan_phase_id::text
		from ext_deliverable d join elements e on e.tenant_id = d.tenant_id and e.id = d.element_id and e.deleted_at is null
		where d.internal and d.project_id = $1`, projectID)
	if err != nil {
		return nil, err
	}
	out := map[string]existing{}
	var key string
	var x existing
	if _, err := pgx.ForEachRow(rows, []any{&key, &x.id, &x.status, &x.pageID, &x.noLonger, &x.phaseID}, func() error { out[key] = x; return nil }); err != nil {
		return nil, err
	}
	return out, nil
}

// spaceKey: lo spazio delle pagine del piano (impostazione, altrimenti il primo di documentazione). Vuoto = nessuno.
func (s *Service) spaceKey(ctx context.Context, tx pgx.Tx) (string, error) {
	st, err := s.loadSettings(ctx, tx)
	if err != nil {
		return "", err
	}
	if st.SpaceKey != "" {
		if ok, err := s.kb.SpaceExists(ctx, tx, st.SpaceKey); err != nil || ok {
			return st.SpaceKey, err
		}
	}
	return s.kb.FirstSpaceKey(ctx, tx)
}

type holders struct {
	members []string
	groups  []string
}

func (h holders) empty() bool { return len(h.members) == 0 && len(h.groups) == 0 }

// roleHolders: chi ha il ruolo sul progetto (solo persone attive).
func roleHolders(ctx context.Context, tx pgx.Tx, projectID, role string) (holders, error) {
	var h holders
	if role == "" {
		return h, nil
	}
	// Più ruoli separati da virgola sono un ripiego: vale il primo che sul progetto ha almeno un titolare
	// («pmo_progetto,project_manager»: chi coordina, e se nessuno è nominato il project manager).
	if parts := splitRoles(role); len(parts) > 1 {
		for _, r := range parts {
			got, err := roleHolders(ctx, tx, projectID, r)
			if err != nil || !got.empty() {
				return got, err
			}
		}
		return h, nil
	}
	rows, err := tx.Query(ctx, `select coalesce(sh.member_id::text, ''), coalesce(sh.group_id::text, '') from stakeholders sh
		join stakeholder_roles r on r.tenant_id = sh.tenant_id and r.id = sh.role_id and r.key = $2
		left join members m on m.tenant_id = sh.tenant_id and m.id = sh.member_id
		where sh.element_id = $1 and (sh.group_id is not null or m.status = 'active') order by coalesce(m.display_name, ''), sh.member_id`, projectID, role)
	if err != nil {
		return h, err
	}
	defer rows.Close()
	for rows.Next() {
		var m, g string
		if err := rows.Scan(&m, &g); err != nil {
			return h, err
		}
		if m != "" {
			h.members = append(h.members, m)
		}
		if g != "" {
			h.groups = append(h.groups, g)
		}
	}
	return h, rows.Err()
}

// splitRoles separa l'elenco di ruoli di ripiego di una riga del piano («a,b»), senza voci vuote.
func splitRoles(role string) []string {
	var out []string
	for _, r := range strings.Split(role, ",") {
		if r = strings.TrimSpace(r); r != "" {
			out = append(out, r)
		}
	}
	return out
}

func groupID(ctx context.Context, tx pgx.Tx, name string) (string, error) {
	if name == "" {
		return "", nil
	}
	var id string
	err := tx.QueryRow(ctx, `select id::text from groups where name = $1`, name).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	return id, err
}

func addUnique(list []string, v string) []string {
	if v == "" {
		return list
	}
	for _, x := range list {
		if x == v {
			return list
		}
	}
	return append(list, v)
}

var fieldKeyRe = regexp.MustCompile(`^[a-z0-9_]+$`)

// createDoc fa nascere il documento: pagina dal modello, controllata se c'è un approvatore, e il deliverable interno.
func (s *Service) createDoc(ctx context.Context, tx pgx.Tx, act engine.Actor, proj *engine.Element, r Row, facts engine.Facts, space string) error {
	var phaseID *string
	if r.Phase != "" {
		if err := tx.QueryRow(ctx, `select id::text from plan_phases where project_id = $1 and lower(name) = lower($2) order by ordinal limit 1`, proj.ID, r.Phase).Scan(&phaseID); err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
	}
	author, approvers, reviewers, err := docRoles(ctx, tx, proj.ID, r)
	if err != nil {
		return err
	}
	vars := map[string]string{"progetto.titolo": proj.Title, "progetto.chiave": proj.Key}
	for k, v := range facts {
		if !fieldKeyRe.MatchString(k) || len(v) == 0 {
			continue
		}
		parts := make([]string, 0, len(v))
		for _, x := range v {
			parts = append(parts, fmt.Sprint(x))
		}
		vars["progetto."+k] = strings.Join(parts, ", ")
	}
	if err := s.requestVars(ctx, tx, proj.ID, vars); err != nil {
		return err
	}
	pv, err := s.kb.CreatePlanPage(ctx, tx, act, knowledgeInput(space, fmt.Sprintf("%s · %s: %s", proj.Key, proj.Title, r.Name), r.Template, vars, proj.ID))
	if err != nil {
		return err
	}
	pageID := pv.Page.ID
	hasApprover := !approvers.empty()
	switch {
	case hasApprover:
		if err := s.kb.ControlWith(ctx, tx, act, pageID); err != nil {
			return err
		}
		if err := setDocStakeholders(ctx, tx, act, pageID, reviewers, approvers); err != nil {
			return err
		}
	case pv.Page.Controlled:
		if err := s.kb.RelaxControl(ctx, tx, act, pageID); err != nil {
			return err
		}
	}
	var authorMember, authorGroup *string
	if len(author.members) > 0 {
		authorMember = &author.members[0]
		if _, err := tx.Exec(ctx, `update elements set assignee_id = $2 where id = $1`, pageID, author.members[0]); err != nil {
			return err
		}
	}
	if len(author.groups) > 0 {
		authorGroup = &author.groups[0]
	}
	d, err := s.eng.Create(ctx, tx, act, engine.CreateInput{SpaceKey: projects.SpaceKey, TypeKey: projects.TypeDeliverable, Title: r.Name,
		ParentID: proj.ID, DeferStart: true})
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `insert into ext_deliverable (tenant_id, element_id, project_id, internal, kb_page_id, plan_row_key, plan_phase_id, author_member_id, author_group_id)
		values (app_tenant(), $1, $2, true, $3, $4, $5, $6, $7)`, d.ID, proj.ID, pageID, r.Key, phaseID, authorMember, authorGroup); err != nil {
		return err
	}
	if _, err := s.eng.StartProcess(ctx, tx, act, d); err != nil {
		return err
	}
	if err := engine.AddActivity(ctx, tx, proj.ID, act.MemberID, "pianodoc", "required", map[string]any{"document": r.Name, "deliverable": d.Key, "page": pv.Page.Key}, nil); err != nil {
		return err
	}
	return audit.Append(ctx, tx, audit.Event{Action: "pianodoc.required", EntityType: projects.TypeDeliverable, EntityID: d.ID,
		ActorAccountID: act.AccountID, ActorMemberID: act.MemberID, IP: act.IP,
		Payload: map[string]any{"project": proj.Key, "row": r.Key, "page": pv.Page.Key, "approver": hasApprover}})
}

// reactivate: la condizione è tornata vera per un documento «non più richiesto»: torna richiesto, con la stessa pagina.
func (s *Service) reactivate(ctx context.Context, tx pgx.Tx, act engine.Actor, proj *engine.Element, r Row, d existing) error {
	status := "pending"
	if d.pageID != "" {
		var cat string
		var approved *int
		if err := tx.QueryRow(ctx, `select coalesce(o.category, ''), k.approved_version from kb_pages k
			join elements e on e.tenant_id = k.tenant_id and e.id = k.element_id left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
			where k.element_id = $1`, d.pageID).Scan(&cat, &approved); err == nil {
			status = statusFor(cat, approved != nil)
		}
	}
	if err := s.setStatus(ctx, tx, act, d.id, status, "", false); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `update ext_deliverable set no_longer_required = false where element_id = $1`, d.id); err != nil {
		return err
	}
	return engine.AddActivity(ctx, tx, proj.ID, act.MemberID, "pianodoc", "required_again", map[string]any{"document": r.Name, "deliverable": d.id}, nil)
}

// statusFor: lo stato del deliverable che segue la pagina. Una versione approvata in vigore vale approvata anche
// mentre si scrive la successiva.
func statusFor(category string, approvedInForce bool) string {
	switch {
	case approvedInForce || category == "done":
		return "accepted"
	case category == "in_progress":
		return "delivered"
	default:
		return "pending"
	}
}

var stateNames = map[string]string{"pending": "Da consegnare", "delivered": "Consegnato", "accepted": "Accettato", "cancelled": "Annullato"}

// setStatus porta il deliverable interno nello stato (e nella fase del suo processo).
func (s *Service) setStatus(ctx context.Context, tx pgx.Tx, act engine.Actor, id, status, note string, noLonger bool) error {
	if _, err := tx.Exec(ctx, `update ext_deliverable set status = $2,
			delivered_by = case when $2 = 'delivered' then $3::uuid else delivered_by end,
			delivered_at = case when $2 = 'delivered' then now() else delivered_at end,
			decided_by = case when $2 = 'accepted' then $3::uuid when $2 in ('pending', 'delivered') then null else decided_by end,
			decided_at = case when $2 = 'accepted' then now() when $2 in ('pending', 'delivered') then null else decided_at end,
			decision_note = case when $4 <> '' then $4 else decision_note end,
			no_longer_required = case when $2 = 'cancelled' then $5 else no_longer_required end
		where element_id = $1`, id, status, sqlval.Nullable(act.MemberID), note, noLonger); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `update elements e set state_id = o.id, resolved_at = case when o.category in ('done', 'cancelled') then coalesce(e.resolved_at, now()) else null end
		from element_types t join options o on o.tenant_id = t.tenant_id and o.option_set_id = t.state_set_id and o.name = $3
		where e.id = $1 and t.tenant_id = e.tenant_id and t.key = $2`, id, projects.TypeDeliverable, stateNames[status])
	return err
}

// onTransition: la pagina di un documento del piano cambia fase, e il deliverable la segue.
func (s *Service) onTransition(ctx context.Context, tx pgx.Tx, ev engine.TransitionEvent) error {
	if ev.Element.TypeKey != "page" {
		return nil
	}
	var id, status string
	var approved *int
	err := tx.QueryRow(ctx, `select d.element_id::text, d.status, k.approved_version from ext_deliverable d
		join kb_pages k on k.tenant_id = d.tenant_id and k.element_id = d.kb_page_id
		where d.internal and d.kb_page_id = $1 and d.status <> 'cancelled'`, ev.Element.ID).Scan(&id, &status, &approved)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	want := statusFor(ev.Element.StateCategory, approved != nil)
	if want == status {
		return nil
	}
	return s.setStatus(ctx, tx, sysActor(ev.Actor), id, want, "", false)
}

func knowledgeInput(space, title, template string, vars map[string]string, linkTo string) knowledge.PlanPageInput {
	return knowledge.PlanPageInput{Space: space, Title: title, Template: template, Vars: vars, LinkTo: linkTo, Note: "Documento richiesto dal piano documentale"}
}

// docRoles: autore, approvatori e revisori di una riga del piano sul progetto. Senza un revisore indicato, i revisori
// sono gli approvatori (la politica dei documenti decide se servono due passi).
func docRoles(ctx context.Context, tx pgx.Tx, projectID string, r Row) (author, approvers, reviewers holders, err error) {
	if author, err = roleHolders(ctx, tx, projectID, r.AuthorRole); err != nil {
		return
	}
	var g string
	if g, err = groupID(ctx, tx, r.AuthorGroup); err != nil {
		return
	}
	author.groups = addUnique(author.groups, g)
	if approvers, err = roleHolders(ctx, tx, projectID, r.ApproverRole); err != nil {
		return
	}
	if g, err = groupID(ctx, tx, r.ApproverGroup); err != nil {
		return
	}
	approvers.groups = addUnique(approvers.groups, g)
	reviewers = approvers
	if r.ReviewerRole != "" {
		var rv holders
		if rv, err = roleHolders(ctx, tx, projectID, r.ReviewerRole); err != nil {
			return
		}
		if !rv.empty() {
			reviewers = rv
		}
	}
	return
}

func setDocStakeholders(ctx context.Context, tx pgx.Tx, act engine.Actor, pageID string, reviewers, approvers holders) error {
	for role, h := range map[string]holders{"doc_reviewer": reviewers, "doc_approver": approvers} {
		for _, m := range h.members {
			if err := engine.SetStakeholder(ctx, tx, act, pageID, role, m, "", false); err != nil {
				return err
			}
		}
		for _, g := range h.groups {
			if err := engine.SetStakeholder(ctx, tx, act, pageID, role, "", g, false); err != nil {
				return err
			}
		}
	}
	return nil
}

// fillRoles: il documento è nato quando il progetto non aveva ancora chi lo scrive o chi lo approva (per esempio un
// progetto senza PM). Appena il ruolo c'è, il documento lo riceve: l'autore se manca, e gli approvatori se la pagina
// non ne ha ancora nessuno (quindi non è mai andata in revisione). Chi è già indicato non si tocca.
func (s *Service) fillRoles(ctx context.Context, tx pgx.Tx, act engine.Actor, proj *engine.Element, r Row, d existing) error {
	if d.pageID == "" {
		return nil
	}
	author, approvers, reviewers, err := docRoles(ctx, tx, proj.ID, r)
	if err != nil {
		return err
	}
	var noAuthor bool
	if err := tx.QueryRow(ctx, `select author_member_id is null and author_group_id is null from ext_deliverable where element_id = $1`, d.id).Scan(&noAuthor); err != nil {
		return err
	}
	if noAuthor && !author.empty() {
		var m, g *string
		if len(author.members) > 0 {
			m = &author.members[0]
			if _, err := tx.Exec(ctx, `update elements set assignee_id = $2 where id = $1 and assignee_id is null`, d.pageID, author.members[0]); err != nil {
				return err
			}
		}
		if len(author.groups) > 0 {
			g = &author.groups[0]
		}
		if _, err := tx.Exec(ctx, `update ext_deliverable set author_member_id = $2, author_group_id = $3 where element_id = $1`, d.id, m, g); err != nil {
			return err
		}
	}
	if approvers.empty() {
		return nil
	}
	var hasApprover bool
	if err := tx.QueryRow(ctx, `select exists (select 1 from stakeholders sh
		join stakeholder_roles r on r.tenant_id = sh.tenant_id and r.id = sh.role_id and r.key = 'doc_approver'
		where sh.element_id = $1)`, d.pageID).Scan(&hasApprover); err != nil {
		return err
	}
	if hasApprover {
		return nil
	}
	if err := s.kb.ControlWith(ctx, tx, act, d.pageID); err != nil {
		return err
	}
	return setDocStakeholders(ctx, tx, act, d.pageID, reviewers, approvers)
}

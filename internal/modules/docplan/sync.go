package docplan

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/docplan/internal/docplansql"
	"regia/internal/modules/knowledge"
	"regia/internal/modules/projects"
	"regia/internal/platform/audit"
	"regia/internal/platform/i18n"
	"regia/internal/platform/sqlval"
)

func init() {
	i18n.Register(map[string]i18n.Msg{
		"docplan.who": {
			It: "Autore: {author}. Lo approva: {approvers}.",
			En: "Author: {author}. Approved by: {approvers}.",
		},
		"docplan.who.noApprover": {
			It: "Autore: {author}. Non ha approvatori: lo completa l'autore.",
			En: "Author: {author}. It has no approvers: the author completes it.",
		},
		"docplan.nobody": {It: "nessuno indicato", En: "nobody set"},
	})
}

// notRequiredActivity, requiredActivity e requiredAgainActivity sono i dati mostrati sul progetto quando un documento
// diventa non più richiesto, richiesto o richiesto di nuovo; requiredAudit è quello registrato alla nascita del documento.
type notRequiredActivity struct {
	Row         string `json:"row"`
	Deliverable string `json:"deliverable"`
}

type requiredActivity struct {
	Document    string `json:"document"`
	Deliverable string `json:"deliverable"`
	Page        string `json:"page"`
}

type requiredAgainActivity struct {
	Document    string `json:"document"`
	Deliverable string `json:"deliverable"`
}

type requiredAudit struct {
	Project  string `json:"project"`
	Row      string `json:"row"`
	Page     string `json:"page"`
	Approver bool   `json:"approver"`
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
			if err := docplansql.New(tx).SetDocPhase(ctx, docplansql.SetDocPhaseParams{ElementID: d.id, ProjectID: proj.ID, Phase: r.Phase}); err != nil {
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
		if err := engine.AddActivity(ctx, tx, proj.ID, act.MemberID, "docplan", "not_required", notRequiredActivity{Row: key, Deliverable: d.id}, nil); err != nil {
			return nil, err
		}
		res.Cancelled++
	}
	return res, nil
}

func (s *Service) existingDocs(ctx context.Context, tx pgx.Tx, projectID string) (map[string]existing, error) {
	rows, err := docplansql.New(tx).ExistingDocs(ctx, projectID)
	if err != nil {
		return nil, err
	}
	out := make(map[string]existing, len(rows))
	for _, r := range rows {
		out[r.RowKey] = existing{id: r.ElementID, status: r.Status, pageID: r.PageID, noLonger: r.NoLongerRequired, phaseID: r.PlanPhaseID}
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
	// («project_pmo,project_manager»: chi coordina, e se nessuno è nominato il project manager).
	if parts := splitRoles(role); len(parts) > 1 {
		for _, r := range parts {
			got, err := roleHolders(ctx, tx, projectID, r)
			if err != nil || !got.empty() {
				return got, err
			}
		}
		return h, nil
	}
	rows, err := docplansql.New(tx).RoleHolders(ctx, docplansql.RoleHoldersParams{ProjectID: projectID, Role: role})
	if err != nil {
		return h, err
	}
	for _, r := range rows {
		if r.MemberID != nil {
			h.members = append(h.members, *r.MemberID)
		}
		if r.GroupID != nil {
			h.groups = append(h.groups, *r.GroupID)
		}
	}
	return h, nil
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
	id, err := docplansql.New(tx).GroupID(ctx, name)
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
	q := docplansql.New(tx)
	var phaseID *string
	if r.Phase != "" {
		id, err := q.PhaseByName(ctx, docplansql.PhaseByNameParams{ProjectID: proj.ID, Name: r.Phase})
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if err == nil {
			phaseID = &id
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
		if err := q.AssignPage(ctx, docplansql.AssignPageParams{ID: pageID, MemberID: authorMember}); err != nil {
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
	if err := q.InsertDeliverable(ctx, docplansql.InsertDeliverableParams{ElementID: d.ID, ProjectID: proj.ID, PageID: &pageID, RowKey: &r.Key,
		PhaseID: phaseID, AuthorMemberID: authorMember, AuthorGroupID: authorGroup}); err != nil {
		return err
	}
	if _, err := s.eng.StartProcess(ctx, tx, act, d); err != nil {
		return err
	}
	if err := engine.AddActivity(ctx, tx, proj.ID, act.MemberID, "docplan", "required", requiredActivity{Document: r.Name, Deliverable: d.Key, Page: pv.Page.Key}, nil); err != nil {
		return err
	}
	return audit.AppendPayload(ctx, tx, audit.Event{Action: "docplan.required", EntityType: projects.TypeDeliverable, EntityID: d.ID,
		ActorAccountID: act.AccountID, ActorMemberID: act.MemberID, IP: act.IP},
		requiredAudit{Project: proj.Key, Row: r.Key, Page: pv.Page.Key, Approver: hasApprover})
}

// reactivate: la condizione è tornata vera per un documento «non più richiesto»: torna richiesto, con la stessa pagina.
func (s *Service) reactivate(ctx context.Context, tx pgx.Tx, act engine.Actor, proj *engine.Element, r Row, d existing) error {
	status := "pending"
	if d.pageID != "" {
		if p, err := docplansql.New(tx).PageStatus(ctx, d.pageID); err == nil {
			status = statusFor(p.Category, p.ApprovedVersion != nil)
		}
	}
	if err := s.setStatus(ctx, tx, act, d.id, status, "", false); err != nil {
		return err
	}
	if err := docplansql.New(tx).ClearNoLongerRequired(ctx, d.id); err != nil {
		return err
	}
	return engine.AddActivity(ctx, tx, proj.ID, act.MemberID, "docplan", "required_again", requiredAgainActivity{Document: r.Name, Deliverable: d.id}, nil)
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
	q := docplansql.New(tx)
	if err := q.SetDeliverableStatus(ctx, docplansql.SetDeliverableStatusParams{ElementID: id, Status: status, MemberID: sqlval.OptionalString(act.MemberID), Note: note, NoLonger: noLonger}); err != nil {
		return err
	}
	return q.SetDeliverableState(ctx, docplansql.SetDeliverableStateParams{ID: id, TypeKey: projects.TypeDeliverable, StateName: stateNames[status]})
}

// onTransition: la pagina di un documento del piano cambia fase, e il deliverable la segue.
func (s *Service) onTransition(ctx context.Context, tx pgx.Tx, ev engine.TransitionEvent) error {
	if ev.Element.TypeKey != "page" {
		return nil
	}
	d, err := docplansql.New(tx).DeliverableOfPage(ctx, ev.Element.ID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	id, status, approved := d.ElementID, d.Status, d.ApprovedVersion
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
	q := docplansql.New(tx)
	noAuthor, err := q.HasNoAuthor(ctx, d.id)
	if err != nil {
		return err
	}
	if noAuthor && !author.empty() {
		var m, g *string
		if len(author.members) > 0 {
			m = &author.members[0]
			if err := q.FillPageAssignee(ctx, docplansql.FillPageAssigneeParams{ID: d.pageID, MemberID: m}); err != nil {
				return err
			}
		}
		if len(author.groups) > 0 {
			g = &author.groups[0]
		}
		if err := q.FillAuthor(ctx, docplansql.FillAuthorParams{ElementID: d.id, MemberID: m, GroupID: g}); err != nil {
			return err
		}
	}
	if approvers.empty() {
		return nil
	}
	hasApprover, err := q.PageHasApprover(ctx, d.pageID)
	if err != nil {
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

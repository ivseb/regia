package pianodoc

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/projects"
	"regia/internal/platform/audit"
	"regia/internal/platform/i18n"
)

// DocInfo è un documento richiesto e non ancora approvato (per il cancello e il fatto).
type DocInfo struct {
	Name          string
	PageKey       string
	Author        string
	WhoLine       string
	AuthorMembers []string
	Phase         string
}

// missingDocs elenca i documenti richiesti non approvati. Con phaseID, solo quelli che servono entro quella fase
// (la sua e le precedenti): i documenti senza fase non fermano nessun cancello.
func (s *Service) missingDocs(ctx context.Context, tx pgx.Tx, projectID, phaseID string) ([]DocInfo, error) {
	rows, err := tx.Query(ctx, `select e.title, coalesce(pe.ref, ''), coalesce(am.display_name, ag.name, ''), coalesce(d.author_member_id::text, ''),
			coalesce(ph.name, ''), coalesce(ap.names, '')
		from ext_deliverable d
		join elements e on e.tenant_id = d.tenant_id and e.id = d.element_id and e.deleted_at is null
		left join elements pe on pe.tenant_id = d.tenant_id and pe.id = d.kb_page_id
		left join members am on am.tenant_id = d.tenant_id and am.id = d.author_member_id
		left join groups ag on ag.tenant_id = d.tenant_id and ag.id = d.author_group_id
		left join plan_phases ph on ph.tenant_id = d.tenant_id and ph.id = d.plan_phase_id
		left join lateral (select string_agg(coalesce(m.display_name, g.name), ', ' order by coalesce(m.display_name, g.name)) names
			from stakeholders sh join stakeholder_roles r on r.tenant_id = sh.tenant_id and r.id = sh.role_id and r.key = 'doc_approver'
			left join members m on m.tenant_id = sh.tenant_id and m.id = sh.member_id
			left join groups g on g.tenant_id = sh.tenant_id and g.id = sh.group_id
			where sh.element_id = d.kb_page_id) ap on true
		where d.internal and d.project_id = $1 and d.status not in ('cancelled', 'accepted')
		  and ($2 = '' or (ph.id is not null and ph.ordinal <= (select ordinal from plan_phases where id::text = $2)))
		order by ph.ordinal nulls last, e.number`, projectID, phaseID)
	if err != nil {
		return nil, err
	}
	lang := i18n.Lang(ctx)
	type rec struct{ name, page, author, authorID, phase, approvers string }
	list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (rec, error) {
		var x rec
		err := r.Scan(&x.name, &x.page, &x.author, &x.authorID, &x.phase, &x.approvers)
		return x, err
	})
	if err != nil {
		return nil, err
	}
	out := make([]DocInfo, 0, len(list))
	for _, x := range list {
		author := x.author
		if author == "" {
			author = i18n.T(lang, "pianodoc.nobody")
		}
		who := i18n.T(lang, "pianodoc.who.noApprover", i18n.P{"author": author})
		if x.approvers != "" {
			who = i18n.T(lang, "pianodoc.who", i18n.P{"author": author, "approvers": x.approvers})
		}
		d := DocInfo{Name: x.name, PageKey: x.page, Author: x.author, WhoLine: who, Phase: x.phase}
		if x.authorID != "" {
			d.AuthorMembers = []string{x.authorID}
		}
		out = append(out, d)
	}
	return out, nil
}

func (s *Service) docsGate(ctx context.Context, tx pgx.Tx, projectID, phaseID string) ([]projects.MissingDoc, bool, error) {
	docs, err := s.missingDocs(ctx, tx, projectID, phaseID)
	if err != nil || len(docs) == 0 {
		return nil, false, err
	}
	st, err := s.loadSettings(ctx, tx)
	if err != nil {
		return nil, false, err
	}
	out := make([]projects.MissingDoc, 0, len(docs))
	for _, d := range docs {
		out = append(out, projects.MissingDoc{Name: d.Name, Author: d.Author, PageKey: d.PageKey})
	}
	return out, st.GateMode != GateWarn, nil
}

// Item è un documento richiesto a un progetto, come lo vede la scheda.
type Item struct {
	ID               string   `json:"id"`
	Key              string   `json:"key"` // chiave del deliverable
	Name             string   `json:"name"`
	RowKey           string   `json:"row_key"`
	Status           string   `json:"status"` // pending | delivered | accepted | cancelled
	State            string   `json:"state"`
	Required         bool     `json:"required"`
	Approved         bool     `json:"approved"` // approvato, o completato dall'autore se non ha approvatori
	NoLongerRequired bool     `json:"no_longer_required"`
	Phase            string   `json:"phase"`
	PhaseID          string   `json:"phase_id"`
	PageKey          string   `json:"page_key"`
	PageTitle        string   `json:"page_title"`
	PageState        string   `json:"page_state"`
	PageVersion      int      `json:"page_version"`
	ApprovedVersion  *int     `json:"approved_version"`
	Author           string   `json:"author"`
	Approvers        []string `json:"approvers"`
	HasApprover      bool     `json:"has_approver"`
	Source           string   `json:"source"`
	DecisionNote     string   `json:"decision_note"`
	CanComplete      bool     `json:"can_complete"`
	// CanRemind: chi pianifica può sollecitare l'autore; Reminded: l'autore è già stato sollecitato nelle ultime 24 ore.
	CanRemind bool `json:"can_remind"`
	Reminded  bool `json:"reminded"`
	// CanChangeAuthor: chi pianifica può cambiare l'autore finché il documento non è approvato.
	CanChangeAuthor bool `json:"can_change_author"`
}

// View è la scheda del piano documentale di un progetto.
type View struct {
	Items     []Item                `json:"items"`
	Required  int                   `json:"required"`
	Missing   int                   `json:"missing"`
	HasRows   bool                  `json:"has_rows"`
	NoSpace   bool                  `json:"no_space"`
	GateMode  string                `json:"gate_mode"`
	Notice    *engine.VariantNotice `json:"variant_notice"`
	CanRecalc bool                  `json:"can_recalc"`
	Phases    []PhaseDocs           `json:"phases"`
}

// PhaseDocs: per ogni fase del piano, quanti documenti servono e quanti mancano (per il cancello).
type PhaseDocs struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Required int    `json:"required"`
	Missing  int    `json:"missing"`
	Gate     bool   `json:"gate"`
}

func (s *Service) canPlan(ctx context.Context, tx pgx.Tx, actor engine.Actor, projectID string) (bool, error) {
	if actor.Has("projects.plan") || actor.Has("tenant.admin") {
		return true, nil
	}
	// Chi gestisce il piano documentale lo dice la capacità del ruolo, non la sua chiave.
	return engine.HasRoleWith(ctx, tx, projectID, actor.MemberID, engine.CapManagesDocuments)
}

func (s *Service) project(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) (*engine.Element, error) {
	el, err := s.eng.Get(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	if el.TypeKey != projects.TypeProject {
		return nil, engine.ErrNotFound
	}
	return el, nil
}

// ProjectView restituisce i documenti richiesti al progetto.
func (s *Service) ProjectView(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) (*View, error) {
	proj, err := s.project(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	return s.view(ctx, tx, actor, proj, nil)
}

func (s *Service) view(ctx context.Context, tx pgx.Tx, actor engine.Actor, proj *engine.Element, sync *SyncResult) (*View, error) {
	v := &View{Items: []Item{}, Phases: []PhaseDocs{}}
	planner, err := s.canPlan(ctx, tx, actor, proj.ID)
	if err != nil {
		return nil, err
	}
	v.CanRecalc = planner
	st, err := s.loadSettings(ctx, tx)
	if err != nil {
		return nil, err
	}
	v.GateMode = st.GateMode
	rows, err := s.loadRows(ctx, tx, false)
	if err != nil {
		return nil, err
	}
	v.HasRows = len(rows) > 0
	if sync != nil {
		v.NoSpace = sync.NoSpace
	} else if v.HasRows {
		if k, err := s.spaceKey(ctx, tx); err == nil && k == "" {
			v.NoSpace = true
		}
	}
	qr, err := tx.Query(ctx, `select e.id::text, coalesce(e.ref, ''), e.title, d.plan_row_key, d.status, coalesce(o.name, ''), d.no_longer_required,
			coalesce(ph.name, ''), coalesce(ph.id::text, ''), coalesce(pe.ref, ''), coalesce(pe.title, ''), coalesce(po.name, ''), coalesce(k.version, 0),
			k.approved_version, coalesce(am.display_name, ag.name, ''), coalesce(k.controlled, false), coalesce(r.source, ''), d.decision_note,
			d.author_member_id::text, d.author_group_id::text,
			coalesce((select array_agg(coalesce(m.display_name, g.name) order by coalesce(m.display_name, g.name))
				from stakeholders sh join stakeholder_roles sr on sr.tenant_id = sh.tenant_id and sr.id = sh.role_id and sr.key = 'doc_approver'
				left join members m on m.tenant_id = sh.tenant_id and m.id = sh.member_id
				left join groups g on g.tenant_id = sh.tenant_id and g.id = sh.group_id
				where sh.element_id = d.kb_page_id), '{}')
		from ext_deliverable d
		join elements e on e.tenant_id = d.tenant_id and e.id = d.element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
		left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
		left join plan_phases ph on ph.tenant_id = d.tenant_id and ph.id = d.plan_phase_id
		left join elements pe on pe.tenant_id = d.tenant_id and pe.id = d.kb_page_id and pe.deleted_at is null
		left join options po on po.tenant_id = pe.tenant_id and po.id = pe.state_id
		left join kb_pages k on k.tenant_id = d.tenant_id and k.element_id = d.kb_page_id
		left join members am on am.tenant_id = d.tenant_id and am.id = d.author_member_id
		left join groups ag on ag.tenant_id = d.tenant_id and ag.id = d.author_group_id
		left join document_plan_rows r on r.tenant_id = d.tenant_id and r.key = d.plan_row_key
		where d.internal and d.project_id = $1
		order by ph.ordinal nulls last, e.number`, proj.ID)
	if err != nil {
		return nil, err
	}
	defer qr.Close()
	byGroup := map[int]string{} // indice del documento → gruppo autore da controllare
	for qr.Next() {
		var it Item
		var authorMember, authorGroup *string
		if err := qr.Scan(&it.ID, &it.Key, &it.Name, &it.RowKey, &it.Status, &it.State, &it.NoLongerRequired, &it.Phase, &it.PhaseID,
			&it.PageKey, &it.PageTitle, &it.PageState, &it.PageVersion, &it.ApprovedVersion, &it.Author, &it.HasApprover, &it.Source, &it.DecisionNote,
			&authorMember, &authorGroup, &it.Approvers); err != nil {
			return nil, err
		}
		it.Required = it.Status != "cancelled"
		it.Approved = it.Status == "accepted"
		if it.Required {
			v.Required++
			if !it.Approved {
				v.Missing++
			}
		}
		it.CanChangeAuthor = planner && it.Required && (it.Status == "pending" || it.Status == "delivered")
		it.CanRemind = planner && it.Required && !it.Approved && it.PageKey != "" && (it.Status == "pending" || it.Status == "delivered") &&
			(authorGroup != nil || (authorMember != nil && *authorMember != actor.MemberID))
		if it.Required && !it.Approved && !it.HasApprover {
			it.CanComplete = planner || (authorMember != nil && *authorMember == actor.MemberID)
			if !it.CanComplete && authorGroup != nil && engine.IsUUID(actor.MemberID) {
				byGroup[len(v.Items)] = *authorGroup
			}
		}
		v.Items = append(v.Items, it)
	}
	if err := qr.Err(); err != nil {
		return nil, err
	}
	qr.Close()
	// Il gruppo autore si controlla a righe chiuse: una query dentro il ciclo darebbe «conn busy».
	for i, g := range byGroup {
		var mine bool
		if err := tx.QueryRow(ctx, `select $1::uuid in (select member_groups($2::uuid))`, g, actor.MemberID).Scan(&mine); err != nil {
			return nil, err
		}
		v.Items[i].CanComplete = mine
	}
	for i := range v.Items {
		if !v.Items[i].CanRemind {
			continue
		}
		if err := tx.QueryRow(ctx, `select coalesce(reminded_at > now() - make_interval(secs => $2), false) from ext_deliverable where element_id::text = $1`,
			v.Items[i].ID, docNudgeSecs).Scan(&v.Items[i].Reminded); err != nil {
			return nil, err
		}
	}
	pr, err := tx.Query(ctx, `select id::text, name, gate_enabled from plan_phases where project_id = $1 order by ordinal`, proj.ID)
	if err != nil {
		return nil, err
	}
	phs, err := pgx.CollectRows(pr, func(r pgx.CollectableRow) (PhaseDocs, error) {
		var p PhaseDocs
		err := r.Scan(&p.ID, &p.Name, &p.Gate)
		return p, err
	})
	if err != nil {
		return nil, err
	}
	for _, p := range phs {
		for _, it := range v.Items {
			if it.PhaseID == p.ID && it.Required {
				p.Required++
				if !it.Approved {
					p.Missing++
				}
			}
		}
		if p.Required > 0 {
			v.Phases = append(v.Phases, p)
		}
	}
	if v.Notice, err = s.eng.VariantNoticeOf(ctx, tx, proj); err != nil {
		return nil, err
	}
	return v, nil
}

// Recalc ricalcola a mano i documenti richiesti al progetto (chi pianifica il progetto).
func (s *Service) Recalc(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) (*View, error) {
	proj, err := s.project(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	if ok, err := s.canPlan(ctx, tx, actor, proj.ID); err != nil {
		return nil, err
	} else if !ok {
		return nil, engine.ErrForbidden
	}
	full, err := s.eng.Get(ctx, tx, engine.SystemReader, proj.ID)
	if err != nil {
		return nil, err
	}
	res, err := s.Sync(ctx, tx, actor, full)
	if err != nil {
		return nil, err
	}
	if err := audit.Append(ctx, tx, audit.Event{Action: "pianodoc.recalc", EntityType: projects.TypeProject, EntityID: proj.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP,
		Payload: map[string]any{"created": res.Created, "cancelled": res.Cancelled, "reactivated": res.Reactivated}}); err != nil {
		return nil, err
	}
	return s.view(ctx, tx, actor, proj, res)
}

// Complete: l'autore di un documento senza approvatore lo segna completato (la pagina ha almeno una versione scritta
// dopo quella del modello): il deliverable passa a «accettato».
func (s *Service) Complete(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) (*View, error) {
	del, err := s.eng.Get(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	if del.TypeKey != projects.TypeDeliverable {
		return nil, engine.ErrNotFound
	}
	var projectID, status string
	var pageID *string
	var authorMember, authorGroup *string
	var controlled bool
	var version int
	err = tx.QueryRow(ctx, `select d.project_id::text, d.status, d.kb_page_id::text, d.author_member_id::text, d.author_group_id::text,
			coalesce(k.controlled, false), coalesce(k.version, 0)
		from ext_deliverable d left join kb_pages k on k.tenant_id = d.tenant_id and k.element_id = d.kb_page_id
		where d.element_id = $1 and d.internal`, del.ID).Scan(&projectID, &status, &pageID, &authorMember, &authorGroup, &controlled, &version)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	planner, err := s.canPlan(ctx, tx, actor, projectID)
	if err != nil {
		return nil, err
	}
	mine := authorMember != nil && *authorMember == actor.MemberID
	if !mine && authorGroup != nil && engine.IsUUID(actor.MemberID) {
		_ = tx.QueryRow(ctx, `select $1::uuid in (select member_groups($2::uuid))`, *authorGroup, actor.MemberID).Scan(&mine)
	}
	if !mine && !planner {
		return nil, engine.ErrForbidden
	}
	if controlled {
		return nil, engine.InvalidCode("validation.pianodoc.complete_controlled", "ref", "il documento ha approvatori: si completa con l'approvazione della pagina")
	}
	if status != "pending" && status != "delivered" {
		return nil, engine.InvalidCode("validation.pianodoc.complete_status", "ref", "si completa solo un documento ancora da scrivere")
	}
	if version < 2 {
		return nil, engine.InvalidCode("validation.pianodoc.complete_no_version", "ref", "scrivi e salva almeno una versione del testo prima di segnarlo completato")
	}
	act := sysActor(actor)
	act.MemberID = actor.MemberID
	if err := s.setStatus(ctx, tx, act, del.ID, "accepted", "Completato dall'autore", false); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `update ext_deliverable set completed_version = $2 where element_id = $1`, del.ID, version); err != nil {
		return nil, err
	}
	if err := engine.AddActivity(ctx, tx, projectID, actor.MemberID, "pianodoc", "completed", map[string]any{"document": del.Title, "version": version}, nil); err != nil {
		return nil, err
	}
	if err := audit.Append(ctx, tx, audit.Event{Action: "pianodoc.complete", EntityType: projects.TypeDeliverable, EntityID: del.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP, Payload: map[string]any{"version": version}}); err != nil {
		return nil, err
	}
	proj, err := s.eng.Get(ctx, tx, engine.SystemReader, projectID)
	if err != nil {
		return nil, err
	}
	return s.view(ctx, tx, actor, proj, nil)
}

// Doc è un documento per la stampa: il testo della versione che vale, con chi l'ha approvato, quando e l'impronta.
type Doc struct {
	Item
	Version    int      `json:"version"` // versione stampata (0 = nessuna ancora in vigore)
	Text       string   `json:"text"`    // testo della versione che vale
	Sha256     string   `json:"sha256"`  // impronta del testo
	ApprovedBy []string `json:"approved_by"`
	ApprovedAt *string  `json:"approved_at"`
	Restricted bool     `json:"restricted"` // chi guarda non legge la pagina
	Project    *Ref     `json:"project,omitempty"`
}

// Ref è un riferimento breve a un progetto.
type Ref struct {
	Key   string `json:"key"`
	Title string `json:"title"`
}

// Dossier è il fascicolo del progetto: tutti i documenti richiesti, con stato, versione che vale, chi ha approvato e
// impronta, poi i testi.
type Dossier struct {
	Project   Ref    `json:"project"`
	At        string `json:"at"`
	Documents []Doc  `json:"documents"`
	Required  int    `json:"required"`
	Missing   int    `json:"missing"`
}

// Dossier restituisce il fascicolo del progetto.
func (s *Service) Dossier(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) (*Dossier, error) {
	proj, err := s.project(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	v, err := s.view(ctx, tx, actor, proj, nil)
	if err != nil {
		return nil, err
	}
	out := &Dossier{Project: Ref{Key: proj.Key, Title: proj.Title}, At: time.Now().UTC().Format(time.RFC3339), Documents: []Doc{},
		Required: v.Required, Missing: v.Missing}
	for _, it := range v.Items {
		if !it.Required {
			continue
		}
		d, err := s.docOf(ctx, tx, actor, it)
		if err != nil {
			return nil, err
		}
		out.Documents = append(out.Documents, *d)
	}
	return out, nil
}

// PagePrint restituisce il documento per la stampa (vista di una pagina controllata con versione approvata).
func (s *Service) PagePrint(ctx context.Context, tx pgx.Tx, actor engine.Actor, key string) (*Doc, error) {
	pg, err := s.eng.Get(ctx, tx, actor, key)
	if err != nil {
		return nil, err
	}
	if pg.TypeKey != "page" {
		return nil, engine.ErrNotFound
	}
	it := Item{PageKey: pg.Key, PageTitle: pg.Title, Name: pg.Title, PageState: pg.State, Required: true}
	var controlled bool
	if err := tx.QueryRow(ctx, `select controlled, version, approved_version from kb_pages where element_id = $1`, pg.ID).
		Scan(&controlled, &it.PageVersion, &it.ApprovedVersion); err != nil {
		return nil, err
	}
	it.HasApprover = controlled
	it.Approvers = []string{}
	it.Approved = it.ApprovedVersion != nil
	var pk, pt, name *string
	// Lo stato del documento nel piano (N5): la pagina lo dice con le stesse parole del piano.
	_ = tx.QueryRow(ctx, `select status from ext_deliverable where internal and kb_page_id = $1 limit 1`, pg.ID).Scan(&it.Status)
	_ = tx.QueryRow(ctx, `select pr.ref, pr.title, e.title from ext_deliverable d
		join elements pr on pr.tenant_id = d.tenant_id and pr.id = d.project_id
		join elements e on e.tenant_id = d.tenant_id and e.id = d.element_id
		where d.internal and d.kb_page_id = $1 limit 1`, pg.ID).Scan(&pk, &pt, &name)
	d, err := s.docOf(ctx, tx, actor, it)
	if err != nil {
		return nil, err
	}
	if pk != nil && pt != nil {
		d.Project = &Ref{Key: *pk, Title: *pt}
	}
	if name != nil {
		d.Name = *name
	}
	return d, nil
}

// docOf aggiunge all'elemento il testo che vale: la versione approvata se il documento ha approvatori, altrimenti
// quella con cui l'autore l'ha completato (se completato). Il testo non approvato non esce nel fascicolo.
func (s *Service) docOf(ctx context.Context, tx pgx.Tx, actor engine.Actor, it Item) (*Doc, error) {
	d := &Doc{Item: it}
	if d.Approvers == nil {
		d.Approvers = []string{}
	}
	d.ApprovedBy = []string{}
	if it.PageKey == "" {
		return d, nil
	}
	pg, err := s.eng.Get(ctx, tx, actor, it.PageKey)
	if errors.Is(err, engine.ErrNotFound) || errors.Is(err, engine.ErrForbidden) {
		d.Restricted = true
		return d, nil
	}
	if err != nil {
		return nil, err
	}
	version := 0
	switch {
	case it.HasApprover && it.ApprovedVersion != nil:
		version = *it.ApprovedVersion
	case !it.HasApprover && it.Status == "accepted":
		var cv *int
		// Per pagina e non per elemento: alla stampa di una pagina sola l'elemento del piano non si sa (it.ID vuoto).
		if err := tx.QueryRow(ctx, `select completed_version from ext_deliverable where internal and kb_page_id = $1 limit 1`, pg.ID).Scan(&cv); err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return nil, err
		}
		switch {
		case cv != nil:
			version = *cv
		default:
			version = it.PageVersion
		}
	case !it.HasApprover && it.ID == "":
		// Pagina fuori dal piano, non controllata: vale l'ultima versione.
		version = it.PageVersion
	}
	if version == 0 {
		return d, nil
	}
	var at *time.Time
	var byName *string
	var text string
	err = tx.QueryRow(ctx, `select coalesce(v.body->>'md', ''), v.approved_at, m.display_name
		from page_versions v left join members m on m.tenant_id = v.tenant_id and m.id = v.approved_by
		where v.element_id = $1 and v.version = $2`, pg.ID, version).Scan(&text, &at, &byName)
	if err != nil {
		return nil, err
	}
	d.Version, d.Text = version, text
	sum := sha256.Sum256([]byte(text))
	d.Sha256 = hex.EncodeToString(sum[:])
	if at != nil {
		s := at.UTC().Format(time.RFC3339)
		d.ApprovedAt = &s
	}
	if it.HasApprover {
		rows, err := tx.Query(ctx, `select distinct coalesce(m.display_name, '') from approval_steps st
			join approval_requests r on r.tenant_id = st.tenant_id and r.id = st.request_id
			left join members m on m.tenant_id = st.tenant_id and m.id = st.decided_by
			where r.element_id = $1 and r.subject = 'kb_document' and r.status in ('approved', 'approved_with_conditions')
			  and st.decision in ('approved', 'approved_with_conditions') and r.id = (select r2.id from approval_requests r2 where r2.element_id = $1
			    and r2.subject = 'kb_document' and r2.status in ('approved', 'approved_with_conditions') order by r2.closed_at desc nulls last limit 1)
			order by 1`, pg.ID)
		if err != nil {
			return nil, err
		}
		names, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			return nil, err
		}
		for _, n := range names {
			if strings.TrimSpace(n) != "" {
				d.ApprovedBy = append(d.ApprovedBy, n)
			}
		}
		if len(d.ApprovedBy) == 0 && byName != nil {
			d.ApprovedBy = append(d.ApprovedBy, *byName)
		}
	} else if it.ID != "" {
		var who *string
		var when *time.Time
		_ = tx.QueryRow(ctx, `select m.display_name, d.decided_at from ext_deliverable d left join members m on m.tenant_id = d.tenant_id and m.id = d.decided_by
			where d.element_id = $1`, it.ID).Scan(&who, &when)
		if who != nil {
			d.ApprovedBy = append(d.ApprovedBy, *who)
		}
		if when != nil {
			s := when.UTC().Format(time.RFC3339)
			d.ApprovedAt = &s
		}
	}
	return d, nil
}

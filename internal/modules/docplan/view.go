package docplan

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/docplan/internal/docplansql"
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
	list, err := docplansql.New(tx).MissingDocs(ctx, docplansql.MissingDocsParams{ProjectID: projectID, PhaseID: phaseID})
	if err != nil {
		return nil, err
	}
	lang := i18n.Lang(ctx)
	out := make([]DocInfo, 0, len(list))
	for _, x := range list {
		author := x.Author
		if author == "" {
			author = i18n.T(lang, "docplan.nobody")
		}
		who := i18n.T(lang, "docplan.who.noApprover", i18n.P{"author": author})
		if x.Approvers != "" {
			who = i18n.T(lang, "docplan.who", i18n.P{"author": author, "approvers": x.Approvers})
		}
		d := DocInfo{Name: x.Title, PageKey: x.PageKey, Author: x.Author, WhoLine: who, Phase: x.Phase}
		if x.AuthorID != "" {
			d.AuthorMembers = []string{x.AuthorID}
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
	if err := s.fillItems(ctx, tx, actor, proj.ID, planner, v); err != nil {
		return nil, err
	}
	if err := fillPhases(ctx, tx, proj.ID, v); err != nil {
		return nil, err
	}
	if v.Notice, err = s.eng.VariantNoticeOf(ctx, tx, proj); err != nil {
		return nil, err
	}
	return v, nil
}

// docItem converte la riga di un documento nella voce della scheda, con le azioni che chi guarda può fare. Se l'autore
// è un gruppo, l'appartenenza di chi guarda si controlla dopo.
func docItem(r docplansql.ProjectDocsRow, actor engine.Actor, planner bool) Item {
	it := Item{ID: r.ID, Key: r.Ref, Name: r.Title, RowKey: r.RowKey, Status: r.Status, State: r.State, NoLongerRequired: r.NoLongerRequired,
		Phase: r.Phase, PhaseID: r.PhaseID, PageKey: r.PageKey, PageTitle: r.PageTitle, PageState: r.PageState, PageVersion: int(r.PageVersion),
		ApprovedVersion: intPtr(r.ApprovedVersion), Author: r.Author, HasApprover: r.HasApprover, Source: r.Source, DecisionNote: r.DecisionNote,
		Approvers: r.Approvers}
	authorMember, authorGroup := r.AuthorMemberID, r.AuthorGroupID
	it.Required = it.Status != "cancelled"
	it.Approved = it.Status == "accepted"
	open := it.Status == "pending" || it.Status == "delivered"
	it.CanChangeAuthor = planner && it.Required && open
	it.CanRemind = planner && it.Required && !it.Approved && it.PageKey != "" && open &&
		(authorGroup != nil || (authorMember != nil && *authorMember != actor.MemberID))
	if it.Required && !it.Approved && !it.HasApprover {
		it.CanComplete = planner || (authorMember != nil && *authorMember == actor.MemberID)
	}
	return it
}

// fillItems legge i documenti richiesti al progetto e dice, per ognuno, cosa può fare chi guarda.
func (s *Service) fillItems(ctx context.Context, tx pgx.Tx, actor engine.Actor, projectID string, planner bool, v *View) error {
	q := docplansql.New(tx)
	docs, err := q.ProjectDocs(ctx, projectID)
	if err != nil {
		return err
	}
	byGroup := map[int]string{} // indice del documento → gruppo autore da controllare
	for _, r := range docs {
		it := docItem(r, actor, planner)
		if it.Required {
			v.Required++
			if !it.Approved {
				v.Missing++
			}
		}
		if it.Required && !it.Approved && !it.HasApprover && !it.CanComplete && r.AuthorGroupID != nil && engine.IsUUID(actor.MemberID) {
			byGroup[len(v.Items)] = *r.AuthorGroupID
		}
		v.Items = append(v.Items, it)
	}
	for i, g := range byGroup {
		mine, err := q.MemberInGroup(ctx, docplansql.MemberInGroupParams{GroupID: g, MemberID: actor.MemberID})
		if err != nil {
			return err
		}
		v.Items[i].CanComplete = mine
	}
	for i := range v.Items {
		if !v.Items[i].CanRemind {
			continue
		}
		reminded, err := q.RecentlyReminded(ctx, docplansql.RecentlyRemindedParams{ElementID: v.Items[i].ID, Secs: docNudgeSecs})
		if err != nil {
			return err
		}
		v.Items[i].Reminded = reminded
	}
	return nil
}

// fillPhases conta, per ogni fase del progetto con documenti, quanti servono e quanti mancano.
func fillPhases(ctx context.Context, tx pgx.Tx, projectID string, v *View) error {
	phs, err := docplansql.New(tx).ProjectPhases(ctx, projectID)
	if err != nil {
		return err
	}
	for _, ph := range phs {
		p := PhaseDocs{ID: ph.ID, Name: ph.Name, Gate: ph.GateEnabled}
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
	return nil
}

// recalcAudit, completeActivity e completeAudit sono i dati registrati dal ricalcolo e dal completamento di un documento.
type recalcAudit struct {
	Created     int `json:"created"`
	Cancelled   int `json:"cancelled"`
	Reactivated int `json:"reactivated"`
}

type completeActivity struct {
	Document string `json:"document"`
	Version  int    `json:"version"`
}

type completeAudit struct {
	Version int `json:"version"`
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
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "docplan.recalc", EntityType: projects.TypeProject, EntityID: proj.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP},
		recalcAudit{Created: res.Created, Cancelled: res.Cancelled, Reactivated: res.Reactivated}); err != nil {
		return nil, err
	}
	return s.view(ctx, tx, actor, proj, res)
}

// checkCompletable controlla che chi chiede sia l'autore (o chi pianifica) e che il documento sia completabile.
func checkCompletable(ctx context.Context, q *docplansql.Queries, actor engine.Actor, planner bool, d docplansql.DeliverableForCompleteRow) error {
	authorMember, authorGroup := d.AuthorMemberID, d.AuthorGroupID
	mine := authorMember != nil && *authorMember == actor.MemberID
	if !mine && authorGroup != nil && engine.IsUUID(actor.MemberID) {
		// Se il controllo del gruppo fallisce la persona non risulta autrice (come prima: l'errore non si propaga).
		mine, _ = q.MemberInGroup(ctx, docplansql.MemberInGroupParams{GroupID: *authorGroup, MemberID: actor.MemberID})
	}
	if !mine && !planner {
		return engine.ErrForbidden
	}
	if d.Controlled {
		return engine.InvalidCode("validation.docplan.complete_controlled", "ref", "il documento ha approvatori: si completa con l'approvazione della pagina")
	}
	if d.Status != "pending" && d.Status != "delivered" {
		return engine.InvalidCode("validation.docplan.complete_status", "ref", "si completa solo un documento ancora da scrivere")
	}
	if int(d.Version) < 2 {
		return engine.InvalidCode("validation.docplan.complete_no_version", "ref", "scrivi e salva almeno una versione del testo prima di segnarlo completato")
	}
	return nil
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
	q := docplansql.New(tx)
	d, err := q.DeliverableForComplete(ctx, del.ID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	projectID, version := d.ProjectID, int(d.Version)
	planner, err := s.canPlan(ctx, tx, actor, projectID)
	if err != nil {
		return nil, err
	}
	if err := checkCompletable(ctx, q, actor, planner, d); err != nil {
		return nil, err
	}
	act := sysActor(actor)
	act.MemberID = actor.MemberID
	if err := s.setStatus(ctx, tx, act, del.ID, "accepted", "Completato dall'autore", false); err != nil {
		return nil, err
	}
	// La versione viene dalla pagina (colonna a 32 bit).
	cv := d.Version
	if err := q.SetCompletedVersion(ctx, docplansql.SetCompletedVersionParams{ElementID: del.ID, Version: &cv}); err != nil {
		return nil, err
	}
	if err := engine.AddActivity(ctx, tx, projectID, actor.MemberID, "docplan", "completed", completeActivity{Document: del.Title, Version: version}, nil); err != nil {
		return nil, err
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "docplan.complete", EntityType: projects.TypeDeliverable, EntityID: del.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, completeAudit{Version: version}); err != nil {
		return nil, err
	}
	if err := s.openGates(ctx, tx, actor, projectID); err != nil {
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
	q := docplansql.New(tx)
	c, err := q.PageControl(ctx, pg.ID)
	if err != nil {
		return nil, err
	}
	it.PageVersion, it.ApprovedVersion = int(c.Version), intPtr(c.ApprovedVersion)
	it.HasApprover = c.Controlled
	it.Approvers = []string{}
	it.Approved = it.ApprovedVersion != nil
	// Lo stato del documento nel piano: la pagina lo dice con le stesse parole del piano. Una pagina fuori dal piano
	// non ha né stato né progetto, e un errore di lettura lascia i campi vuoti (come prima).
	it.Status, _ = q.StatusOfPage(ctx, pg.ID)
	owner, _ := q.ProjectOfPage(ctx, pg.ID)
	d, err := s.docOf(ctx, tx, actor, it)
	if err != nil {
		return nil, err
	}
	if owner.ProjectKey != nil {
		d.Project = &Ref{Key: *owner.ProjectKey, Title: owner.ProjectTitle}
	}
	if owner.Name != "" {
		d.Name = owner.Name
	}
	return d, nil
}

// docVersion sceglie la versione del testo che vale per il fascicolo; 0 se nessuna (testo non approvato).
func (s *Service) docVersion(ctx context.Context, q *docplansql.Queries, it Item, pageID string) (int, error) {
	version := 0
	switch {
	case it.HasApprover && it.ApprovedVersion != nil:
		version = *it.ApprovedVersion
	case !it.HasApprover && it.Status == "accepted":
		// Per pagina e non per elemento: alla stampa di una pagina sola l'elemento del piano non si sa (it.ID vuoto).
		cv, err := q.CompletedVersionOfPage(ctx, pageID)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return 0, err
		}
		switch {
		case cv != nil:
			version = int(*cv)
		default:
			version = it.PageVersion
		}
	case !it.HasApprover && it.ID == "":
		// Pagina fuori dal piano, non controllata: vale l'ultima versione.
		version = it.PageVersion
	}
	return version, nil
}

// approvalOf riempie in chi ha approvato il testo: gli approvatori della pagina o, senza approvatori, chi ha completato il documento.
func approvalOf(ctx context.Context, q *docplansql.Queries, it Item, pageID string, byName *string, d *Doc) error {
	if it.HasApprover {
		names, err := q.ApprovedByNames(ctx, pageID)
		if err != nil {
			return err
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
		// Se la lettura fallisce il documento resta senza chi l'ha deciso, come prima.
		dec, _ := q.DecidedBy(ctx, it.ID)
		if dec.DisplayName != nil {
			d.ApprovedBy = append(d.ApprovedBy, *dec.DisplayName)
		}
		if dec.DecidedAt != nil {
			s := dec.DecidedAt.UTC().Format(time.RFC3339)
			d.ApprovedAt = &s
		}
	}
	return nil
}

// docOf aggiunge all'elemento il testo che vale: la versione approvata se il documento ha approvatori, altrimenti
// quella con cui l'autore l'ha completato (se completato). Il testo non approvato non esce nel fascicolo.
func (s *Service) docOf(ctx context.Context, tx pgx.Tx, actor engine.Actor, it Item) (*Doc, error) {
	q := docplansql.New(tx)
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
	version, err := s.docVersion(ctx, q, it, pg.ID)
	if err != nil {
		return nil, err
	}
	if version == 0 {
		return d, nil
	}
	// Il numero di versione sta nella colonna a 32 bit della pagina.
	pv, err := q.PageVersionText(ctx, docplansql.PageVersionTextParams{PageID: pg.ID, Version: int32(version)})
	if err != nil {
		return nil, err
	}
	at, byName, text := pv.ApprovedAt, pv.ApprovedBy, pv.Text
	d.Version, d.Text = version, text
	sum := sha256.Sum256([]byte(text))
	d.Sha256 = hex.EncodeToString(sum[:])
	if at != nil {
		s := at.UTC().Format(time.RFC3339)
		d.ApprovedAt = &s
	}
	if err := approvalOf(ctx, q, it, pg.ID, byName, d); err != nil {
		return nil, err
	}
	return d, nil
}

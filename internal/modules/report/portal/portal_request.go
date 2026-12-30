package portal

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/demand"
	"regia/internal/modules/report/core"
	"regia/internal/modules/report/internal/portalsql"
	"regia/internal/platform/sqlval"
)

// portalView raccoglie ciò che i passi di PortalRequest si passano: la richiesta, le fasi del suo percorso e la vista che si sta costruendo.
type portalView struct {
	s           *Service
	tx          pgx.Tx
	actor       engine.Actor
	el          *engine.Element
	q           *portalsql.Queries
	ps          *PortalSettings
	entries     []Entry
	out         *PortalRequest
	main        []string
	cur         int
	desc        map[string]string
	onlyDecides bool
}

// portalAccess dice se la richiesta è «sua» per il portale e se la può solo leggere o decidere; l'ordine delle letture decide quale errore esce.
func (s *Service) portalAccess(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element) (onlyDecides bool, myRole string, err error) {
	// Chi non può aprire richieste (il Lettore) non ha richieste «sue» nel portale, ma se deve decidere un passo
	// di approvazione la richiesta la apre comunque: sotto, solo dal lato di chi decide.
	portale := canPortal(actor)
	var mine bool
	q := portalsql.New(tx)
	if portale {
		if mine, err = q.IsMineInPortal(ctx, portalsql.IsMineInPortalParams{ElementID: el.ID, MemberID: actor.MemberID}); err != nil {
			return false, "", err
		}
	}
	// Sponsor e referente di business: la richiesta la leggono nel portale, di sola lettura come chi decide.
	if !mine && portale {
		if myRole, err = q.ReadOnlyRole(ctx, portalsql.ReadOnlyRoleParams{ElementID: el.ID, MemberID: actor.MemberID}); err != nil {
			return false, "", err
		}
		if myRole != "" {
			mine, onlyDecides = true, true
		}
	}
	// Anche chi deve decidere (o ha deciso) un passo di approvazione sulla richiesta, come lo sponsor che non
	// l'ha aperta, la apre dal portale: ci trova il riquadro «Tocca a te decidere», e
	// dopo la decisione la pagina non sparisce. Non ne guadagna altro: i passaggi di fase e la modifica
	// restano di chi l'ha aperta.
	if !mine {
		if mine, err = q.DecidesOnRequest(ctx, portalsql.DecidesOnRequestParams{ElementID: el.ID, MemberID: actor.MemberID}); err != nil {
			return false, "", err
		}
		if !mine {
			if !portale {
				return false, "", engine.ErrForbidden
			}
			return false, "", engine.ErrNotFound
		}
		onlyDecides = true
	}
	return onlyDecides, myRole, nil
}

// PortalRequest legge la richiesta come la vede chi l'ha aperta, un passo alla volta nello stesso ordine di letture.
func (s *Service) PortalRequest(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) (*PortalRequest, error) {
	el, err := s.Eng.Get(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	onlyDecides, myRole, err := s.portalAccess(ctx, tx, actor, el)
	if err != nil {
		return nil, err
	}
	v := &portalView{s: s, tx: tx, actor: actor, el: el, q: portalsql.New(tx), onlyDecides: onlyDecides}
	if err := v.begin(ctx, myRole); err != nil {
		return nil, err
	}
	entered, err := phaseEntries(ctx, tx, el.ID)
	if err != nil {
		return nil, err
	}
	if len(v.main) > 0 {
		if _, ok := entered[v.main[0]]; !ok {
			entered[v.main[0]] = el.CreatedAt
		}
	}
	stoppedAt, err := v.conclusion(ctx, actor, entered)
	if err != nil {
		return nil, err
	}
	// Il progetto nato dalla richiesta: chi la segue dal portale ne vede l'avanzamento senza aprirlo.
	if el.TypeKey == core.RequestType {
		if v.out.Project, err = s.portalProject(ctx, tx, el.ID); err != nil {
			return nil, err
		}
	}
	v.buildPath(entered, stoppedAt)
	v.buildNextStep()
	if err := v.followers(ctx); err != nil {
		return nil, err
	}
	if err := v.requesterData(ctx); err != nil {
		return nil, err
	}
	if err := v.actions(ctx); err != nil {
		return nil, err
	}
	if err := v.tail(ctx); err != nil {
		return nil, err
	}
	if onlyDecides {
		return v.out, nil
	}
	if v.out.Edit, err = s.portalEdit(ctx, tx, actor, el); err != nil {
		return nil, err
	}
	return v.out, nil
}

// begin carica impostazioni e fasi del percorso e apre la vista con il testo della fase corrente.
func (v *portalView) begin(ctx context.Context, myRole string) (err error) {
	el := v.el
	if v.ps, v.entries, err = v.s.loadPortal(ctx, v.tx); err != nil {
		return err
	}
	v.out = &PortalRequest{ID: el.ID, Key: el.Key, Title: el.Title, Description: el.BodyText, TypeName: el.TypeName,
		Phase: el.State, Category: el.StateCategory, CreatedAt: el.CreatedAt, UpdatedAt: el.UpdatedAt,
		Path: []PathStep{}, FollowedBy: []Person{}, Data: []LabelValue{}, Actions: []Action{}, Asks: []DocAsk{}, Clarifications: []Clarification{}, MyRole: myRole}
	phases, _, err := v.s.Eng.Phases(ctx, v.tx, el)
	if err != nil {
		return err
	}
	v.desc = map[string]string{}
	if el.ProcessVersionID != nil {
		if v.desc, err = versionDescriptions(ctx, v.tx, *el.ProcessVersionID); err != nil {
			return err
		}
	}
	v.out.Text = plainText(v.ps, el.State, v.desc[el.State])
	// Chi legge una bozza senza averla aperta (sponsor, referente) non può modificarla né inviarla.
	if v.onlyDecides && v.out.Text == defaultPhaseTexts["Bozza"] {
		v.out.Text = draftReadOnly
	}
	for _, p := range phases {
		if !p.OffPath {
			v.main = append(v.main, p.Name)
		}
	}
	v.cur = slices.Index(v.main, el.State)
	return nil
}

// conclusion legge come è finita una richiesta conclusa o respinta e restituisce la fase in cui si è fermata (-1 se non vale).
func (v *portalView) conclusion(ctx context.Context, actor engine.Actor, entered map[string]time.Time) (stoppedAt int, err error) {
	el, out, main := v.el, v.out, v.main
	stoppedAt = -1
	if el.StateCategory != "done" && el.StateCategory != "cancelled" {
		return stoppedAt, nil
	}
	if out.Outcome, err = lastOutcome(ctx, v.tx, el); err != nil {
		return -1, err
	}
	if v.cur < 0 && out.Outcome != nil && el.StateCategory == "cancelled" {
		stoppedAt = slices.Index(main, out.Outcome.From)
		// Respinta da una fase fuori percorso («Da ridecidere»): si è fermata nell'ultima fase del percorso in cui è
		// entrata. È quella che si dice, perché la lista dei passi non ha l'altra.
		if stoppedAt < 0 {
			for i, name := range main {
				if at, ok := entered[name]; ok && (stoppedAt < 0 || !at.Before(entered[main[stoppedAt]])) {
					stoppedAt = i
				}
			}
			if stoppedAt >= 0 {
				out.Outcome.From = main[stoppedAt]
			}
		}
	}
	if el.StateCategory == "done" {
		if out.Delivered, err = deliveredOf(ctx, v.tx, el.ID); err != nil {
			return -1, err
		}
	}
	if el.StateCategory == "cancelled" {
		if out.ContinuesIn, err = continuesIn(ctx, v.tx, actor, el, out.Outcome); err != nil {
			return -1, err
		}
	}
	return stoppedAt, nil
}

// buildPath segna ogni passo del percorso come fatto, corrente, fermato o da fare, con la data in cui è entrato.
func (v *portalView) buildPath(entered map[string]time.Time, stoppedAt int) {
	main, cur, out := v.main, v.cur, v.out
	for i, name := range main {
		st := "todo"
		switch {
		case cur >= 0 && i < cur, stoppedAt >= 0 && i < stoppedAt:
			st = "done"
		case i == cur:
			st = "current"
		case i == stoppedAt:
			st = "stopped"
		}
		step := PathStep{Name: name, State: st}
		switch st {
		case "done":
			// Il passo è fatto quando entra il successivo; se è stato saltato vale quando è entrato lui.
			at, ok := entered[name]
			if i+1 < len(main) {
				if nx, has := entered[main[i+1]]; has && (!ok || nx.After(at)) {
					at, ok = nx, true
				}
			}
			if ok {
				step.At = &at
			}
		case "current":
			if at, ok := entered[name]; ok {
				step.At = &at
			}
		case "stopped":
			at := out.Outcome.At
			step.At = &at
		}
		out.Path = append(out.Path, step)
	}
}

// buildNextStep scrive in parole semplici che cosa succede alla richiesta dopo la fase corrente.
func (v *portalView) buildNextStep() {
	el, out, main, cur := v.el, v.out, v.main, v.cur
	switch {
	case el.StateCategory == "done" || el.StateCategory == "cancelled":
		out.NextStep = "Nessuno: la richiesta è conclusa."
	// «Inviala» vale per la richiesta del richiedente; per un progetto (o altro) si dice la fase che viene
	// e cosa vi succede, come per le fasi successive.
	case cur == 0 && el.StateCategory == "todo" && len(main) > 1 && el.TypeKey == core.RequestType:
		if v.onlyDecides {
			out.NextStep = "Quando è completa, la invierà chi l'ha aperta: passerà a «" + portalPhaseName(main[1]) + "»."
		} else {
			out.NextStep = "Quando è completa, inviala: passerà a «" + portalPhaseName(main[1]) + "»."
		}
	case cur >= 0 && cur+1 < len(main):
		nx := main[cur+1]
		t := plainText(v.ps, nx, v.desc[nx])
		nxName := portalPhaseName(nx)
		if rest, ok := strings.CutPrefix(t, afterApproval); ok || strings.EqualFold(main[cur], "Approvazione") {
			// Finché la decisione non c'è, la richiesta non è approvata: il passo che viene vale «se viene approvata».
			if ok {
				t = rest
			}
			out.NextStep = "Se viene approvata, passa a «" + nxName + "»"
			if t != "" {
				out.NextStep += ": " + strings.TrimSuffix(lowerFirst(t), ".") + "."
			} else {
				out.NextStep += "."
			}
		} else {
			out.NextStep = "«" + nxName + "»"
			if t != "" {
				out.NextStep += ": " + strings.TrimSuffix(lowerFirst(t), ".") + "."
			}
		}
	case cur < 0:
		out.NextStep = "Ti avviseremo quando la richiesta riprende."
	}
}

// followers elenca chi segue la richiesta: demand manager, project manager, PMO (persone o gruppi).
func (v *portalView) followers(ctx context.Context) error {
	followers, err := v.q.Followers(ctx, v.el.ID)
	if err != nil {
		return err
	}
	for _, f := range followers {
		if f.Name == "" {
			continue
		}
		group := sqlval.Deref(f.GroupID)
		p := Person{Role: f.Role, Name: f.Name, Contacts: []Contact{}, Group: group != ""}
		if group != "" {
			// Di un gruppo si indicano alcune persone da cui farsi rispondere («chi chiamo?»).
			if p.Contacts, err = groupContacts(ctx, v.tx, group, 3); err != nil {
				return err
			}
		} else {
			p.Contacts = []Contact{{Name: f.Name, Email: f.Email}}
		}
		v.out.FollowedBy = append(v.out.FollowedBy, p)
	}
	return nil
}

// offeredFormFields elenca i campi del processo che un modulo del catalogo chiede al richiedente.
func offeredFormFields(entries []Entry, typeKey string) map[string]bool {
	// Con le voci del catalogo salvate, il richiedente rivede solo i campi che un modulo gli chiede: gli altri
	// (tipo di intervento, programma, stream…) li scrive chi lavora la richiesta.
	offered := map[string]bool{}
	for _, e := range entries {
		if e.Type != typeKey {
			continue
		}
		for _, st := range e.Form.Steps {
			for _, f := range st.Fields {
				if !f.Std {
					offered[f.Key] = true
				}
			}
		}
	}
	return offered
}

// fieldsWrittenByOthers elenca i campi scritti solo da chi lavora la richiesta, non da chi l'ha aperta.
func (v *portalView) fieldsWrittenByOthers(ctx context.Context) (map[string]bool, error) {
	// Se un campo era vuoto e la prima persona a scriverlo non è chi l'ha aperta (e chi l'ha aperta non lo ha mai
	// toccato), il valore è di chi la segue, non suo.
	byOthers := map[string]bool{}
	written, err := v.q.FieldsWrittenByOthers(ctx, portalsql.FieldsWrittenByOthersParams{ElementID: v.el.ID, ReporterID: v.el.ReporterID})
	if err != nil {
		return nil, err
	}
	for _, fk := range written {
		byOthers[strings.TrimPrefix(sqlval.Deref(fk), "fields.")] = true
	}
	return byOthers, nil
}

// requesterData riporta i dati inseriti dal richiedente (solo i campi che il portale gli mostra).
func (v *portalView) requesterData(ctx context.Context) error {
	el, out := v.el, v.out
	var pt *PortalType
	for i := range v.ps.Types {
		if v.ps.Types[i].Type == el.TypeKey {
			pt = &v.ps.Types[i]
		}
	}
	if pt == nil {
		return nil
	}
	if el.TypeKey == core.RequestType {
		if err := v.s.standardValues(ctx, v.tx, el.ID, pt.Standard, &out.Data); err != nil {
			return err
		}
	}
	views, err := v.s.Eng.FieldViews(ctx, v.tx, el)
	if err != nil {
		return err
	}
	offered := offeredFormFields(v.entries, el.TypeKey)
	byOthers, err := v.fieldsWrittenByOthers(ctx)
	if err != nil {
		return err
	}
	for _, key := range pt.Fields {
		if len(v.entries) > 0 && !offered[key] {
			continue
		}
		if byOthers[key] {
			continue
		}
		for _, f := range views {
			// Nel portale solo ciò che serve a chi chiede: non il canale (lo compila il portale) né i campi che
			// il processo chiede più avanti a chi la segue (classificazione, piano di rilascio…).
			if internalField(f) {
				continue
			}
			if f.Key == key && f.Visible && f.Value != nil {
				out.Data = append(out.Data, LabelValue{Label: f.Name, Value: fieldText(f)})
			}
		}
	}
	return nil
}

// actions elenca i passaggi che il richiedente può fare da qui (inviare la bozza, ritirarla) e il sollecito.
func (v *portalView) actions(ctx context.Context) (err error) {
	el, out := v.el, v.out
	var trs []engine.TransitionView
	if !v.onlyDecides {
		if trs, err = v.s.Eng.Available(ctx, v.tx, v.actor, el); err != nil {
			return err
		}
	}
	// «Non mi serve più»: sempre presente finché la richiesta è aperta; ritira subito dove il processo lo
	// lascia fare, altrimenti chiede la chiusura. I passaggi verso una fase annullata escono dall'elenco.
	if !v.onlyDecides && canPortal(v.actor) {
		if out.Withdraw, trs, err = v.s.withdrawInfo(ctx, v.tx, el, trs); err != nil {
			return err
		}
	}
	for _, t := range trs {
		a := Action{To: t.To, Label: t.Label, CommentRequired: t.CommentRequired}
		if len(t.Blocked) > 0 {
			a.Blocked = strings.Join(t.Blocked, "; ")
		}
		a.Missing = t.Missing
		for _, g := range t.Gates {
			if !g.Passed && a.Blocked == "" {
				a.Blocked = g.Message
			}
		}
		out.Actions = append(out.Actions, a)
	}
	if !v.onlyDecides && canPortal(v.actor) && el.TypeKey == core.RequestType && el.StateCategory != "done" && el.StateCategory != "cancelled" &&
		!(v.cur == 0 && el.StateCategory == "todo") {
		if out.Nudge, err = nudgeInfo(ctx, v.tx, v.actor, el.ID); err != nil {
			return err
		}
	}
	return nil
}

// tail aggiunge ritorni, chiarimenti, documenti richiesti e la nota sullo sponsor, in questo ordine di letture.
func (v *portalView) tail(ctx context.Context) (err error) {
	el, out := v.el, v.out
	if out.Returned, err = lastReturn(ctx, v.tx, v.actor, el); err != nil {
		return err
	}
	if out.Returned != nil && out.Returned.Kind == "back" && (v.cur != 0 || v.onlyDecides) {
		out.Returned.Kind = "outcome"
	}
	if out.Clarifications, err = clarifications(ctx, v.tx, el.ID); err != nil {
		return err
	}
	out.CanAnswer = !v.onlyDecides
	// Una richiesta conclusa o respinta non chiede più documenti a nessuno.
	if el.StateCategory != "done" && el.StateCategory != "cancelled" {
		if out.Asks, err = requestDocs(ctx, v.tx, v.actor, el.ID); err != nil {
			return err
		}
	}
	draft := v.cur == 0 && el.StateCategory == "todo" && len(v.main) > 1 && el.TypeKey == core.RequestType
	out.NextAsk = NextAsk(v.ps, v.main, v.cur, v.desc, out.Asks, el.StateCategory, draft, v.onlyDecides)
	if el.TypeKey == core.RequestType && el.StateCategory != "done" && el.StateCategory != "cancelled" {
		return v.sponsorNote(ctx)
	}
	return nil
}

// sponsorNote dice chi indicherà lo sponsor, finché manca: il demand manager che segue la richiesta, se c'è.
func (v *portalView) sponsorNote(ctx context.Context) error {
	sp, err := v.q.SponsorState(ctx, v.el.ID)
	if err != nil {
		return err
	}
	dm, dmGroup := sp.Manager, sp.ManagerGroup
	if !sp.HasSponsor {
		switch {
		case dm != "":
			v.out.SponsorNote = "Lo sponsor non è ancora indicato: lo indicherà " + dm + " (demand manager) durante la valutazione."
		case dmGroup != "":
			v.out.SponsorNote = "Lo sponsor non è ancora indicato: lo indicherà il gruppo «" + dmGroup + "» durante la valutazione."
		default:
			v.out.SponsorNote = "Lo sponsor non è ancora indicato: lo indicherà il demand manager durante la valutazione."
		}
	}
	return nil
}

// managerAbove è il responsabile da indicare come sponsor per l'unità, con lo stesso criterio delle richieste aperte
// senza portale; vuoto se non ce n'è.
func managerAbove(ctx context.Context, tx pgx.Tx, unit, skip string) (string, error) {
	mgr, err := demand.ManagerAbove(ctx, tx, unit, skip)
	if err != nil || mgr == nil {
		return "", err
	}
	return mgr.MemberID, nil
}

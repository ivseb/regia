package requirements

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/requirements/internal/reqsql"
	"regia/internal/platform/i18n"
	"regia/internal/platform/rbac"
	"regia/internal/platform/sqlval"
)

// Azioni in blocco sui requisiti di una richiesta, di un impatto, di un progetto o di un work package:
// «Accetta» (il requisito proposto passa ad accettato, con la transizione del suo processo), «Realizzato»
// (la cella aperta passa a «da verificare») e «Verifica» (bulk_verify.go). Ogni riga passa gli stessi controlli
// dell'azione singola; una sola risposta con i conteggi e gli esclusi col perché. La verifica in blocco dall'esito di un
// test di sicurezza è in verify_sectest.go.

// Motivi per cui una riga resta fuori (BulkLine.Reason).
const (
	SkipExcluded    = "excluded"     // la persona l'ha esclusa
	SkipSoD         = "sod"          // separazione dei compiti: ha realizzato la cella
	SkipNotVerifier = "not_verifier" // non è verificatore del requisito
	SkipForbidden   = "forbidden"    // non ha il permesso per questa riga
	SkipNotAllowed  = "not_allowed"  // il processo non prevede il passaggio, o il requisito non è nello stato giusto
	SkipFailed      = "failed"       // un controllo del passaggio non è superato
	SkipNeedsTest   = "needs_test"   // la chiude l'esito di un test di sicurezza
	SkipNeedsCheck  = "needs_check"  // la chiude un controllo automatico delle pipeline
)

// BulkLine è una riga della risposta: un requisito, con la cella (impatto o work package) quando c'è.
type BulkLine struct {
	Requirement string `json:"requirement"`
	Title       string `json:"title,omitempty"`
	Impact      string `json:"impact,omitempty"`
	Application string `json:"application,omitempty"`
	Reason      string `json:"reason,omitempty"`
	Detail      string `json:"detail,omitempty"`
	Finding     string `json:"finding,omitempty"`
}

// BulkApplicationCount è il conteggio per applicazione.
type BulkApplicationCount struct {
	Application string `json:"application"`
	Verified    int    `json:"verified"`
	Rejected    int    `json:"rejected"`
	Skipped     int    `json:"skipped"`
}

// BulkResult è l'esito di un'azione in blocco (o la sua anteprima).
type BulkResult struct {
	DryRun   bool       `json:"dry_run"`
	Action   string     `json:"action,omitempty"`
	Done     []BulkLine `json:"done"`
	Verified []BulkLine `json:"verified"`
	Rejected []BulkLine `json:"rejected"`
	Skipped  []BulkLine `json:"skipped"`
	// Counts: le chiavi dipendono dall'azione (done e requirements; verified, rejected e requirements), quindi resta una mappa.
	Counts       map[string]int         `json:"counts"`
	Applications []BulkApplicationCount `json:"applications"`
	Message      string                 `json:"message"`
	// ByAdmin: chi agisce amministra l'organizzazione e per qualche riga lo fa d'ufficio (serve la motivazione).
	ByAdmin bool `json:"by_admin,omitempty"`
}

func newBulkResult(dry bool, action string) *BulkResult {
	return &BulkResult{DryRun: dry, Action: action, Done: []BulkLine{}, Verified: []BulkLine{}, Rejected: []BulkLine{}, Skipped: []BulkLine{},
		Counts: map[string]int{}, Applications: []BulkApplicationCount{}}
}

// BulkFilter sceglie le righe.
type BulkFilter struct {
	Applications []string `json:"applications"`  // codice, chiave o id dell'applicazione
	WorkPackages []string `json:"work_packages"` // chiave di un work package (o di un impatto)
	Methods      []string `json:"methods"`       // metodo di verifica del requisito
	Stages       []string `json:"stages"`        // stadio del requisito
	// WithRequests: su un progetto, anche i requisiti rimasti sulle richieste da cui è nato.
	WithRequests bool `json:"with_requests"`
}

// BulkActionInput è un'azione in blocco.
type BulkActionInput struct {
	Action string     `json:"action"` // accept | ready | verify
	Filter BulkFilter `json:"filter"`
	Note   string     `json:"note"` // obbligatoria per verify: è l'evidenza
	Link   string     `json:"link"` // solo per verify: dove si vede la prova
	DryRun bool       `json:"dry_run"`
	// Exclude: chiavi di requisiti da lasciare fuori.
	Exclude []string `json:"exclude"`
}

// resolveIDs risolve le chiavi (o gli id) in id di elementi; app = applicazioni (anche per codice).
func (s *Service) resolveIDs(ctx context.Context, tx pgx.Tx, actor engine.Actor, refs []string, app bool) (map[string]bool, error) {
	out := map[string]bool{}
	for _, r := range refs {
		r = strings.TrimSpace(r)
		if r == "" {
			continue
		}
		var id string
		var err error
		if app {
			id, err = reqsql.New(tx).ResolveApplication(ctx, r)
			if errors.Is(err, pgx.ErrNoRows) {
				return nil, engine.NotFound("applications", "application", "l'applicazione %q non è nel catalogo", r)
			}
		} else {
			var el *engine.Element
			if el, err = s.eng.Get(ctx, tx, actor, r); err != nil {
				return nil, engine.NotFound("work_packages", "", "l'elemento %q non esiste", r)
			}
			id = el.ID
		}
		if err != nil {
			return nil, err
		}
		out[id] = true
	}
	return out, nil
}

// BulkAction applica «accept», «ready» o «verify» alle righe scelte dal filtro.
func (s *Service) BulkAction(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string, in BulkActionInput) (*BulkResult, error) {
	if !slices.Contains([]string{"accept", "ready", "verify"}, in.Action) {
		return nil, engine.InvalidValue("action", "l'azione è accept, ready oppure verify")
	}
	in.Note = strings.TrimSpace(in.Note)
	if len(in.Note) > 5000 {
		return nil, engine.InvalidCode("validation.note_too_long", "note", "nota troppo lunga")
	}
	el, err := s.eng.Get(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	sc, err := s.bulkScopeOf(ctx, tx, actor, el, in.Filter.WithRequests)
	if err != nil {
		return nil, err
	}
	where, args := sc.where()
	rows, err := s.loadCells(ctx, tx, where, args...)
	if err != nil {
		return nil, err
	}
	sel, err := s.selectBulkRows(ctx, tx, actor, in, rows, sc.target)
	if err != nil {
		return nil, err
	}
	excl := map[string]bool{}
	for _, k := range in.Exclude {
		excl[strings.ToUpper(strings.TrimSpace(k))] = true
	}
	run := &bulkRun{res: newBulkResult(in.DryRun, in.Action), lang: i18n.Lang(ctx), excl: excl}
	switch in.Action {
	case "accept":
		if err := s.bulkAccept(ctx, tx, actor, in, run, sel); err != nil {
			return nil, err
		}
	case "ready":
		if err := s.bulkReady(ctx, tx, actor, in, run, el, sel); err != nil {
			return nil, err
		}
	case "verify":
		if err := s.bulkVerify(ctx, tx, actor, in, run, el, sel); err != nil {
			return nil, err
		}
	}
	res := run.res
	res.ByAdmin = run.byAdmin
	res.Counts["done"], res.Counts["skipped"] = len(res.Done), len(res.Skipped)
	reqs := map[string]bool{}
	for _, l := range res.Done {
		reqs[l.Requirement] = true
	}
	res.Counts["requirements"] = len(reqs)
	res.Message = bulkMessage(run.lang, in.Action, in.DryRun, len(res.Done), len(res.Skipped))
	if !in.DryRun && len(res.Done) > 0 {
		if err := audited(ctx, tx, actor, "requirement.bulk_"+in.Action, "element", el.ID, bulkAudit{Done: len(res.Done), Skipped: len(res.Skipped), Note: in.Note}); err != nil {
			return nil, err
		}
		if err := engine.AddActivity(ctx, tx, el.ID, actor.MemberID, "requirement", "bulk_"+in.Action, bulkActivity{Done: len(res.Done), Skipped: len(res.Skipped)}, nil); err != nil {
			return nil, err
		}
	}
	return res, nil
}

// bulkMessages è la frase dell'esito di ogni azione («requirements.bulk.verify» è della verifica da un test).
var bulkMessages = map[string]string{"accept": "requirements.bulk.accept", "ready": "requirements.bulk.ready", "verify": "requirements.bulk.confirm"}

// bulkMessage è la frase dell'esito; ciò che resta fuori si nomina solo se c'è.
func bulkMessage(lang, action string, dry bool, done, skipped int) string {
	out := i18n.T(lang, bulkMessages[action]+boolWord(dry), i18n.P{"done": done})
	if skipped > 0 {
		out += i18n.T(lang, "requirements.bulk.left"+boolWord(dry), i18n.P{"skipped": skipped})
	}
	return out
}

// bulkRun tiene l'esito in costruzione di un'azione in blocco, con la lingua dei motivi e le righe escluse dalla persona.
type bulkRun struct {
	res     *BulkResult
	lang    string
	excl    map[string]bool
	byAdmin bool
}

// line compone la riga della risposta per una cella.
func (b *bulkRun) line(r cellRow, reason, detail string) BulkLine {
	return BulkLine{Requirement: r.ReqKey, Title: r.Title, Impact: r.ImpactKey, Application: r.Application, Reason: reason, Detail: detail}
}

// skip mette la riga tra quelle lasciate fuori, con il motivo tradotto.
func (b *bulkRun) skip(r cellRow, reason string) {
	b.res.Skipped = append(b.res.Skipped, b.line(r, reason, i18n.T(b.lang, "requirements.bulk.reason."+reason, nil)))
}

// bulkScope è il perimetro di un'azione in blocco: i requisiti del progetto o delle richieste (che non stanno già in un
// progetto) e, per un impatto o un work package, la sola cella a cui ci si limita.
type bulkScope struct {
	project  string
	requests []string
	target   string
}

// where è la condizione di loadCells, con i suoi argomenti: con un solo perimetro resta un'uguaglianza, che usa l'indice.
func (c bulkScope) where() (string, []any) {
	switch {
	case c.project == "":
		return "x.request_id = any($1::uuid[]) and x.project_id is null", []any{c.requests}
	case len(c.requests) == 0:
		return "x.project_id = $1", []any{c.project}
	}
	return "(x.project_id = $1 or (x.project_id is null and x.request_id = any($2::uuid[])))", []any{c.project, c.requests}
}

// bulkScopeOf dice quali requisiti riguarda l'elemento. withRequests vale per un progetto: anche i requisiti rimasti
// sulle richieste da cui è nato, tra quelle che chi agisce può leggere.
func (s *Service) bulkScopeOf(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, withRequests bool) (bulkScope, error) {
	c := bulkScope{requests: []string{}}
	switch el.TypeKey {
	case RequestType:
		c.requests = append(c.requests, el.ID)
	case ImpactType:
		c.requests, c.target = append(c.requests, sqlval.Deref(el.ParentID)), el.ID
	case WorkPackageType:
		c.project, c.target = sqlval.Deref(el.ParentID), el.ID
	case ProjectType:
		c.project = el.ID
		if !withRequests {
			return c, nil
		}
		ids, err := reqsql.New(tx).ProjectRequests(ctx, el.ID)
		if err != nil {
			return c, err
		}
		for _, id := range ids {
			_, err := s.eng.Get(ctx, tx, actor, id)
			if errors.Is(err, engine.ErrNotFound) || errors.Is(err, engine.ErrForbidden) {
				continue
			}
			if err != nil {
				return c, err
			}
			c.requests = append(c.requests, id)
		}
	default:
		return c, engine.InvalidCode("validation.requirements.matrix_element", "element", "la matrice dei requisiti è della richiesta, dell'impatto, del progetto o del work package")
	}
	return c, nil
}

// selectBulkRows risolve i filtri della persona e tiene le righe che li rispettano.
func (s *Service) selectBulkRows(ctx context.Context, tx pgx.Tx, actor engine.Actor, in BulkActionInput, rows []cellRow, scope string) ([]cellRow, error) {
	apps, err := s.resolveIDs(ctx, tx, actor, in.Filter.Applications, true)
	if err != nil {
		return nil, err
	}
	wps, err := s.resolveIDs(ctx, tx, actor, in.Filter.WorkPackages, false)
	if err != nil {
		return nil, err
	}
	var sel []cellRow
	for _, r := range rows {
		switch {
		case scope != "" && r.ImpactID != scope:
			continue
		case len(apps) > 0 && !apps[r.AppID]:
			continue
		case len(wps) > 0 && !wps[r.ImpactID]:
			continue
		case len(in.Filter.Methods) > 0 && !slices.Contains(in.Filter.Methods, r.Method):
			continue
		case len(in.Filter.Stages) > 0 && !slices.Contains(in.Filter.Stages, r.Stage):
			continue
		case r.hasCell() && !r.relevant():
			continue
		}
		sel = append(sel, r)
	}
	return sel, nil
}

// bulkAccept porta ad accettato i requisiti proposti, con la transizione del loro processo; in anteprima conta soltanto.
func (s *Service) bulkAccept(ctx context.Context, tx pgx.Tx, actor engine.Actor, in BulkActionInput, run *bulkRun, sel []cellRow) error {
	phase := ""
	seen := map[string]bool{}
	for _, r := range sel {
		if seen[r.ReqID] || r.Stage != StageProposed {
			continue
		}
		seen[r.ReqID] = true
		if run.excl[strings.ToUpper(r.ReqKey)] {
			run.skip(r, SkipExcluded)
			continue
		}
		req, err := s.eng.Get(ctx, tx, reader(actor.MemberID), r.ReqID)
		if err != nil {
			return err
		}
		if phase == "" || req.ProcessVersionID != nil {
			if phase, err = s.phaseFor(ctx, tx, req, ActionStage, StageAccepted); err != nil {
				return err
			}
		}
		if phase == "" {
			run.skip(r, SkipNotAllowed)
			continue
		}
		if in.DryRun {
			skipped, err := s.previewAccept(ctx, tx, actor, run, r, req, phase)
			if err != nil {
				return err
			}
			if skipped {
				continue
			}
		}
		if !in.DryRun {
			skipped, err := s.transitionAccepted(ctx, tx, actor, in, run, r, phase)
			if err != nil {
				return err
			}
			if skipped {
				continue
			}
		}
		run.res.Done = append(run.res.Done, run.line(r, "", ""))
	}
	return nil
}

// previewAccept dice in anteprima se la riga passerebbe (false) o resterebbe fuori (true), e segna se serve l'amministratore.
func (s *Service) previewAccept(ctx context.Context, tx pgx.Tx, actor engine.Actor, run *bulkRun, r cellRow, req *engine.Element, phase string) (bool, error) {
	st, err := s.acceptState(ctx, tx, actor, req, phase)
	if err != nil {
		return false, err
	}
	switch st {
	case "forbidden":
		run.skip(r, SkipForbidden)
		return true, nil
	case "failed":
		run.skip(r, SkipFailed)
		return true, nil
	case "admin":
		run.byAdmin = true
	}
	return false, nil
}

// transitionAccepted esegue il passaggio in un punto di salvataggio, così un rifiuto lascia fuori la sola riga (true) e non tutta l'azione.
func (s *Service) transitionAccepted(ctx context.Context, tx pgx.Tx, actor engine.Actor, in BulkActionInput, run *bulkRun, r cellRow, phase string) (bool, error) {
	sp, err := tx.Begin(ctx)
	if err != nil {
		return false, err
	}
	if _, err := s.eng.Transition(ctx, sp, actor, r.ReqID, phase, in.Note, engine.TransitionOpts{}); err != nil {
		_ = sp.Rollback(ctx)
		var ve *engine.ValidationError
		if errors.As(err, &ve) {
			run.res.Skipped = append(run.res.Skipped, run.line(r, SkipFailed, ve.Msg))
			return true, nil
		}
		if errors.Is(err, engine.ErrForbidden) {
			run.skip(r, SkipForbidden)
			return true, nil
		}
		return false, err
	}
	return false, sp.Commit(ctx)
}

// bulkReady porta a «da verificare» le celle aperte di cui la persona è responsabile o realizzatrice; in anteprima conta soltanto.
func (s *Service) bulkReady(ctx context.Context, tx pgx.Tx, actor engine.Actor, in BulkActionInput, run *bulkRun, el *engine.Element, sel []cellRow) error {
	today := s.today()
	var err error
	owners := map[string]bool{}
	impls := map[string]bool{}
	touched := map[string]bool{}
	for _, r := range sel {
		if !r.hasCell() {
			continue
		}
		if r.status(today) != "open" {
			continue
		}
		if run.excl[strings.ToUpper(r.ReqKey)] {
			run.skip(r, SkipExcluded)
			continue
		}
		if r.Stage == StageProposed {
			run.skip(r, SkipNotAllowed)
			continue
		}
		owner, seen := owners[r.ReqID]
		if !seen {
			if owner, err = engine.HasRole(ctx, tx, r.ReqID, actor.MemberID, []string{RoleOwner}); err != nil {
				return err
			}
			owners[r.ReqID] = owner
		}
		impl, seen := impls[r.ImpactID]
		if !seen {
			if impl, err = implementer(ctx, tx, r.ImpactID, actor.MemberID, nil); err != nil {
				return err
			}
			impls[r.ImpactID] = impl
		}
		if !owner && !impl && !actor.Has(rbac.ElementWrite) {
			run.skip(r, SkipForbidden)
			continue
		}
		if !in.DryRun {
			n, err := reqsql.New(tx).MarkOpenCellReady(ctx, reqsql.MarkOpenCellReadyParams{RequirementID: r.ReqID, ImpactID: r.ImpactID,
				ImplementedBy: sqlval.OptionalString(actor.MemberID), Note: in.Note})
			if err != nil {
				return err
			}
			if n == 0 {
				run.skip(r, SkipNotAllowed)
				continue
			}
			touched[r.ReqID] = true
		}
		run.res.Done = append(run.res.Done, run.line(r, "", ""))
	}
	if len(touched) == 0 {
		return nil
	}
	ids := slices.Sorted(maps.Keys(touched))
	for _, id := range ids {
		if err := s.syncPhase(ctx, tx, actor, id); err != nil {
			return err
		}
	}
	return notifyBulk(ctx, tx, actor, el, RoleVerifier, ids, nil, bulkNotice{Event: "bulk_ready", Count: len(ids)})
}

func boolWord(dry bool) string {
	if dry {
		return ".preview"
	}
	return ""
}

// acceptState dice, per l'anteprima, cosa succederebbe al passaggio «Accetta» di quel requisito: ok, admin (lo farebbe d'ufficio chi
// amministra, senza il ruolo), forbidden o failed (un controllo non è superato).
func (s *Service) acceptState(ctx context.Context, tx pgx.Tx, actor engine.Actor, req *engine.Element, phase string) (string, error) {
	av, err := s.eng.Available(ctx, tx, actor, req)
	if err != nil {
		return "", err
	}
	for _, v := range av {
		if strings.EqualFold(v.To, phase) {
			if len(v.Blocked) > 0 {
				return "failed", nil
			}
			return "ok", nil
		}
	}
	held, err := s.eng.Reserved(ctx, tx, actor, req)
	if err != nil {
		return "", err
	}
	for _, v := range held {
		if strings.EqualFold(v.To, phase) && v.Override {
			return "admin", nil
		}
	}
	return "forbidden", nil
}

func init() {
	i18n.Register(map[string]i18n.Msg{
		"requirements.bulk.accept":                       {It: "{done} requisiti accettati", En: "{done} requirements accepted"},
		"requirements.bulk.accept.preview":               {It: "Accetta {done} requisiti", En: "Accepts {done} requirements"},
		"requirements.bulk.ready":                        {It: "{done} requisiti segnati come realizzati", En: "{done} requirements marked as implemented"},
		"requirements.bulk.ready.preview":                {It: "Segna come realizzati {done} requisiti", En: "Marks {done} requirements as implemented"},
		"requirements.bulk.confirm":                      {It: "{done} verifiche registrate", En: "{done} verifications recorded"},
		"requirements.bulk.confirm.preview":              {It: "Registra {done} verifiche", En: "Records {done} verifications"},
		"requirements.bulk.left":                         {It: "; fuori: {skipped}", En: "; left out: {skipped}"},
		"requirements.bulk.left.preview":                 {It: "; restano fuori: {skipped}", En: "; staying out: {skipped}"},
		"requirements.bulk.reason.needs_test":            {It: "lo chiude l'esito di un test di sicurezza", En: "the outcome of a security test closes it"},
		"requirements.bulk.reason.needs_check":           {It: "lo chiude il controllo automatico delle pipeline", En: "the automatic check of the pipelines closes it"},
		"requirements.bulk.reason.excluded":              {It: "esclusa da te", En: "excluded by you"},
		"requirements.bulk.reason.sod":                   {It: "separazione dei compiti: la cella l'hai realizzata tu o il tuo team", En: "segregation of duties: you or your team implemented the cell"},
		"requirements.bulk.reason.not_verifier":          {It: "non sei verificatore del requisito", En: "you are not a verifier of the requirement"},
		"requirements.bulk.reason.forbidden":             {It: "non hai il permesso per questa riga", En: "you are not allowed to act on this row"},
		"requirements.bulk.reason.not_allowed":           {It: "il requisito non è nello stato giusto o il processo non prevede il passaggio", En: "the requirement is not in the right state or the process does not allow the step"},
		"requirements.bulk.reason.failed":                {It: "un controllo del passaggio non è superato", En: "a check of the step is not satisfied"},
		"requirements.bulk.verify":                       {It: "Chiusi {verified} requisiti su {apps}; {rejected} restano aperti per i rilievi del test; {skipped} lasciati fuori", En: "{verified} requirements closed on {apps}; {rejected} stay open because of the test findings; {skipped} left out"},
		"requirements.bulk.verify.preview":               {It: "Chiude {verified} requisiti su {apps}; {rejected} restano aperti per i rilievi del test; {skipped} restano fuori", En: "Closes {verified} requirements on {apps}; {rejected} stay open because of the test findings; {skipped} stay out"},
		"requirements.bulk.verify.preview.refs":          {It: "Chiude {verified} requisiti su {apps}; {rejected} restano aperti per {findings}; {skipped} restano fuori", En: "Closes {verified} requirements on {apps}; {rejected} stay open because of {findings}; {skipped} stay out"},
		"requirements.bulk.verify.refs":                  {It: "Chiusi {verified} requisiti su {apps}; {rejected} restano aperti per {findings}; {skipped} lasciati fuori", En: "{verified} requirements closed on {apps}; {rejected} stay open because of {findings}; {skipped} left out"},
		"requirements.bulk.verify.note":                  {It: "Verificato {test} (esito: {outcome})", En: "Verified {test} (outcome: {outcome})"},
		"requirements.bulk.verify.note.rejected":         {It: "Respinto {test}: {finding} aperto", En: "Rejected {test}: {finding} is open"},
		"requirements.bulk.verify.realized":              {It: "Realizzazione provata {test}", En: "Implementation proved {test}"},
		"requirements.bulk.and":                          {It: " e ", En: " and "},
		"sectest.kind.pentest.of":                        {It: "dal pentest", En: "by the penetration test"},
		"sectest.kind.dast.of":                           {It: "dal DAST", En: "by the DAST"},
		"sectest.kind.code_review.of":                    {It: "dalla revisione del codice", En: "by the code review"},
		"sectest.kind.audit.of":                          {It: "dall'audit di sicurezza", En: "by the security audit"},
		"requirements.bulk.outcome.passed":               {It: "superato", En: "passed"},
		"requirements.bulk.outcome.passed_with_findings": {It: "superato con rilievi", En: "passed with findings"},
		"requirements.bulk.outcome.failed":               {It: "non superato", En: "failed"},
	})
}

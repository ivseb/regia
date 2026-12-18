package requirements

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/platform/i18n"
	"regia/internal/platform/rbac"
	"regia/internal/platform/sqlval"
)

// Azioni in blocco sui requisiti di una richiesta, di un impatto, di un progetto o di un work package:
// «Accetta» (il requisito proposto passa ad accettato, con la transizione del suo processo) e «Realizzato»
// (la cella aperta passa a «da verificare»). Ogni riga passa gli stessi controlli dell'azione singola; una sola
// risposta con i conteggi e gli esclusi col perché. La verifica in blocco dall'esito di un test di sicurezza è
// in verify_sectest.go.

// Motivi per cui una riga resta fuori (BulkLine.Reason).
const (
	SkipExcluded    = "excluded"     // la persona l'ha esclusa
	SkipSoD         = "sod"          // separazione dei compiti: ha realizzato la cella
	SkipNotVerifier = "not_verifier" // non è verificatore del requisito
	SkipForbidden   = "forbidden"    // non ha il permesso per questa riga
	SkipNotAllowed  = "not_allowed"  // il processo non prevede il passaggio, o il requisito non è nello stato giusto
	SkipFailed      = "failed"       // un controllo del passaggio non è superato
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
	DryRun       bool                   `json:"dry_run"`
	Action       string                 `json:"action,omitempty"`
	Done         []BulkLine             `json:"done"`
	Verified     []BulkLine             `json:"verified"`
	Rejected     []BulkLine             `json:"rejected"`
	Skipped      []BulkLine             `json:"skipped"`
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
}

// BulkActionInput è un'azione in blocco.
type BulkActionInput struct {
	Action string     `json:"action"` // accept | ready
	Filter BulkFilter `json:"filter"`
	Note   string     `json:"note"`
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
			err = tx.QueryRow(ctx, `select e.id::text from elements e join ext_application a on a.tenant_id = e.tenant_id and a.element_id = e.id
				where e.deleted_at is null and (lower(a.code) = lower($1) or e.id = element_ref_id($1) or e.id::text = $1) limit 1`, r).Scan(&id)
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

// BulkAction applica «accept» o «ready» alle righe scelte dal filtro.
func (s *Service) BulkAction(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string, in BulkActionInput) (*BulkResult, error) {
	if in.Action != "accept" && in.Action != "ready" {
		return nil, engine.InvalidValue("action", "l'azione è accept oppure ready")
	}
	in.Note = strings.TrimSpace(in.Note)
	if len(in.Note) > 5000 {
		return nil, engine.InvalidCode("validation.note_too_long", "note", "nota troppo lunga")
	}
	el, err := s.eng.Get(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	var scope, where string
	var args []any
	switch el.TypeKey {
	case RequestType:
		where, args = "x.request_id = $1 and x.project_id is null", []any{el.ID}
	case ProjectType:
		where, args = "x.project_id = $1", []any{el.ID}
	case ImpactType:
		where, args, scope = "x.request_id = $1 and x.project_id is null", []any{sqlval.Deref(el.ParentID)}, el.ID
	case WorkPackageType:
		where, args, scope = "x.project_id = $1", []any{sqlval.Deref(el.ParentID)}, el.ID
	default:
		return nil, engine.InvalidCode("validation.requirements.matrix_element", "element", "la matrice dei requisiti è della richiesta, dell'impatto, del progetto o del work package")
	}
	rows, err := s.loadCells(ctx, tx, where, args...)
	if err != nil {
		return nil, err
	}
	apps, err := s.resolveIDs(ctx, tx, actor, in.Filter.Applications, true)
	if err != nil {
		return nil, err
	}
	wps, err := s.resolveIDs(ctx, tx, actor, in.Filter.WorkPackages, false)
	if err != nil {
		return nil, err
	}
	excl := map[string]bool{}
	for _, k := range in.Exclude {
		excl[strings.ToUpper(strings.TrimSpace(k))] = true
	}
	today := s.today()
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
	res := newBulkResult(in.DryRun, in.Action)
	line := func(r cellRow, reason, detail string) BulkLine {
		return BulkLine{Requirement: r.ReqKey, Title: r.Title, Impact: r.ImpactKey, Application: r.Application, Reason: reason, Detail: detail}
	}
	lang := i18n.Lang(ctx)
	skip := func(r cellRow, reason string) {
		res.Skipped = append(res.Skipped, line(r, reason, i18n.T(lang, "requirements.bulk.reason."+reason, nil)))
	}
	byAdmin := false
	switch in.Action {
	case "accept":
		phase := ""
		seen := map[string]bool{}
		for _, r := range sel {
			if seen[r.ReqID] || r.Stage != StageProposed {
				continue
			}
			seen[r.ReqID] = true
			if excl[strings.ToUpper(r.ReqKey)] {
				skip(r, SkipExcluded)
				continue
			}
			req, err := s.eng.Get(ctx, tx, reader(actor.MemberID), r.ReqID)
			if err != nil {
				return nil, err
			}
			if phase == "" || req.ProcessVersionID != nil {
				if phase, err = s.phaseFor(ctx, tx, req, ActionStage, StageAccepted); err != nil {
					return nil, err
				}
			}
			if phase == "" {
				skip(r, SkipNotAllowed)
				continue
			}
			if in.DryRun {
				st, err := s.acceptState(ctx, tx, actor, req, phase)
				if err != nil {
					return nil, err
				}
				switch st {
				case "forbidden":
					skip(r, SkipForbidden)
					continue
				case "failed":
					skip(r, SkipFailed)
					continue
				case "admin":
					byAdmin = true
				}
			}
			if !in.DryRun {
				sp, err := tx.Begin(ctx)
				if err != nil {
					return nil, err
				}
				if _, err := s.eng.Transition(ctx, sp, actor, r.ReqID, phase, in.Note, engine.TransitionOpts{}); err != nil {
					_ = sp.Rollback(ctx)
					var ve *engine.ValidationError
					if errors.As(err, &ve) {
						res.Skipped = append(res.Skipped, line(r, SkipFailed, ve.Msg))
						continue
					}
					if errors.Is(err, engine.ErrForbidden) {
						skip(r, SkipForbidden)
						continue
					}
					return nil, err
				}
				if err := sp.Commit(ctx); err != nil {
					return nil, err
				}
			}
			res.Done = append(res.Done, line(r, "", ""))
		}
	case "ready":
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
			if excl[strings.ToUpper(r.ReqKey)] {
				skip(r, SkipExcluded)
				continue
			}
			if r.Stage == StageProposed {
				skip(r, SkipNotAllowed)
				continue
			}
			owner, seen := owners[r.ReqID]
			if !seen {
				if owner, err = engine.HasRole(ctx, tx, r.ReqID, actor.MemberID, []string{RoleOwner}); err != nil {
					return nil, err
				}
				owners[r.ReqID] = owner
			}
			impl, seen := impls[r.ImpactID]
			if !seen {
				if impl, err = implementer(ctx, tx, r.ImpactID, actor.MemberID, nil); err != nil {
					return nil, err
				}
				impls[r.ImpactID] = impl
			}
			if !owner && !impl && !actor.Has(rbac.ElementWrite) {
				skip(r, SkipForbidden)
				continue
			}
			if !in.DryRun {
				tag, err := tx.Exec(ctx, `update applicability set progress = 'to_verify', implemented_by = $3, implemented_at = now(), implementation_note = $4, updated_at = now()
					where requirement_element_id = $1 and target_element_id = $2 and progress = 'open'`, r.ReqID, r.ImpactID, sqlval.Nullable(actor.MemberID), in.Note)
				if err != nil {
					return nil, err
				}
				if tag.RowsAffected() == 0 {
					skip(r, SkipNotAllowed)
					continue
				}
				touched[r.ReqID] = true
			}
			res.Done = append(res.Done, line(r, "", ""))
		}
		if !in.DryRun {
			for id := range touched {
				if err := s.syncPhase(ctx, tx, actor, id); err != nil {
					return nil, err
				}
			}
		}
	}
	res.ByAdmin = byAdmin
	res.Counts["done"], res.Counts["skipped"] = len(res.Done), len(res.Skipped)
	reqs := map[string]bool{}
	for _, l := range res.Done {
		reqs[l.Requirement] = true
	}
	res.Counts["requirements"] = len(reqs)
	res.Message = i18n.T(lang, "requirements.bulk."+in.Action+boolWord(in.DryRun), i18n.P{"done": len(res.Done), "skipped": len(res.Skipped)})
	if !in.DryRun && len(res.Done) > 0 {
		if err := audited(ctx, tx, actor, "requirement.bulk_"+in.Action, "element", el.ID, map[string]any{"done": len(res.Done), "skipped": len(res.Skipped), "note": in.Note}); err != nil {
			return nil, err
		}
		if err := engine.AddActivity(ctx, tx, el.ID, actor.MemberID, "requirement", "bulk_"+in.Action, map[string]any{"done": len(res.Done), "skipped": len(res.Skipped)}, nil); err != nil {
			return nil, err
		}
	}
	return res, nil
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
		"requirements.bulk.accept":                       {It: "{done} requisiti accettati, {skipped} lasciati fuori", En: "{done} requirements accepted, {skipped} left out"},
		"requirements.bulk.accept.preview":               {It: "Accetta {done} requisiti; {skipped} restano fuori", En: "Accepts {done} requirements; {skipped} stay out"},
		"requirements.bulk.ready":                        {It: "{done} celle segnate come realizzate, {skipped} lasciate fuori", En: "{done} cells marked as implemented, {skipped} left out"},
		"requirements.bulk.ready.preview":                {It: "Segna come realizzate {done} celle; {skipped} restano fuori", En: "Marks {done} cells as implemented; {skipped} stay out"},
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

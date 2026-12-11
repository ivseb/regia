package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/architecture"
	"regia/internal/modules/devsecops"
	"regia/internal/modules/finance"
	"regia/internal/modules/grc"
	"regia/internal/modules/requirements"
	"regia/internal/modules/risk"
	"regia/internal/platform/audit"
	"regia/internal/platform/auth"
	"regia/internal/platform/rbac"
)

// «Ripristina questi valori» (docs/sviluppo/torna-versione.md).
//
//	POST /api/v1/config-audit/{seq}/restore?dry=1   → anteprima: {changes, newer, ...}
//	POST /api/v1/config-audit/{seq}/restore         → riscrive i valori di PRIMA di quell'evento
//
// Le impostazioni non versionate scrivono nel registro il loro «prima» completo (`before` nel
// payload). Questo file è il registro dei ripristini: per ogni azione dice chi può farlo, come
// ricostruire l'input del salvataggio dal `before` e quale funzione di salvataggio chiamare.
// Regola d'oro: il ripristino chiama SEMPRE la funzione di salvataggio di sempre (motore o
// modulo), mai una scrittura diretta sulle tabelle: così permessi, validazioni, ricalcoli e
// l'eventuale approvazione a quattro occhi valgono anche qui.

// restoreOp è un ripristino pronto: i valori in vigore, quelli a cui si torna e come scriverli.
type restoreOp struct {
	current, target any
	apply           func(ctx context.Context) error
}

// restoreKind: una famiglia di impostazioni ripristinabili, legata all'azione dell'audit.
type restoreKind struct {
	action string
	// can: l'attore può modificare quell'impostazione (stessa regola della funzione di salvataggio).
	can func(ctx context.Context, tx pgx.Tx, a engine.Actor) (bool, error)
	// prepare costruisce l'operazione dal payload dell'evento; errNoBefore se il payload non ha il «prima».
	prepare func(ctx context.Context, tx pgx.Tx, a engine.Actor, ev auditEntry) (*restoreOp, error)
	// fourEyes: la voce dei quattro occhi che protegge la stessa impostazione (vuoto: nessuna). Il
	// ripristino passa allora da SubmitOrApply con la chiave data da fourEyesKey: chi non amministra
	// prepara una proposta, come quando salva dalla pagina.
	fourEyes    string
	fourEyesKey func(target any) string
}

var errNoBefore = engine.InvalidValue("seq", "questa modifica non si può ripristinare: nel registro non c'è il valore di prima")

// kindOf costruisce una famiglia da: un tipo di valori T, il permesso, come leggere i valori in
// vigore e la funzione di salvataggio di sempre.
func kindOf[T any](action string, can func(ctx context.Context, tx pgx.Tx, a engine.Actor) (bool, error),
	current func(ctx context.Context, tx pgx.Tx, a engine.Actor, ev auditEntry, target T) (T, error),
	save func(ctx context.Context, tx pgx.Tx, a engine.Actor, in T) error) restoreKind {
	return restoreKind{action: action, can: can, prepare: func(ctx context.Context, tx pgx.Tx, a engine.Actor, ev auditEntry) (*restoreOp, error) {
		raw, ok := ev.Payload["before"].(map[string]any)
		if !ok || len(raw) == 0 {
			return nil, errNoBefore
		}
		b, err := json.Marshal(raw)
		if err != nil {
			return nil, err
		}
		var target T
		if err := json.Unmarshal(b, &target); err != nil {
			return nil, errNoBefore
		}
		cur, err := current(ctx, tx, a, ev, target)
		if err != nil {
			return nil, err
		}
		return &restoreOp{current: cur, target: target, apply: func(ctx context.Context) error { return save(ctx, tx, a, target) }}, nil
	}}
}

func hasPerm(perm string) func(context.Context, pgx.Tx, engine.Actor) (bool, error) {
	return func(_ context.Context, _ pgx.Tx, a engine.Actor) (bool, error) { return a.Has(perm), nil }
}

// restoreKinds è il registro: azione dell'audit → famiglia. Chi aggiunge un salvataggio non
// versionato mette il suo `before` nel payload e una riga qui (e le etichette dei campi in
// web/src/i18n/*/configurazione-registro-ripristino.ts).
func (s *Server) restoreKinds() map[string]restoreKind {
	list := []restoreKind{
		kindOf("devsecops.vuln_policy",
			func(_ context.Context, _ pgx.Tx, a engine.Actor) (bool, error) { return devsecops.CanConfigure(a), nil },
			func(ctx context.Context, tx pgx.Tx, a engine.Actor, _ auditEntry, _ devsecops.VulnPolicy) (devsecops.VulnPolicy, error) {
				return s.dso.GetVulnPolicy(ctx, tx, a)
			},
			func(ctx context.Context, tx pgx.Tx, a engine.Actor, in devsecops.VulnPolicy) error {
				_, _, err := s.dso.SaveVulnPolicy(ctx, tx, a, in)
				return err
			}),
		kindOf("risk_matrix.save", hasPerm(rbac.RiskAdmin),
			func(ctx context.Context, tx pgx.Tx, _ engine.Actor, ev auditEntry, target risk.Matrix) (risk.Matrix, error) {
				all, err := s.risk.Matrices(ctx, tx)
				if err != nil {
					return risk.Matrix{}, err
				}
				for _, m := range all {
					if m.Key == target.Key {
						return *m, nil
					}
				}
				return risk.Matrix{}, engine.NotFound("key", "matrix", "la matrice %q non esiste più", target.Key)
			},
			func(ctx context.Context, tx pgx.Tx, a engine.Actor, in risk.Matrix) error {
				_, err := s.risk.SaveMatrix(ctx, tx, a, in)
				return err
			}),
		kindOf("risk_settings.update", hasPerm(rbac.RiskAdmin),
			func(ctx context.Context, tx pgx.Tx, _ engine.Actor, _ auditEntry, _ risk.Settings) (risk.Settings, error) {
				c, err := s.risk.CurrentSettings(ctx, tx)
				if err != nil {
					return risk.Settings{}, err
				}
				return *c, nil
			},
			func(ctx context.Context, tx pgx.Tx, a engine.Actor, in risk.Settings) error {
				_, err := s.risk.UpdateSettings(ctx, tx, a, in)
				return err
			}),
		kindOf("grc.settings.update", hasPerm(grc.PermAdmin),
			func(ctx context.Context, tx pgx.Tx, _ engine.Actor, _ auditEntry, _ grc.Settings) (grc.Settings, error) {
				c, err := s.grc.CurrentSettings(ctx, tx)
				if err != nil {
					return grc.Settings{}, err
				}
				return *c, nil
			},
			func(ctx context.Context, tx pgx.Tx, a engine.Actor, in grc.Settings) error {
				_, err := s.grc.UpdateSettings(ctx, tx, a, in)
				return err
			}),
		kindOf("requirement_settings.update",
			func(ctx context.Context, tx pgx.Tx, a engine.Actor) (bool, error) {
				return engine.CanConfigure(ctx, tx, a, engine.AreaRequirements, "", "")
			},
			func(ctx context.Context, tx pgx.Tx, _ engine.Actor, _ auditEntry, _ requirements.Settings) (requirements.Settings, error) {
				c, err := s.req.Settings(ctx, tx)
				if err != nil {
					return requirements.Settings{}, err
				}
				return *c, nil
			},
			func(ctx context.Context, tx pgx.Tx, a engine.Actor, in requirements.Settings) error {
				_, err := s.req.UpdateSettings(ctx, tx, a, in)
				return err
			}),
		kindOf("architecture.settings.update", hasPerm(architecture.PermWrite),
			func(ctx context.Context, tx pgx.Tx, a engine.Actor, _ auditEntry, _ architecture.Settings) (architecture.Settings, error) {
				c, err := s.arch.Settings(ctx, tx, a)
				if err != nil {
					return architecture.Settings{}, err
				}
				return *c, nil
			},
			func(ctx context.Context, tx pgx.Tx, a engine.Actor, in architecture.Settings) error {
				_, err := s.arch.UpdateSettings(ctx, tx, a, in)
				return err
			}),
		kindOf("finance.settings", hasPerm(rbac.FinanceWrite),
			func(ctx context.Context, tx pgx.Tx, _ engine.Actor, _ auditEntry, _ finance.Settings) (finance.Settings, error) {
				return finance.GetSettings(ctx, tx)
			},
			func(ctx context.Context, tx pgx.Tx, a engine.Actor, in finance.Settings) error {
				// Le impostazioni della finanza si salvano per campi: il «prima» li dà tutti.
				inp := finance.SettingsInput{PortfolioBasis: &in.PortfolioBasis, AlertThresholds: &in.AlertThresholds}
				if in.LaborCategoryID != nil {
					inp.LaborCategoryID = in.LaborCategoryID
				}
				if in.PortfolioFiscalYearID != nil {
					inp.PortfolioFiscalYearID = in.PortfolioFiscalYearID
				} else {
					inp.ClearPortfolio = true
				}
				_, err := s.fin.UpdateSettings(ctx, tx, a, inp)
				return err
			}),
	}
	for i := range list {
		if list[i].action == "risk_matrix.save" {
			list[i].fourEyes = vRiskMatrix
			list[i].fourEyesKey = func(target any) string { return target.(risk.Matrix).Key }
		}
	}
	out := make(map[string]restoreKind, len(list))
	for _, k := range list {
		out[k.action] = k
	}
	return out
}

// canRestore: l'evento è ripristinabile da quell'attore (famiglia nota, «prima» presente, permesso).
func (s *Server) canRestore(ctx context.Context, tx pgx.Tx, a engine.Actor, kinds map[string]restoreKind, ev auditEntry) bool {
	k, ok := kinds[ev.Action]
	if !ok {
		return false
	}
	if b, ok := ev.Payload["before"].(map[string]any); !ok || len(b) == 0 {
		return false
	}
	can, err := k.can(ctx, tx, a)
	return err == nil && can
}

// restorableSeqs: gli eventi della pagina che l'attore può ripristinare.
func (s *Server) restorableSeqs(ctx context.Context, tx pgx.Tx, a engine.Actor, entries []auditEntry) []int64 {
	kinds := s.restoreKinds()
	out := []int64{}
	for _, e := range entries {
		if s.canRestore(ctx, tx, a, kinds, e) {
			out = append(out, e.Seq)
		}
	}
	return out
}

func (s *Server) configRestoreRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/v1/config-audit/{seq}/restore", inTenant(s.configRestore))
}

// auditEventBySeq legge un evento dell'organizzazione attiva (audit_search_area filtra per
// tenant): un evento di un'altra organizzazione non si trova.
func auditEventBySeq(ctx context.Context, tx pgx.Tx, seq int64) (*auditEntry, error) {
	rows, err := tx.Query(ctx, "select * from audit_search_area($1, 1, null, null, null, null, null, null, null, null, null)", seq+1)
	if err != nil {
		return nil, err
	}
	list, err := pgx.CollectRows(rows, pgx.RowToStructByPos[auditEntry])
	if err != nil {
		return nil, err
	}
	if len(list) == 0 || list[0].Seq != seq {
		return nil, engine.ErrNotFound
	}
	return &list[0], nil
}

// newerEvents: quante modifiche della stessa impostazione sono venute dopo l'evento.
func newerEvents(ctx context.Context, tx pgx.Tx, ev auditEntry) (int, error) {
	rows, err := tx.Query(ctx, "select * from audit_search_area(null, 500, $1, null, $2::uuid, null, null, null, null, null, null)", ev.Action, ev.EntityID)
	if err != nil {
		return 0, err
	}
	list, err := pgx.CollectRows(rows, pgx.RowToStructByPos[auditEntry])
	if err != nil {
		return 0, err
	}
	n := 0
	for _, e := range list {
		if e.Seq > ev.Seq && e.Action == ev.Action && sameEntity(e.EntityID, ev.EntityID) {
			n++
		}
	}
	return n, nil
}

func sameEntity(a, b *string) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

// RestoreChange è un valore che cambia: il campo (percorso con i punti), com'è ora e com'è dopo.
type RestoreChange struct {
	Field string `json:"field"`
	From  string `json:"from"`
	To    string `json:"to"`
}

// Campi che non sono impostazioni: data dell'ultima modifica, identificativi, marcatori.
var restoreIgnored = map[string]bool{"updated_at": true, "updated_by": true, "id": true, "recomputed_at": true, "can_edit": true}

// diffValues confronta due valori (strutture Go) campo per campo, a foglie.
func diffValues(current, target any) ([]RestoreChange, error) {
	a, err := flattenValue(current)
	if err != nil {
		return nil, err
	}
	b, err := flattenValue(target)
	if err != nil {
		return nil, err
	}
	keys := map[string]bool{}
	for k := range a {
		keys[k] = true
	}
	for k := range b {
		keys[k] = true
	}
	sorted := make([]string, 0, len(keys))
	for k := range keys {
		sorted = append(sorted, k)
	}
	sort.Strings(sorted)
	out := []RestoreChange{}
	for _, k := range sorted {
		if a[k] != b[k] {
			out = append(out, RestoreChange{Field: k, From: a[k], To: b[k]})
		}
	}
	return out, nil
}

func flattenValue(v any) (map[string]string, error) {
	raw, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	var g any
	if err := json.Unmarshal(raw, &g); err != nil {
		return nil, err
	}
	out := map[string]string{}
	flatten("", g, out)
	return out, nil
}

func flatten(prefix string, v any, out map[string]string) {
	join := func(k string) string {
		if prefix == "" {
			return k
		}
		return prefix + "." + k
	}
	switch x := v.(type) {
	case map[string]any:
		for k, y := range x {
			if restoreIgnored[k] {
				continue
			}
			flatten(join(k), y, out)
		}
	case []any:
		scalar := true
		for _, y := range x {
			switch y.(type) {
			case map[string]any, []any:
				scalar = false
			}
		}
		if scalar {
			parts := make([]string, len(x))
			for i, y := range x {
				parts[i] = scalarText(y)
			}
			out[prefix] = strings.Join(parts, ", ")
			return
		}
		for i, y := range x {
			flatten(join(strconv.Itoa(i)), y, out)
		}
	default:
		out[prefix] = scalarText(v)
	}
}

func scalarText(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return x
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	case bool:
		return strconv.FormatBool(x)
	}
	return fmt.Sprint(v)
}

func (s *Server) configRestore(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	seq, err := strconv.ParseInt(r.PathValue("seq"), 10, 64)
	if err != nil || seq < 1 {
		writeProblem(w, r, http.StatusBadRequest, "request.invalid_param", "seq non valido")
		return
	}
	dry := r.URL.Query().Get("dry") == "1"
	if dry {
		// È un'anteprima: nulla cambia, non si avvisano le pagine aperte (events.go).
		quiet(r)
	}
	tenantJSON(s, w, r, p, dry, http.StatusOK, func(tx pgx.Tx) (any, error) {
		ctx := r.Context()
		a := actorOf(r, p)
		ev, err := auditEventBySeq(ctx, tx, seq)
		if err != nil {
			return nil, err
		}
		k, ok := s.restoreKinds()[ev.Action]
		if !ok {
			return nil, engine.InvalidValue("seq", "questa modifica non si può ripristinare")
		}
		can, err := k.can(ctx, tx, a)
		if err != nil {
			return nil, err
		}
		if !can {
			return nil, engine.ErrForbidden
		}
		op, err := k.prepare(ctx, tx, a, *ev)
		if err != nil {
			return nil, err
		}
		changes, err := diffValues(op.current, op.target)
		if err != nil {
			return nil, err
		}
		newer, err := newerEvents(ctx, tx, *ev)
		if err != nil {
			return nil, err
		}
		res := map[string]any{"seq": ev.Seq, "action": ev.Action, "at": ev.At, "area": audit.AreaOf(ev.Action, ev.EntityType),
			"changes": changes, "newer": newer, "restored": false}
		if dry {
			return res, nil
		}
		if len(changes) == 0 {
			return nil, engine.InvalidValue("seq", "i valori sono già quelli di prima: non c'è niente da ripristinare")
		}
		// La funzione di salvataggio scrive il suo evento di sempre; `restored_from_seq` lo lega all'originale.
		ctx = audit.WithExtra(ctx, "restored_from_seq", ev.Seq)
		if k.fourEyes != "" {
			// Impostazione sensibile: stessa strada del salvataggio dalla pagina (quattro occhi).
			sub, err := s.fe.SubmitOrApply(ctx, tx, a, k.fourEyes, k.fourEyesKey(op.target), op.target)
			if err != nil {
				return nil, err
			}
			if sub.ProposalID != "" {
				res["proposed"], res["proposal_id"] = true, sub.ProposalID
				return res, nil
			}
			res["restored"] = true
			return res, nil
		}
		if err := op.apply(ctx); err != nil {
			return nil, err
		}
		res["restored"] = true
		return res, nil
	})
}

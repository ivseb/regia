package approval

import (
	"context"
	"encoding/json"
	"slices"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/approval/internal/policysql"
	"regia/internal/platform/rbac"
	"regia/internal/platform/sqlval"
)

// Route contiene i destinatari nell'ordine stabilito dalla regola applicabile.
type Route struct {
	Limit   *int64        `json:"limit,omitempty"`
	Entries []Destination `json:"entries"`
	Gap     bool          `json:"gap"`
	// Automatic: la regola applicabile non chiede firme (Rule.Automatic); l'elenco è vuoto per scelta.
	Automatic bool `json:"automatic,omitempty"`
}

// Destination è una riga del percorso di approvazione mostrato in anteprima: il passo (da 1), chi decide (Names, più i Substitutes in servizio) e se la riga è scoperta (Gap: nessuno può firmare, anche per la separazione dei compiti).
type Destination struct {
	Independent  bool     `json:"independent,omitempty"`
	Contributors int      `json:"contributors,omitempty"`
	Role         string   `json:"role,omitempty"`
	Step         int      `json:"step"`
	Kind         string   `json:"kind"`
	Label        string   `json:"label"`
	Mode         string   `json:"mode"`
	Names        []string `json:"names"`
	Substitutes  []string `json:"substitutes"`
	Quorum       int      `json:"quorum,omitempty"`
	Gap          bool     `json:"gap"`
	Excluded     int      `json:"excluded"`
	BodyID       string   `json:"-"`
	eligible     []string
}

// selectSubject sceglie la regola per anteprima e invio dei soggetti con importo.
func (s *Service) selectSubject(ctx context.Context, tx pgx.Tx, el *engine.Element, stage string, amount int64) (string, Rule, bool, error) {
	id, p, err := policyFor(ctx, tx, stage, el.TypeID)
	if err != nil || p == nil {
		return "", Rule{}, false, err
	}
	f := Facts{}
	if fn := s.facts[el.TypeKey]; fn != nil {
		f, err = fn(ctx, tx, el)
		if err != nil {
			return "", Rule{}, false, err
		}
	}
	f.AmountCents = &amount
	r, ok, err := s.match(ctx, tx, el, p.Rules, f)
	return id, r, ok, err
}

// Preview dà il percorso che seguirebbe l'approvazione di el verso la fase stage con l'importo amount (centesimi), dove actor è chi chiede (conta per la separazione dei compiti). Restituisce nil, senza errore, se nessuna regola corrisponde.
func (s *Service) Preview(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, stage string, amount int64) (*Route, error) {
	_, r, ok, err := s.selectSubject(ctx, tx, el, stage, amount)
	if err != nil || !ok {
		return nil, err
	}
	barred, err := barredFrom(ctx, tx, actor, el, stage)
	if err != nil {
		return nil, err
	}
	route, err := inspectRule(ctx, tx, el.ID, barred, r)
	if err == nil {
		route.Limit = r.When.AmountLTE
	}
	return route, err
}

// PreviewCases usa lo stesso selettore di OpenSubjectWith. La politica e i fatti
// del progetto sono letti una volta per piano, i destinatari una volta per iter.
func (s *Service) PreviewCases(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, stage string, cases map[string]Facts) (map[string]*Route, error) {
	_, p, err := policyFor(ctx, tx, stage, el.TypeID)
	if err != nil || p == nil {
		return nil, err
	}
	var base engine.Facts
	if slices.ContainsFunc(p.Rules, func(r Rule) bool { return r.When.If != "" }) {
		base, err = s.eng.ElementFacts(ctx, tx, el)
		if err != nil {
			return nil, err
		}
	}
	out := make(map[string]*Route, len(cases))
	cache := map[string]*Route{}
	for key, facts := range cases {
		rule, ok, e := s.matchUsing(ctx, tx, el, p.Rules, facts, base)
		if e != nil {
			return nil, e
		}
		if !ok {
			continue
		}
		// In una politica la prima condizione che corrisponde è quella applicata.
		encoded, e := json.Marshal(rule.Steps)
		if e != nil {
			return nil, e
		}
		// Due fasi con lo stesso iter possono avere esecutori diversi.
		cacheKey := string(encoded)
		if hasIndependent(rule) {
			cacheKey += ":" + facts.PhaseID
		}
		// Un percorso vuoto per scelta non è lo stesso di una regola rimasta senza firmatari.
		if rule.Automatic {
			cacheKey = "automatic"
		}
		path := cache[cacheKey]
		if path == nil {
			path, e = inspectRule(ctx, tx, el.ID, []string{actor.MemberID}, rule)
			if e != nil {
				return nil, e
			}
			cache[cacheKey] = path
		}
		out[key] = path
	}
	return out, nil
}

func inspectRule(ctx context.Context, tx pgx.Tx, element string, barred []string, r Rule) (*Route, error) {
	out := &Route{Entries: []Destination{}, Automatic: r.Automatic}
	for i, st := range r.Steps {
		for _, a := range st.Approvers {
			d, err := destination(ctx, tx, element, barred, a, st.excluded)
			if err != nil {
				return nil, err
			}
			d.Independent = st.Independent
			d.Step = i + 1
			d.Mode = stepMode(st)
			out.Entries = append(out.Entries, d)
		}
	}
	out.Gap = coverageGap(out.Entries)
	return out, nil
}

// Ogni riga di un passo «tutti» è obbligatoria. Per «ne basta uno» si
// considera l'insieme dei candidati delle alternative dello stesso passo.
// L'organo con quorum delibera come soggetto distinto dalle firme personali.
func coverageGap(entries []Destination) bool {
	var slots [][]string
	for len(entries) > 0 {
		end := 1
		for end < len(entries) && entries[end].Step == entries[0].Step {
			end++
		}
		step := entries[:end]
		entries = entries[end:]
		if step[0].Mode == ModeAny {
			var choices []string
			board := false
			for _, d := range step {
				if d.Gap {
					continue
				}
				if d.Kind == "body" {
					board = true
					break
				}
				choices = append(choices, d.eligible...)
			}
			if !board {
				slots = append(slots, choices)
			}
			continue
		}
		for _, d := range step {
			if d.Gap {
				return true
			}
			if d.Kind != "body" {
				slots = append(slots, d.eligible)
			}
		}
	}
	return !independent(slots)
}

// Un candidato comune non blocca un passo se esiste un'altra combinazione di firme.
func independent(slots [][]string) bool {
	assigned := map[string]int{}
	var place func(int, map[string]bool) bool
	place = func(i int, seen map[string]bool) bool {
		for _, id := range slots[i] {
			if seen[id] {
				continue
			}
			seen[id] = true
			if old, ok := assigned[id]; !ok || place(old, seen) {
				assigned[id] = i
				return true
			}
		}
		return false
	}
	for i := range slots {
		if !place(i, map[string]bool{}) {
			return false
		}
	}
	return true
}

func destination(ctx context.Context, tx pgx.Tx, element string, barred []string, a Approver, excluded []string) (Destination, error) {
	d := Destination{Names: []string{}, Substitutes: []string{}}
	a, err := deciding(ctx, tx, a)
	if err != nil {
		return d, err
	}
	var ids []string
	switch {
	case a.Body != "":
		d.Kind = "body"
		d.BodyID, err = resolveBody(ctx, tx, a.Body)
		if err != nil || d.BodyID == "" {
			d.Gap = true
			d.Label = bodyKindName(a.Body)
			return d, err
		}
		var q policysql.BodyQuorumRow
		if q, err = policysql.New(tx).BodyQuorum(ctx, d.BodyID); err == nil {
			d.Label, d.Quorum, ids = q.Name, int(q.Quorum), q.Ids
		}
	case a.Role != "":
		d.Kind = "role"
		d.Role = a.Role
		if d.Label, err = roleDisplayName(ctx, tx, a.Role); err != nil {
			return d, err
		}
		return roleDestination(ctx, tx, d, element, barred, excluded)
	case a.Group != "":
		d.Kind = "group"
		d.Label, _, err = engine.GroupWho(ctx, tx, a.Group)
		if err == nil {
			ids, err = engine.GroupMembers(ctx, tx, a.Group)
		}
	default:
		d.Kind = "member"
		ids = []string{a.Member}
	}
	if err != nil {
		return d, err
	}
	return d, countDestination(ctx, tx, &d, ids, barred, excluded, a.Body == "")
}

// roleDestination: chi ha il ruolo al livello più vicino; se lì nessuno può firmare, il primo livello sopra
// dove qualcuno può, come farà il passo una volta aperto (signer_climb.go).
func roleDestination(ctx context.Context, tx pgx.Tx, d Destination, element string, barred, excluded []string) (Destination, error) {
	rows, err := policysql.New(tx).RoleSignerHolders(ctx, policysql.RoleSignerHoldersParams{ElementID: sqlval.OptionalString(element), RoleKey: d.Role})
	if err != nil {
		return d, err
	}
	var levels [][]string
	last := int32(-2)
	for _, r := range rows {
		if r.Ord != last || len(levels) == 0 {
			levels, last = append(levels, nil), r.Ord
		}
		levels[len(levels)-1] = append(levels[len(levels)-1], r.MemberID)
	}
	if len(levels) == 0 {
		return d, countDestination(ctx, tx, &d, nil, barred, excluded, true)
	}
	base := d
	for _, ids := range levels {
		d = base
		d.Names, d.Substitutes = []string{}, []string{}
		if err := countDestination(ctx, tx, &d, ids, barred, excluded, true); err != nil || !d.Gap {
			return d, err
		}
	}
	return d, nil
}

// countDestination conta chi può firmare tra ids (e i loro sostituti, se withSubstitutes) e chi ne è escluso.
func countDestination(ctx context.Context, tx pgx.Tx, d *Destination, ids []string, barred, excluded []string, withSubstitutes bool) error {
	rows, err := policysql.New(tx).SignersAmong(ctx, policysql.SignersAmongParams{Ids: ids, WithSubstitutes: withSubstitutes})
	if err != nil {
		return err
	}
	for _, r := range rows {
		if d.Kind == "member" && r.Direct {
			d.Label = r.DisplayName
		}
		if slices.Contains(barred, r.ID) {
			d.Excluded++
			continue
		}
		if slices.Contains(excluded, r.ID) {
			d.Contributors++
			continue
		}
		d.eligible = append(d.eligible, r.ID)
		if r.Direct {
			d.Names = append(d.Names, r.DisplayName)
		} else {
			d.Substitutes = append(d.Substitutes, r.DisplayName)
		}
	}
	d.Gap = len(d.eligible) < max(1, d.Quorum)
	return nil
}

func checkCoverage(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, subject string, rule Rule) error {
	if engine.ActsAsAdmin(actor) || len(rule.Steps) == 0 {
		return nil
	}
	opt, err := rbac.Governance(ctx, tx)
	if err != nil || (!opt.Coverage && !hasIndependent(rule)) {
		return err
	}
	barred, err := barredFrom(ctx, tx, actor, el, subject)
	if err != nil {
		return err
	}
	path, err := inspectRule(ctx, tx, el.ID, barred, rule)
	if err != nil {
		return err
	}
	if path.Gap {
		label := ""
		if i := slices.IndexFunc(path.Entries, func(d Destination) bool { return d.Gap }); i >= 0 {
			label = path.Entries[i].Label
		}
		return engine.Invalid("approval", "Firme indipendenti o quorum insufficienti. Chiedi al responsabile dell’iter o a chi amministra l’organizzazione di verificare incarichi e supplenze. %s", label)
	}
	return nil
}

func publicationCoverage(ctx context.Context, tx pgx.Tx, actor engine.Actor, p Policy) error {
	if engine.ActsAsAdmin(actor) {
		return nil
	}
	rules, err := rbac.Governance(ctx, tx)
	if err != nil || !rules.Coverage {
		return err
	}
	for _, r := range p.Rules {
		for _, st := range r.Steps {
			for _, a := range st.Approvers {
				a, err := deciding(ctx, tx, a)
				if err != nil {
					return err
				}
				if a.Role != "" {
					continue
				} // Dipende dall'oggetto, si risolve all'invio.
				d, e := destination(ctx, tx, "", nil, a, nil)
				if e != nil {
					return e
				}
				if d.Gap {
					return engine.Invalid("rules", "Destinatario senza copertura o quorum. Contatta chi amministra l’organizzazione. %s", d.Label)
				}
			}
		}
	}
	return nil
}

// PreviewRisk è Preview per le deroghe, dove la regola dipende dal punteggio di rischio score invece che dall'importo. Restituisce nil se manca la policy o nessuna regola corrisponde.
func (s *Service) PreviewRisk(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, stage string, score int) (*Route, error) {
	_, p, err := policyFor(ctx, tx, stage, el.TypeID)
	if err != nil || p == nil {
		return nil, err
	}
	r, ok, err := s.match(ctx, tx, el, p.Rules, Facts{Risk: &score})
	if err != nil || !ok {
		return nil, err
	}
	return inspectRule(ctx, tx, el.ID, []string{actor.MemberID}, r)
}

// pendingSigners usa le stesse sorgenti della firma effettiva. Si calcola sui
// passi ancora aperti, anche se una firma precedente è stata resa per delega.
func pendingSigners(ctx context.Context, tx pgx.Tx, id string) ([]string, error) {
	return signerPool(ctx, tx, id, false)
}
func signerPool(ctx context.Context, tx pgx.Tx, id string, identifiers bool) ([]string, error) {
	// SQL testuale: incolla i frammenti condivisi candidatesSQL ed excludedQuery(), che sqlc non compone.
	rows, err := tx.Query(ctx, `with direct(person) as (`+candidatesSQL+`),
 excluded(person,reason) as (`+excludedQuery()+`),
 pool(person) as (
 select person from direct union
 select d.to_member_id from delegations d join direct p on p.person=d.from_member_id
 where d.scope in ('approvals','all') and now() between d.valid_from and d.valid_to
 )
 select case when $2::boolean then m.id::text else m.display_name end from pool p join members m on m.id=p.person and m.status='active'
 where not exists(select 1 from excluded ex where ex.person=m.id)
 order by m.display_name,m.id`, id, identifiers)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

// Il controllo sulla versione comprende autore, richiedente e delegati reali.
func checkDocumentSignatures(ctx context.Context, tx pgx.Tx, req string) error {
	ids, err := policysql.New(tx).DocumentSignatureSteps(ctx, req)
	if err != nil {
		return err
	}
	var slots [][]string
	for _, id := range ids {
		signers, e := signerPool(ctx, tx, id, true)
		if e != nil {
			return e
		}
		slots = append(slots, signers)
	}
	if !independent(slots) {
		return engine.Invalid("approvers", "Per questa versione servono un revisore e un firmatario diversi da autore e richiedente. Verifica gli incarichi del documento.")
	}
	return nil
}

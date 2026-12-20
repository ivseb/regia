package approval

import (
	"context"
	"encoding/json"
	"slices"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/platform/rbac"
	"regia/internal/platform/sqlval"
)

// Route contiene i destinatari nell'ordine stabilito dalla regola applicabile.
type Route struct {
	Limit   *int64        `json:"limit,omitempty"`
	Entries []Destination `json:"entries"`
	Gap     bool          `json:"gap"`
}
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

func (s *Service) Preview(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, stage string, amount int64) (*Route, error) {
	_, r, ok, err := s.selectSubject(ctx, tx, el, stage, amount)
	if err != nil || !ok {
		return nil, err
	}
	route, err := inspectRule(ctx, tx, el.ID, actor.MemberID, r)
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
		path := cache[cacheKey]
		if path == nil {
			path, e = inspectRule(ctx, tx, el.ID, actor.MemberID, rule)
			if e != nil {
				return nil, e
			}
			cache[cacheKey] = path
		}
		out[key] = path
	}
	return out, nil
}

func inspectRule(ctx context.Context, tx pgx.Tx, element, requester string, r Rule) (*Route, error) {
	out := &Route{Entries: []Destination{}}
	for i, st := range r.Steps {
		for _, a := range st.Approvers {
			d, err := destination(ctx, tx, element, requester, a, st.excluded)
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

func destination(ctx context.Context, tx pgx.Tx, element, requester string, a Approver, excluded []string) (Destination, error) {
	d := Destination{Names: []string{}, Substitutes: []string{}}
	var err error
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
		err = tx.QueryRow(ctx, `select b.name,coalesce(b.quorum,cardinality(v.ids)/2+1),v.ids
 from governance_bodies b cross join lateral (select array(select e.member_id::text from body_effective_members(b.id) e join members m on m.id=e.member_id where e.voting and m.status='active') ids) v where b.id=$1`, d.BodyID).Scan(&d.Label, &d.Quorum, &ids)
	case a.Role != "":
		d.Kind = "role"
		d.Role = a.Role
		if d.Label, err = roleDisplayName(ctx, tx, a.Role); err != nil {
			return d, err
		}
		return roleDestination(ctx, tx, d, element, requester, excluded)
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
	return d, countDestination(ctx, tx, &d, ids, requester, excluded, a.Body == "")
}

// roleDestination: chi ha il ruolo al livello più vicino; se lì nessuno può firmare, il primo livello sopra
// dove qualcuno può, come farà il passo una volta aperto (signer_climb.go).
func roleDestination(ctx context.Context, tx pgx.Tx, d Destination, element, requester string, excluded []string) (Destination, error) {
	rows, err := tx.Query(ctx, `select l.ord, h.member_id::text from roles ro
		cross join lateral role_signer_levels($1::uuid, ro.key) l
		cross join lateral signer_holders($1::uuid, ro.id, l.level, l.unit_id) h(member_id)
		where ro.key = $2 order by l.ord, 2`, sqlval.Nullable(element), d.Role)
	if err != nil {
		return d, err
	}
	var levels [][]string
	last := -2
	var ord int
	var id string
	if _, err := pgx.ForEachRow(rows, []any{&ord, &id}, func() error {
		if ord != last || len(levels) == 0 {
			levels, last = append(levels, nil), ord
		}
		levels[len(levels)-1] = append(levels[len(levels)-1], id)
		return nil
	}); err != nil {
		return d, err
	}
	if len(levels) == 0 {
		return d, countDestination(ctx, tx, &d, nil, requester, excluded, true)
	}
	base := d
	for _, ids := range levels {
		d = base
		d.Names, d.Substitutes = []string{}, []string{}
		if err := countDestination(ctx, tx, &d, ids, requester, excluded, true); err != nil || !d.Gap {
			return d, err
		}
	}
	return d, nil
}

// countDestination conta chi può firmare tra ids (e i loro sostituti, se withSubstitutes) e chi ne è escluso.
func countDestination(ctx context.Context, tx pgx.Tx, d *Destination, ids []string, requester string, excluded []string, withSubstitutes bool) error {
	rows, err := tx.Query(ctx, `with direct as (select id from members where id::text=any($1::text[]) and status='active')
 select m.id::text,m.display_name,m.id in (select id from direct)
 from members m where m.status='active' and (m.id in(select id from direct) or
 ($2 and m.id in(select to_member_id from delegations where from_member_id in(select id from direct)
 and scope in ('all','approvals') and now() between valid_from and valid_to))) order by 2,1`, ids, withSubstitutes)
	if err != nil {
		return err
	}
	var id, name string
	var direct bool
	_, err = pgx.ForEachRow(rows, []any{&id, &name, &direct}, func() error {
		if d.Kind == "member" && direct {
			d.Label = name
		}
		if id == requester {
			d.Excluded++
			return nil
		}
		if slices.Contains(excluded, id) {
			d.Contributors++
			return nil
		}
		d.eligible = append(d.eligible, id)
		if direct {
			d.Names = append(d.Names, name)
		} else {
			d.Substitutes = append(d.Substitutes, name)
		}
		return nil
	})
	d.Gap = len(d.eligible) < max(1, d.Quorum)
	return err
}

func checkCoverage(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, rule Rule) error {
	if engine.ActsAsAdmin(actor) || len(rule.Steps) == 0 {
		return nil
	}
	opt, err := rbac.Governance(ctx, tx)
	if err != nil || (!opt.Coverage && !hasIndependent(rule)) {
		return err
	}
	path, err := inspectRule(ctx, tx, el.ID, actor.MemberID, rule)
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
				if a.Role != "" {
					continue
				} // Dipende dall'oggetto, si risolve all'invio.
				d, e := destination(ctx, tx, "", "", a, nil)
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

func (s *Service) PreviewRisk(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, stage string, score int) (*Route, error) {
	_, p, err := policyFor(ctx, tx, stage, el.TypeID)
	if err != nil || p == nil {
		return nil, err
	}
	r, ok, err := s.match(ctx, tx, el, p.Rules, Facts{Risk: &score})
	if err != nil || !ok {
		return nil, err
	}
	return inspectRule(ctx, tx, el.ID, actor.MemberID, r)
}

// pendingSigners usa le stesse sorgenti della firma effettiva. Si calcola sui
// passi ancora aperti, anche se una firma precedente è stata resa per delega.
func pendingSigners(ctx context.Context, tx pgx.Tx, id string) ([]string, error) {
	return signerPool(ctx, tx, id, false)
}
func signerPool(ctx context.Context, tx pgx.Tx, id string, identifiers bool) ([]string, error) {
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
	rows, err := tx.Query(ctx, `select id::text from approval_steps where request_id=$1 and approver_role_key in ('doc_reviewer','doc_approver') order by ordinal`, req)
	if err != nil {
		return err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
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

package search

import (
	"strconv"
	"strings"

	"regia/internal/engine/config"
	"regia/internal/engine/element"
	"regia/internal/engine/visibility"
)

func (b *binder) bindType(pl *plan, c *QClause) (cond, error) {
	for _, v := range c.Values {
		if err := b.noOps(c, v, false); err != nil {
			return cond{}, err
		}
	}
	m, err := b.lookupNames(`select id::text, k from element_types, unnest(array[key, lower(name)]) k where k = any($1)`, lowerAll(c.Values))
	if err != nil {
		return cond{}, err
	}
	var ids []string
	for _, v := range c.Values {
		found := m[strings.ToLower(v.A)]
		if len(found) == 0 {
			return cond{}, b.err(v.Pos, v.End, "tipo «%s» inesistente", v.A)
		}
		ids = append(ids, found...)
	}
	ids = uniq(ids)
	if !c.Negated && pl.ftsTypes == nil {
		pl.ftsTypes = ids
	}
	return cond{pred: func(sb *element.Sqlb) string { return valSQL(sb, "e.type_id", bval{op: "in", ids: ids}) }}, nil
}

var (
	openWords   = map[string]bool{"aperta": true, "aperte": true, "aperto": true, "aperti": true, "open": true, "unresolved": true}
	closedWords = map[string]bool{"chiusa": true, "chiuse": true, "chiuso": true, "chiusi": true, "closed": true, "resolved": true}
	meWords     = map[string]bool{"me": true, "io": true, "mio": true, "mia": true, "mine": true, "myself": true}
)

func (b *binder) bindState(pl *plan, c *QClause) (cond, error) {
	var names []string
	var vals []bval
	var openFlag *bool
	onlyNames, onlyOpen := true, true
	for _, v := range c.Values {
		if err := b.noOps(c, v, true); err != nil {
			return cond{}, err
		}
		lv := strings.ToLower(v.A)
		switch {
		case v.Op == "empty" || v.Op == "present":
			vals = append(vals, bval{op: v.Op})
			onlyNames, onlyOpen = false, false
		case !v.Quoted && (openWords[lv] || closedWords[lv]):
			o := openWords[lv]
			vals = append(vals, bval{op: "open", isOpen: &o})
			openFlag = &o
			onlyNames = false
		default:
			names = append(names, lv)
			onlyOpen = false
		}
	}
	if len(names) > 0 {
		ids, err := b.stateNameIDs(c, names)
		if err != nil {
			return cond{}, err
		}
		vals = append(vals, bval{op: "in", ids: ids})
		if !c.Negated && onlyNames && pl.ftsStates == nil {
			pl.ftsStates = ids
		}
	}
	if !c.Negated && onlyOpen && len(c.Values) == 1 && openFlag != nil {
		pl.ftsOpen = openFlag
	}
	return stateCond(vals), nil
}

// stateNameIDs risolve i nomi di fase in id e segnala la prima fase inesistente.
func (b *binder) stateNameIDs(c *QClause, names []string) ([]string, error) {
	m, err := b.lookupNames(`select o.id::text, lower(o.name) from options o
			join option_sets os on os.tenant_id = o.tenant_id and os.id = o.option_set_id
			where os.kind = 'state' and lower(o.name) = any($1)`, names)
	if err != nil {
		return nil, err
	}
	var ids []string
	for _, v := range c.Values {
		lv := strings.ToLower(v.A)
		if v.Op != "eq" || (!v.Quoted && (openWords[lv] || closedWords[lv])) {
			continue
		}
		if len(m[lv]) == 0 {
			return nil, b.err(v.Pos, v.End, "fase «%s» inesistente", v.A)
		}
		ids = append(ids, m[lv]...)
	}
	return uniq(ids), nil
}

// stateCond compone il predicato sulla fase: i valori sono in «o», le parole aperta/chiusa usano resolved_at.
func stateCond(vals []bval) cond {
	return cond{pred: func(sb *element.Sqlb) string {
		parts := make([]string, 0, len(vals))
		for _, v := range vals {
			switch {
			case v.op == "open" && *v.isOpen:
				parts = append(parts, "e.resolved_at is null")
			case v.op == "open":
				parts = append(parts, "e.resolved_at is not null")
			default:
				parts = append(parts, valSQL(sb, "e.state_id", v))
			}
		}
		if len(parts) == 1 {
			return parts[0]
		}
		return "(" + strings.Join(parts, " or ") + ")"
	}}
}

func (b *binder) bindSpace(pl *plan, c *QClause) (cond, error) {
	for _, v := range c.Values {
		if err := b.noOps(c, v, false); err != nil {
			return cond{}, err
		}
	}
	m, err := b.lookupNames(`select id::text, k from spaces, unnest(array[lower(key), lower(name)]) k where k = any($1)`, lowerAll(c.Values))
	if err != nil {
		return cond{}, err
	}
	var ids []string
	for _, v := range c.Values {
		found := m[strings.ToLower(v.A)]
		if len(found) == 0 {
			return cond{}, b.err(v.Pos, v.End, "spazio «%s» inesistente", v.A)
		}
		ids = append(ids, found...)
	}
	ids = uniq(ids)
	if !c.Negated && pl.ftsSpaces == nil {
		pl.ftsSpaces = ids
	}
	return cond{pred: func(sb *element.Sqlb) string { return valSQL(sb, "e.space_id", bval{op: "in", ids: ids}) }}, nil
}

// members risolve persone: "me" oppure il nome visualizzato (senza distinguere maiuscole).
func (b *binder) members(c *QClause, f *qfield) ([]string, refFlags, error) {
	var ids []string
	var flags refFlags
	var names []string
	for _, v := range c.Values {
		if err := b.noOps(c, v, f.nullable()); err != nil {
			return nil, flags, err
		}
		lv := strings.ToLower(v.A)
		switch {
		case v.Op == "empty":
			flags.empty = true
		case v.Op == "present":
			flags.present = true
		case !v.Quoted && meWords[lv]:
			if b.actor.MemberID == "" {
				return nil, flags, b.err(v.Pos, v.End, "«me» richiede un utente collegato a un membro")
			}
			ids = append(ids, b.actor.MemberID)
		default:
			names = append(names, lv)
		}
	}
	if len(names) > 0 {
		m, err := b.lookupNames(`select id::text, lower(display_name) from members where lower(display_name) = any($1)`, names)
		if err != nil {
			return nil, flags, err
		}
		for _, v := range c.Values {
			lv := strings.ToLower(v.A)
			if v.Op != "eq" || (!v.Quoted && meWords[lv]) {
				continue
			}
			if len(m[lv]) == 0 {
				return nil, flags, b.err(v.Pos, v.End, "persona «%s» non trovata", v.A)
			}
			ids = append(ids, m[lv]...)
		}
	}
	return uniq(ids), flags, nil
}

// refKey è la forma di un valore con cui si cerca un elemento: chiave in maiuscolo, id o
// titolo in minuscolo.
func refKey(v QValue) string {
	if k := strings.ToUpper(strings.TrimSpace(v.A)); !v.Quoted && visibility.KeyRe.MatchString(k) {
		return k
	}
	return strings.ToLower(strings.TrimSpace(v.A))
}

// elementRefs risolve elementi per chiave (DEM-12) o id, limitati a refType se indicato;
// con titles anche per titolo esatto (solo per tipi con pochi elementi, es. applicazioni).
// matched[i] dice se il valore i di c è stato trovato.
func (b *binder) elementRefs(c *QClause, f *qfield, refType string, titles bool) ([]string, []bool, refFlags, error) {
	var flags refFlags
	var keys, uuids, names []string
	var subIDs []string
	matched := make([]bool, len(c.Values))
	for i, v := range c.Values {
		if v.Op == "sub" {
			got, err := b.subIDs(v)
			if err != nil {
				return nil, nil, flags, err
			}
			subIDs, matched[i], flags.sub = append(subIDs, got.ids...), true, true
			if got.sql != nil {
				flags.subs = append(flags.subs, got.sql)
			}
			continue
		}
		if err := b.noOps(c, v, f.nullable()); err != nil {
			return nil, nil, flags, err
		}
		switch {
		case v.Op == "empty":
			flags.empty = true
		case v.Op == "present":
			flags.present = true
		default:
			k := refKey(v)
			if visibility.KeyRe.MatchString(k) {
				keys = append(keys, k)
			} else if config.UuidRe.MatchString(k) {
				uuids = append(uuids, k)
			} else if titles {
				names = append(names, k)
			}
		}
	}
	found := map[string][]string{}
	if len(keys)+len(uuids)+len(names) > 0 {
		// Tre letture con il loro indice: chiave (di oggi o alias, keys.go), id, titolo nel tipo.
		rows, err := b.tx.Query(b.ctx, `
			select e.id::text, u.k
			from unnest($1::text[]) u(k)
			join elements e on e.id = element_ref_id(u.k)
			join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id
			where e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) and not e.is_draft and ($3 = '' or t.key = $3)
			union all
			select e.id::text, e.id::text from elements e
			join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id
			where e.id = any($2::uuid[]) and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) and not e.is_draft and ($3 = '' or t.key = $3)
			union all
			select e.id::text, lower(e.title) from elements e
			where cardinality($4::text[]) > 0 and e.type_id = (select id from element_types where key = $3)
			  and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) and not e.is_draft and lower(e.title) = any($4)`,
			keys, uuids, refType, names)
		if err != nil {
			return nil, nil, flags, err
		}
		for rows.Next() {
			var id, k string
			if err := rows.Scan(&id, &k); err != nil {
				rows.Close()
				return nil, nil, flags, err
			}
			found[k] = append(found[k], id)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return nil, nil, flags, err
		}
	}
	ids := subIDs
	for i, v := range c.Values {
		if v.Op != "eq" {
			continue
		}
		if got := found[refKey(v)]; len(got) > 0 {
			ids = append(ids, got...)
			matched[i] = true
		}
	}
	return uniq(ids), matched, flags, nil
}

func (b *binder) dates(c *QClause, f *qfield) ([]bval, error) {
	now, err := b.clock()
	if err != nil {
		return nil, err
	}
	var out []bval
	for _, v := range c.Values {
		if v.Op == "empty" || v.Op == "present" {
			if !f.nullable() {
				return nil, b.err(v.Pos, v.End, "«%s» ha sempre un valore: «vuoto» e «presente» non servono", c.Name)
			}
			out = append(out, bval{op: v.Op})
			continue
		}
		sp, ok := dateSpan(v, now)
		if !ok {
			return nil, b.err(v.Pos, v.End, "data «%s» non valida: usa AAAA-MM-GG, oggi, ieri, settimana, mese, -7g, +30g", v.A+rangeTail(v))
		}
		out = append(out, bval{op: "span", sp: sp})
	}
	return out, nil
}

func rangeTail(v QValue) string {
	if v.Op == "range" {
		return ".." + v.B
	}
	return ""
}

func (b *binder) numbers(c *QClause, f *qfield, integer bool) ([]bval, error) {
	parse := func(s string, v QValue) (any, error) {
		s = strings.TrimSpace(s)
		if integer {
			n, err := strconv.ParseInt(s, 10, 64)
			if err != nil {
				return nil, b.err(v.Pos, v.End, "«%s» non è un numero intero", s)
			}
			return n, nil
		}
		if f.custom != nil && f.custom.DataType == "duration" {
			m, err := f.custom.Settings.Minutes(s)
			if err != nil {
				return nil, b.err(v.Pos, v.End, "«%s» non è una durata: scrivi ad esempio 2g 3h", s)
			}
			return m, nil
		}
		x, err := strconv.ParseFloat(strings.ReplaceAll(s, "_", ""), 64)
		if err != nil {
			return nil, b.err(v.Pos, v.End, "«%s» non è un numero (usa il punto per i decimali)", s)
		}
		return x, nil
	}
	var out []bval
	for _, v := range c.Values {
		switch v.Op {
		case "empty", "present":
			if !f.nullable() {
				return nil, b.err(v.Pos, v.End, "«%s» ha sempre un valore", c.Name)
			}
			out = append(out, bval{op: v.Op})
		case "range":
			bv := bval{op: "range"}
			if v.A != "" {
				x, err := parse(v.A, v)
				if err != nil {
					return nil, err
				}
				bv.a, bv.hasA = x, true
			}
			if v.B != "" {
				x, err := parse(v.B, v)
				if err != nil {
					return nil, err
				}
				bv.bb, bv.hasB = x, true
			}
			out = append(out, bv)
		default:
			x, err := parse(v.A, v)
			if err != nil {
				return nil, err
			}
			out = append(out, bval{op: v.Op, a: x})
		}
	}
	return out, nil
}

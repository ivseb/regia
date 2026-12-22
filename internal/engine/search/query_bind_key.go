package search

import (
	"strconv"
	"strings"

	"regia/internal/engine/element"
	"regia/internal/engine/visibility"
)

// keyPart è un confronto sulla chiave già validato: il prefisso (spazio o tipo) e i numeri.
type keyPart struct {
	prefix string
	key    string // op «eq»: la chiave intera
	op     string
	n1, n2 int64
	has1   bool
	has2   bool
}

// parseKeyRef scompone «PREFISSO-NUMERO» o segnala che non è una chiave.
func (b *binder) parseKeyRef(s string, v QValue) (string, int64, error) {
	m := visibility.KeyRe.FindStringSubmatch(strings.ToUpper(strings.TrimSpace(s)))
	if m == nil {
		return "", 0, b.err(v.Pos, v.End, "«%s» non è una chiave: scrivi ad esempio DEM-12", s)
	}
	n, _ := strconv.ParseInt(m[2], 10, 64)
	return m[1], n, nil
}

// keyRangePart valida un intervallo di chiavi: gli estremi stanno nello stesso prefisso.
func (b *binder) keyRangePart(v QValue) (keyPart, error) {
	p := keyPart{op: "range"}
	if v.A != "" {
		sp, n, err := b.parseKeyRef(v.A, v)
		if err != nil {
			return p, err
		}
		p.prefix, p.n1, p.has1 = sp, n, true
	}
	if v.B != "" {
		sp, n, err := b.parseKeyRef(v.B, v)
		if err != nil {
			return p, err
		}
		if p.has1 && sp != p.prefix {
			return p, b.err(v.Pos, v.End, "un intervallo di chiavi resta nello stesso spazio")
		}
		p.prefix, p.n2, p.has2 = sp, n, true
	}
	return p, nil
}

// keyParts valida i valori della clausola «chiave» e raccoglie i prefissi usati.
func (b *binder) keyParts(c *QClause) ([]keyPart, map[string]bool, error) {
	var parts []keyPart
	prefixes := map[string]bool{}
	for _, v := range c.Values {
		switch v.Op {
		case "empty", "present":
			return nil, nil, b.err(v.Pos, v.End, "ogni elemento ha una chiave")
		case "range":
			p, err := b.keyRangePart(v)
			if err != nil {
				return nil, nil, err
			}
			prefixes[p.prefix] = true
			parts = append(parts, p)
		default:
			sp, n, err := b.parseKeyRef(v.A, v)
			if err != nil {
				return nil, nil, err
			}
			p := keyPart{prefix: sp, op: v.Op, n1: n, has1: true}
			if v.Op == "eq" {
				p.key = sp + "-" + strconv.FormatInt(n, 10)
			}
			prefixes[sp] = true
			parts = append(parts, p)
		}
	}
	return parts, prefixes, nil
}

// keyPartsCond costruisce il predicato (e la risoluzione in id) delle parti di chiave.
func keyPartsCond(parts []keyPart) cond {
	pred := func(sb *element.Sqlb) string {
		var ors []string
		for _, p := range parts {
			if p.key != "" {
				ors = append(ors, "e.id = element_ref_id("+sb.Arg(p.key)+")")
				continue
			}
			nv := bval{op: p.op, a: p.n1, bb: p.n2, hasA: p.has1, hasB: p.has2}
			ors = append(ors, "(e.ref like "+sb.Arg(p.prefix+"-%")+" and "+valSQL(sb, "split_part(e.ref, '-', 2)::bigint", nv)+")")
		}
		if len(ors) == 1 {
			return ors[0]
		}
		return "(" + strings.Join(ors, " or ") + ")"
	}
	return cond{pred: pred, res: func(sb *element.Sqlb) string {
		return "select e.id from elements e where " + pred(sb) + " and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) and not e.is_draft"
	}}
}

func (b *binder) bindKey(c *QClause, f *qfield) (cond, error) {
	// La chiave è salvata (elements.ref, keys.go): «chiave = X» trova l'elemento anche con una
	// chiave di prima della rinumerazione (alias); confronti e intervalli valgono sul numero della
	// chiave di oggi, dentro lo stesso prefisso (spazio o tipo).
	parts, prefixes, err := b.keyParts(c)
	if err != nil {
		return cond{}, err
	}
	// Il prefisso deve esistere: la chiave di uno spazio o il prefisso fisso di un tipo.
	list := make([]string, 0, len(prefixes))
	for k := range prefixes {
		list = append(list, k)
	}
	m, err := b.lookupNames(`select k, k from (select upper(key) k from spaces union select ref_prefix from element_types where ref_prefix is not null) x where k = any($1)`, list)
	if err != nil {
		return cond{}, err
	}
	for _, k := range list {
		if len(m[k]) == 0 {
			return cond{}, b.err(c.Pos, c.End, "spazio «%s» inesistente", k)
		}
	}
	return keyPartsCond(parts), nil
}

// watchCond: elementi seguiti (osservatori espliciti, segnalatore e stakeholder, tolti
// quelli che la persona ha scelto di non seguire), come le notifiche.
func watchCond(ids []string) cond {
	return cond{
		pred: func(b *element.Sqlb) string {
			var ors []string
			for _, id := range ids {
				m := b.Arg(id) + "::uuid"
				ors = append(ors, "((exists (select 1 from watchers w where w.tenant_id = e.tenant_id and w.element_id = e.id and w.member_id = "+m+" and not w.muted offset 0)"+
					" or e.reporter_id = "+m+
					" or element_assigned(e.id, "+m+"))"+
					" and not exists (select 1 from watchers w where w.tenant_id = e.tenant_id and w.element_id = e.id and w.member_id = "+m+" and w.muted offset 0))")
			}
			return "(" + strings.Join(ors, " or ") + ")"
		},
		res: func(b *element.Sqlb) string {
			m := b.Arg(ids) + "::uuid[]"
			return "select element_id from watchers where member_id = any(" + m + ") and not muted" +
				" union all select id from elements where reporter_id = any(" + m + ") and deleted_at is null and not is_draft" +
				" union all select sh.element_id from role_assignments sh where sh.element_id is not null and assignment_active(sh.valid_from, sh.expires_at)" +
				" and (sh.member_id = any(" + m + ")" +
				" or sh.group_id in (select member_groups(x) from unnest(" + m + ") x)" +
				" or sh.holder_unit_id in (select member_unit_ids(x) from unnest(" + m + ") x))"
		},
	}
}

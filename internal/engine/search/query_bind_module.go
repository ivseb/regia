package search

import (
	"strings"
	"unicode"

	"regia/internal/engine/element"
	"regia/internal/engine/visibility"
)

// moduleDateVals valida le date di un campo di modulo e marca quelle da confrontare con una colonna date.
func (b *binder) moduleDateVals(f *qfield, c *QClause) (fieldVals, error) {
	dv, err := b.dates(c, f)
	if err != nil {
		return fieldVals{}, err
	}
	var fv fieldVals
	for _, v := range dv {
		if !fv.flag(v.op) {
			v.day = f.mod.DateOnly
			fv.vals = append(fv.vals, v)
		}
	}
	return fv, nil
}

// moduleRefVals risolve i valori di un campo di modulo per riferimento, titolo o Lookup;
// ogni valore «uguale» deve corrispondere a qualcosa.
func (b *binder) moduleRefVals(f *qfield, c *QClause) (fieldVals, error) {
	mf := f.mod
	var fv fieldVals
	var ids []string
	var flags refFlags
	matched := make([]bool, len(c.Values))
	if mf.RefType != "" {
		var err error
		ids, matched, flags, err = b.elementRefs(c, f, mf.RefType, mf.RefTitles)
		if err != nil {
			return fv, err
		}
	} else {
		for _, v := range c.Values {
			if err := b.noOps(c, v, true); err != nil {
				return fv, err
			}
			flags.empty = flags.empty || v.Op == "empty"
			flags.present = flags.present || v.Op == "present"
		}
	}
	fv.empty, fv.present = flags.empty, flags.present
	if len(flags.subs) > 0 {
		// Sottoquery annidate (più di SubqueryMaxIDs elementi).
		fv.vals = append(fv.vals, bval{op: "in", subs: flags.subs})
	} else if flags.sub && len(ids) == 0 {
		// La sottoquery non trova niente: la condizione non vale per nessun elemento.
		fv.vals = append(fv.vals, bval{op: "in", ids: []string{}})
	}
	var extra map[string][]string
	if mf.Lookup != "" {
		var err error
		if extra, err = b.lookupNames(mf.Lookup, lowerAll(c.Values)); err != nil {
			return fv, err
		}
	}
	for i, v := range c.Values {
		if v.Op != "eq" {
			continue
		}
		got := extra[strings.ToLower(v.A)]
		ids = append(ids, got...)
		if len(got) == 0 && !matched[i] {
			return fv, b.err(v.Pos, v.End, "«%s» non trovato per «%s»", v.A, c.Name)
		}
	}
	if ids = uniq(ids); len(ids) > 0 {
		fv.vals = append(fv.vals, bval{op: "in", ids: ids})
	}
	return fv, nil
}

// bindModule: campo di un modulo (team, applicazione, asset, richiesta, scadenza).
func (b *binder) bindModule(f *qfield, c *QClause) (cond, error) {
	mf := f.mod
	var fv fieldVals
	var err error
	if mf.Kind == "date" {
		fv, err = b.moduleDateVals(f, c)
	} else {
		fv, err = b.moduleRefVals(f, c)
	}
	if err != nil {
		return cond{}, err
	}
	vals, empty, present := fv.vals, fv.empty, fv.present
	src := "(" + mf.Source + ") src"
	exists := func(sb *element.Sqlb, inner string) string {
		return "exists (select 1 from " + src + " where src.element_id = e.id and " + inner + " offset 0)"
	}
	cd := cond{pred: func(sb *element.Sqlb) string {
		return sb.Row(func() string {
			var ors []string
			if len(vals) > 0 {
				ors = append(ors, exists(sb, orSQL(sb, "src.v", vals)))
			}
			if present {
				ors = append(ors, exists(sb, "src.v is not null"))
			}
			if empty {
				ors = append(ors, "not "+exists(sb, "src.v is not null"))
			}
			if len(ors) == 0 {
				return "false"
			}
			if len(ors) == 1 {
				return ors[0]
			}
			return "(" + strings.Join(ors, " or ") + ")"
		})
	}}
	if !empty {
		cd.res = func(sb *element.Sqlb) string {
			if present && len(vals) == 0 {
				return "select src.element_id from " + src + " where src.v is not null"
			}
			return "select src.element_id from " + src + " where " + orSQL(sb, "src.v", vals)
		}
	}
	return cd, nil
}

func (b *binder) bindText(pl *plan) error {
	var plain []string
	var prefix []string
	for _, t := range b.q.Text {
		if t.Quoted {
			plain = append(plain, `"`+t.Text+`"`)
			continue
		}
		if strings.HasSuffix(t.Text, "*") && len(t.Text) > 1 {
			w := strings.ToLower(strings.TrimRight(t.Text, "*"))
			var sb strings.Builder
			for _, r := range w {
				if isLetterOrDigit(r) {
					sb.WriteRune(r)
				}
			}
			if sb.Len() > 0 {
				prefix = append(prefix, sb.String()+":*")
			}
			continue
		}
		plain = append(plain, t.Text)
	}
	pl.text = strings.Join(plain, " ")
	pl.prefix = strings.Join(prefix, " & ")
	if pl.prefix == "" && len(b.q.Text) == 1 && !b.q.Text[0].Quoted {
		if k := strings.ToUpper(pl.text); visibility.KeyRe.MatchString(k) {
			pl.key = &keyRef{ref: k}
		}
	}
	return nil
}

func isLetterOrDigit(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }

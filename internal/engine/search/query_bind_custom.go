package search

import (
	"strings"

	"regia/internal/engine/config"
	"regia/internal/engine/element"
	"regia/internal/engine/visibility"
)

// fieldVals sono i valori validati di una clausola, più i flag «vuoto» e «presente».
type fieldVals struct {
	vals           []bval
	empty, present bool
}

// flag registra «vuoto» o «presente»; restituisce false per ogni altro valore.
func (fv *fieldVals) flag(op string) bool {
	switch op {
	case "empty":
		fv.empty = true
	case "present":
		fv.present = true
	default:
		return false
	}
	return true
}

// customText: un valore di testo vale com'è scritto; con un asterisco davanti, in fondo o da tutte e due le
// parti («*acme*») basta che il testo lo contenga, senza badare a maiuscole e accenti. Gli intervalli hanno
// estremi opzionali.
func customText(c *QClause) fieldVals {
	var fv fieldVals
	for _, v := range c.Values {
		switch v.Op {
		case "empty", "present":
			fv.flag(v.Op)
		case "range":
			fv.vals = append(fv.vals, bval{op: "range", a: v.A, bb: v.B, hasA: v.A != "", hasB: v.B != ""})
		default:
			op, a := v.Op, v.A
			if pattern, ok := textPattern(a); ok && op == "eq" {
				op, a = "like", pattern
			}
			fv.vals = append(fv.vals, bval{op: op, a: a})
		}
	}
	return fv
}

// textPattern traduce gli asterischi ai bordi di un testo in un modello «like»; false se non ce ne sono.
func textPattern(s string) (string, bool) {
	word := strings.Trim(s, "*")
	if word == s || word == "" {
		return "", false
	}
	pattern := strings.NewReplacer(`\`, `\\`, "%", `\%`, "_", `\_`).Replace(word)
	if strings.HasPrefix(s, "*") {
		pattern = "%" + pattern
	}
	if strings.HasSuffix(s, "*") {
		pattern += "%"
	}
	return pattern, true
}

// splitFlags separa i valori già validati dai flag «vuoto» e «presente».
func splitFlags(in []bval) fieldVals {
	var fv fieldVals
	for _, v := range in {
		if !fv.flag(v.op) {
			fv.vals = append(fv.vals, v)
		}
	}
	return fv
}

// customBool accetta solo sì/no (e sinonimi), vuoto e presente.
func (b *binder) customBool(c *QClause) (fieldVals, error) {
	var fv fieldVals
	for _, v := range c.Values {
		switch v.Op {
		case "empty", "present":
			fv.flag(v.Op)
		case "eq":
			switch strings.ToLower(v.A) {
			case "sì", "si", "vero", "yes", "true", "1":
				fv.vals = append(fv.vals, bval{op: "eq", a: 1.0})
			case "no", "falso", "false", "0":
				fv.vals = append(fv.vals, bval{op: "eq", a: 0.0})
			default:
				return fv, b.err(v.Pos, v.End, "per «%s» scrivi sì oppure no", c.Name)
			}
		default:
			return fv, b.err(v.Pos, v.End, "per «%s» scrivi sì oppure no", c.Name)
		}
	}
	return fv, nil
}

// namedIDs risolve per nome i valori «uguale» di una clausola (opzioni, gruppi): query, parametri e messaggio
// di errore cambiano per tipo di campo, il resto è comune.
func (b *binder) namedIDs(c *QClause, query, missing string, extra ...any) (fieldVals, error) {
	var fv fieldVals
	var names []string
	for _, v := range c.Values {
		if err := b.noOps(c, v, true); err != nil {
			return fv, err
		}
		if !fv.flag(v.Op) {
			names = append(names, strings.ToLower(v.A))
		}
	}
	if len(names) == 0 {
		return fv, nil
	}
	m, err := b.lookupNames(query, append([]any{names}, extra...)...)
	if err != nil {
		return fv, err
	}
	var ids []string
	for _, v := range c.Values {
		if v.Op != "eq" {
			continue
		}
		if len(m[strings.ToLower(v.A)]) == 0 {
			return fv, b.err(v.Pos, v.End, missing, v.A)
		}
		ids = append(ids, m[strings.ToLower(v.A)]...)
	}
	fv.vals = append(fv.vals, bval{op: "in", ids: uniq(ids)})
	return fv, nil
}

// customEnum risolve le opzioni dell'elenco del campo; il messaggio d'errore nomina il campo.
func (b *binder) customEnum(c *QClause, cf *customField) (fieldVals, error) {
	var fv fieldVals
	var names []string
	for _, v := range c.Values {
		if err := b.noOps(c, v, true); err != nil {
			return fv, err
		}
		if !fv.flag(v.Op) {
			names = append(names, strings.ToLower(v.A))
		}
	}
	if len(names) == 0 {
		return fv, nil
	}
	m, err := b.lookupNames(`select id::text, lower(name) from options where option_set_id = $2::uuid and lower(name) = any($1)`, names, *cf.OptionSetID)
	if err != nil {
		return fv, err
	}
	var ids []string
	for _, v := range c.Values {
		if v.Op != "eq" {
			continue
		}
		if len(m[strings.ToLower(v.A)]) == 0 {
			return fv, b.err(v.Pos, v.End, "«%s» non è un'opzione di %s", v.A, cf.Name)
		}
		ids = append(ids, m[strings.ToLower(v.A)]...)
	}
	fv.vals = append(fv.vals, bval{op: "in", ids: uniq(ids)})
	return fv, nil
}

// customElement risolve i riferimenti a elementi, limitati al tipo se il campo ne ammette uno solo.
func (b *binder) customElement(c *QClause, f *qfield, cf *customField) (fieldVals, error) {
	var fv fieldVals
	refType := ""
	if len(cf.Settings.Types) == 1 {
		refType = cf.Settings.Types[0]
	}
	ids, matched, flags, err := b.elementRefs(c, f, refType, false)
	if err != nil {
		return fv, err
	}
	for i, v := range c.Values {
		if v.Op == "eq" && !matched[i] {
			if k := refKey(v); !visibility.KeyRe.MatchString(k) && !config.UuidRe.MatchString(k) {
				return fv, b.err(v.Pos, v.End, "«%s» non è una chiave: scrivi ad esempio DEM-12", v.A)
			}
			return fv, b.err(v.Pos, v.End, "elemento «%s» inesistente", v.A)
		}
	}
	fv.empty, fv.present = flags.empty, flags.present
	if len(ids) > 0 || flags.sub {
		fv.vals = append(fv.vals, bval{op: "in", ids: ids, subs: flags.subs})
	}
	return fv, nil
}

// customVals valida i valori della clausola secondo il tipo del campo personalizzato.
func (b *binder) customVals(f *qfield, c *QClause) (fieldVals, error) {
	cf := f.custom
	switch cf.qkind() {
	case qkText:
		return customText(c), nil
	case qkNumber:
		nv, err := b.numbers(c, f, false)
		if err != nil {
			return fieldVals{}, err
		}
		return splitFlags(nv), nil
	case qkBool:
		return b.customBool(c)
	case qkDate:
		dv, err := b.dates(c, f)
		if err != nil {
			return fieldVals{}, err
		}
		return splitFlags(dv), nil
	case qkEnum:
		return b.customEnum(c, cf)
	case qkMember:
		ids, flags, err := b.members(c, f)
		if err != nil {
			return fieldVals{}, err
		}
		fv := fieldVals{empty: flags.empty, present: flags.present}
		if len(ids) > 0 {
			fv.vals = append(fv.vals, bval{op: "in", ids: ids})
		}
		return fv, nil
	case qkGroup:
		return b.namedIDs(c, `select id::text, lower(name) from groups where lower(name) = any($1)`, "gruppo «%s» inesistente")
	case qkElement:
		return b.customElement(c, f, cf)
	}
	return fieldVals{}, nil
}

// bindCustom: campo personalizzato, filtrato sull'indice tipizzato element_values.
func (b *binder) bindCustom(f *qfield, c *QClause) (cond, error) {
	cf := f.custom
	col := "v." + cf.col()
	fv, err := b.customVals(f, c)
	if err != nil {
		return cond{}, err
	}
	vals, empty, present := fv.vals, fv.empty, fv.present
	fieldID := cf.ID
	exists := func(sb *element.Sqlb, inner string) string {
		s := "exists (select 1 from element_values v where v.tenant_id = e.tenant_id and v.element_id = e.id and v.field_id = " + sb.Arg(fieldID) + "::uuid"
		if inner != "" {
			s += " and " + inner
		}
		return s + " offset 0)"
	}
	cd := cond{pred: func(sb *element.Sqlb) string {
		return sb.Row(func() string {
			var ors []string
			if len(vals) > 0 {
				ors = append(ors, exists(sb, orSQL(sb, col, vals)))
			}
			if present {
				ors = append(ors, exists(sb, ""))
			}
			if empty {
				ors = append(ors, "not "+exists(sb, ""))
			}
			if len(ors) == 1 {
				return ors[0]
			}
			return "(" + strings.Join(ors, " or ") + ")"
		})
	}}
	if !empty {
		cd.res = func(sb *element.Sqlb) string {
			if lo, loIncl, hi, hiIncl, ok := numRange(col, vals, present); ok {
				// Intervallo su un numero: field_num_match (migrazione 0032) usa l'indice anche con la RLS.
				return "select field_num_match(" + sb.Arg(fieldID) + "::uuid, " + sb.Arg(lo) + "::numeric, " + sb.Arg(loIncl) + "::boolean, " +
					sb.Arg(hi) + "::numeric, " + sb.Arg(hiIncl) + "::boolean)"
			}
			s := "select v.element_id from element_values v where v.field_id = " + sb.Arg(fieldID) + "::uuid"
			if !present {
				s += " and " + orSQL(sb, col, vals)
			}
			return s
		}
	}
	return cd, nil
}

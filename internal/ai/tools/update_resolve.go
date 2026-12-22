package tools

import (
	"context"
	"fmt"
	"slices"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"regia/internal/ai/internal/aisql"
	"regia/internal/engine"
	"regia/internal/platform/clip"
)

var meWords = []string{"me", "io", "me stesso", "me stessa", "myself"}

type person struct{ id, name, email string }

// people legge le righe delle due ricerche di persone, che hanno le stesse colonne.
func people[T aisql.FindMembersExactRow | aisql.FindMembersLikeRow](rows []T) []person {
	out := make([]person, len(rows))
	for i, r := range rows {
		m := aisql.FindMembersExactRow(r)
		out[i] = person{id: m.ID, name: m.DisplayName, email: m.Email}
	}
	return out
}

// resolveMember trova un solo membro attivo per id, nome o email (anche un pezzo del nome, se
// il nome intero non c'è). Nessuno o più di uno: un errore che il modello legge e corregge.
func resolveMember(ctx context.Context, tx pgx.Tx, env Env, who string) (string, string, error) {
	who = strings.TrimSpace(who)
	if slices.Contains(meWords, strings.ToLower(who)) {
		if env.Actor.MemberID == "" {
			return "", "", bad("«%s» vale solo per una persona", who)
		}
		return env.Actor.MemberID, memberName(ctx, tx, env.Actor.MemberID), nil
	}
	if who == "" || utf8.RuneCountInString(who) > 200 {
		return "", "", bad("indica la persona con il nome o l'email")
	}
	q := aisql.New(tx)
	exact, err := q.FindMembersExact(ctx, who)
	found := people(exact)
	if err == nil && len(found) == 0 {
		like := "%" + strings.NewReplacer(`\`, `\\`, "%", `\%`, "_", `\_`).Replace(who) + "%"
		var rows []aisql.FindMembersLikeRow
		rows, err = q.FindMembersLike(ctx, like)
		found = people(rows)
	}
	if err != nil {
		return "", "", err
	}
	switch len(found) {
	case 0:
		return "", "", bad("nessuna persona attiva corrisponde a «%s»: usa il nome completo o l'email", clip.Ellipsis(who, 80))
	case 1:
		return found[0].id, found[0].name, nil
	}
	var names []string
	for i, p := range found {
		if i == 5 {
			names = append(names, "…")
			break
		}
		n := p.name
		if p.email != "" {
			n += " <" + p.email + ">"
		}
		names = append(names, n)
	}
	return "", "", bad("«%s» corrisponde a più persone (%s): indica il nome completo o l'email", clip.Ellipsis(who, 80), strings.Join(names, ", "))
}

func memberName(ctx context.Context, tx pgx.Tx, id string) string {
	if id == "" {
		return ""
	}
	name, _ := aisql.New(tx).MemberDisplayNameByText(ctx, id)
	return name
}

func currentManager(ctx context.Context, tx pgx.Tx, elementID, role string) string {
	shs, err := engine.Stakeholders(ctx, tx, elementID)
	if err != nil {
		return ""
	}
	var names []string
	for _, sh := range shs {
		if sh.Role == role && sh.Name != "" {
			names = append(names, sh.Name)
		}
	}
	return strings.Join(names, ", ")
}

// before è «(prima: X)» quando il valore cambia.
func before(old, now string) string {
	if old == "" {
		old = "nessuno"
	}
	if old == now {
		return " (è già così)"
	}
	return " (prima: " + old + ")"
}

// memberFieldsHint suggerisce i campi persona del tipo, se ce ne sono.
func memberFieldsHint(defs []engine.FieldDef) string {
	var keys []string
	for _, d := range defs {
		if d.DataType == "member" && !d.Archived {
			keys = append(keys, fmt.Sprintf("%s («%s»)", d.Key, d.Name))
		}
	}
	if len(keys) == 0 {
		return ""
	}
	return "; i campi persona del tipo, da indicare in «fields», sono: " + strings.Join(keys, ", ")
}

// resolveFields porta le chiavi (o i nomi) dei campi alle chiavi vere del tipo e i valori alla
// forma del motore: persone e opzioni degli elenchi diventano id. Restituisce anche le righe del
// riepilogo («Priorità: Alta»). Il resto della validazione è del motore (CheckUpdate). I valori
// dipendono dal tipo di elemento (campi personalizzati): per questo restano mappe.
func resolveFields(ctx context.Context, tx pgx.Tx, env Env, el *engine.Element, defs []engine.FieldDef, in map[string]any) (map[string]any, []string, error) {
	keys := make([]string, 0, len(in))
	for k := range in {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := map[string]any{}
	var labels []string
	for _, k := range keys {
		i := slices.IndexFunc(defs, func(d engine.FieldDef) bool {
			return !d.Archived && (d.Key == k || strings.EqualFold(d.Key, strings.TrimSpace(k)) || strings.EqualFold(d.Name, strings.TrimSpace(k)))
		})
		if i < 0 {
			return nil, nil, bad("%s (%s) non ha il campo «%s»; %s", ref(el).Key, el.TypeName, clip.Ellipsis(k, 80), fieldList(defs))
		}
		d := defs[i]
		if _, dup := out[d.Key]; dup {
			return nil, nil, bad("il campo «%s» è indicato due volte", d.Name)
		}
		v, label, err := resolveValue(ctx, tx, env, d, in[k])
		if err != nil {
			return nil, nil, err
		}
		out[d.Key] = v
		labels = append(labels, d.Name+": "+label)
	}
	return out, labels, nil
}

func fieldList(defs []engine.FieldDef) string {
	var keys []string
	for _, d := range defs {
		if !d.Archived {
			keys = append(keys, fmt.Sprintf("%s («%s», %s)", d.Key, d.Name, d.DataType))
		}
	}
	if len(keys) == 0 {
		return "il tipo non ha campi"
	}
	if len(keys) > 40 {
		keys = append(keys[:40], "…")
	}
	return "campi del tipo: " + strings.Join(keys, ", ")
}

func emptyValue(v any) bool {
	switch x := v.(type) {
	case nil:
		return true
	case string:
		return strings.TrimSpace(x) == ""
	case []any:
		return len(x) == 0
	}
	return false
}

// resolveValue normalizza un valore per il campo (uno o, per i campi multipli, un elenco).
func resolveValue(ctx context.Context, tx pgx.Tx, env Env, d engine.FieldDef, v any) (any, string, error) {
	if emptyValue(v) {
		return nil, "vuoto", nil
	}
	list, isList := v.([]any)
	if !isList {
		list = []any{v}
	}
	if isList && !d.Multi && len(list) > 1 {
		return nil, "", bad("il campo «%s» accetta un solo valore", d.Name)
	}
	vals := make([]any, 0, len(list))
	var shown []string
	for _, one := range list {
		val, label, err := resolveOne(ctx, tx, env, d, one)
		if err != nil {
			return nil, "", err
		}
		vals = append(vals, val)
		shown = append(shown, label)
	}
	if !d.Multi {
		return vals[0], shown[0], nil
	}
	return vals, strings.Join(shown, ", "), nil
}

func resolveOne(ctx context.Context, tx pgx.Tx, env Env, d engine.FieldDef, v any) (any, string, error) {
	s, isText := v.(string)
	s = strings.TrimSpace(s)
	switch d.DataType {
	case "member":
		if !isText {
			return nil, "", bad("per «%s» serve una persona (nome o email)", d.Name)
		}
		id, name, err := resolveMember(ctx, tx, env, s)
		return id, name, err
	case "enum", "version":
		if !isText || d.OptionSetID == nil {
			return nil, "", bad("per «%s» serve il nome di un'opzione", d.Name)
		}
		rows, err := aisql.New(tx).EnumOptions(ctx, *d.OptionSetID)
		if err != nil {
			return nil, "", err
		}
		var names []string
		for _, o := range rows {
			if o.ID == strings.ToLower(s) || strings.EqualFold(o.Name, s) {
				return o.ID, o.Name, nil
			}
			names = append(names, o.Name)
		}
		return nil, "", bad("«%s» non è un'opzione di «%s»; opzioni: %s", clip.Ellipsis(s, 80), d.Name, strings.Join(names, ", "))
	case "boolean":
		if b, ok := v.(bool); ok {
			return b, yesNo(b), nil
		}
		switch strings.ToLower(s) {
		case "sì", "si", "vero", "true", "yes":
			return true, yesNo(true), nil
		case "no", "falso", "false":
			return false, yesNo(false), nil
		}
		return nil, "", bad("per «%s» serve sì o no", d.Name)
	}
	if isText {
		return s, "«" + clip.Ellipsis(s, 80) + "»", nil
	}
	if m, ok := v.(map[string]any); ok {
		return v, strings.TrimSpace(fmt.Sprintf("%v %v", m["amount"], m["currency"])), nil
	}
	return v, fmt.Sprint(v), nil
}

func yesNo(b bool) string {
	if b {
		return "sì"
	}
	return "no"
}

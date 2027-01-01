package architecture

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/architecture/internal/archsql"
)

// cleanAttrs valida gli attributi rispetto allo schema del tipo: chiavi note, valori
// degli elenchi ammessi, numeri e sì/no; i valori vuoti si tolgono.
func cleanAttrs(schema *AttrSchema, in map[string]any) (map[string]any, error) {
	out := map[string]any{}
	if len(in) == 0 {
		return out, nil
	}
	if schema == nil || len(schema.Fields) == 0 {
		return nil, engine.InvalidCode("validation.architecture.relation_no_attrs", "attrs", "questo tipo di relazione non ha attributi")
	}
	fields := map[string]AttrField{}
	for _, f := range schema.Fields {
		fields[f.Key] = f
	}
	for k, v := range in {
		f, ok := fields[k]
		if !ok {
			return nil, engine.InvalidParams("validation.architecture.relation_attr_unknown", "attrs", map[string]any{"key": k}, "attributo %q non previsto dal tipo di relazione", k)
		}
		if v == nil {
			continue
		}
		val, keep, err := cleanAttrValue(f, k, v)
		if err != nil {
			return nil, err
		}
		if keep {
			out[k] = val
		}
	}
	return out, nil
}

// cleanAttrValue valida un solo attributo secondo il suo tipo; keep false se il valore è vuoto e va tolto.
func cleanAttrValue(f AttrField, k string, v any) (val any, keep bool, err error) {
	switch f.Kind {
	case "number":
		return cleanNumberAttr(f, v)
	case "bool":
		return cleanBoolAttr(f, v)
	}
	return cleanTextAttr(f, k, v)
}

// cleanNumberAttr accetta numeri e stringhe numeriche (anche con la virgola).
func cleanNumberAttr(f AttrField, v any) (any, bool, error) {
	switch x := v.(type) {
	case float64:
		return x, true, nil
	case string:
		if strings.TrimSpace(x) == "" {
			return nil, false, nil
		}
		n, err := strconv.ParseFloat(strings.ReplaceAll(strings.TrimSpace(x), ",", "."), 64)
		if err != nil {
			return nil, false, engine.InvalidParams("validation.architecture.attr_not_number", "attrs", map[string]any{"name": f.Name, "value": x}, "%s: %q non è un numero", f.Name, x)
		}
		return n, true, nil
	}
	return nil, false, engine.Required("attrs", "%s: serve un numero", f.Name)
}

// cleanBoolAttr accetta booleani e stringhe sì/no.
func cleanBoolAttr(f AttrField, v any) (any, bool, error) {
	switch x := v.(type) {
	case bool:
		return x, true, nil
	case string:
		b, ok := parseBool(x)
		if !ok {
			return nil, false, engine.InvalidParams("validation.architecture.attr_not_yesno", "attrs", map[string]any{"name": f.Name, "value": x}, "%s: %q non è sì o no", f.Name, x)
		}
		return b, true, nil
	}
	return nil, false, engine.InvalidParams("validation.architecture.attr_yesno_required", "attrs", map[string]any{"name": f.Name}, "%s: serve sì o no", f.Name)
}

// cleanTextAttr normalizza i testi e controlla i valori degli elenchi.
func cleanTextAttr(f AttrField, k string, v any) (any, bool, error) {
	str, ok := v.(string)
	if !ok {
		str = fmt.Sprint(v)
	}
	str = strings.TrimSpace(str)
	if str == "" {
		return nil, false, nil
	}
	if len(str) > 500 {
		return nil, false, engine.TooLong("attrs", 500, "%s: massimo 500 caratteri", f.Name)
	}
	if f.Kind == "enum" {
		if k == "criticality" {
			if c, ok := normCriticality(str); ok && c != "" {
				str = c
			}
		}
		found := ""
		for _, val := range f.Values {
			if strings.EqualFold(val, str) {
				found = val
			}
		}
		if found == "" {
			return nil, false, engine.InvalidValue("attrs", "%s: valore %q non ammesso (%s)", f.Name, str, strings.Join(f.Values, ", "))
		}
		str = found
	}
	return str, true, nil
}

func parseBool(s string) (bool, bool) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "sì", "si", "yes", "true", "1", "x":
		return true, true
	case "no", "false", "0", "":
		return false, true
	}
	return false, false
}

// relationAudit è il contenuto della traccia di una modifica o cancellazione di relazione.
type relationAudit struct {
	Type string `json:"type"`
}

// relationDeletedAudit dice anche che cosa univa la relazione tolta: due identificativi, che il registro mostra con il
// nome solo a chi può vedere gli elementi.
type relationDeletedAudit struct {
	relationAudit
	From string `json:"from"`
	To   string `json:"to"`
}

// UpdateRelation sostituisce gli attributi di una relazione dopo averli ripuliti con lo schema del suo tipo; serve PermWrite.
func (s *Service) UpdateRelation(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, attrs map[string]any) (*Relation, error) {
	if !actor.Has(PermWrite) {
		return nil, engine.ErrForbidden
	}
	rel, err := relationByID(ctx, tx, id)
	if err != nil {
		return nil, err
	}
	rt, err := relationType(ctx, tx, rel.Type)
	if err != nil {
		return nil, err
	}
	clean, err := cleanAttrs(rt.Schema, attrs)
	if err != nil {
		return nil, err
	}
	cleanJSON, err := json.Marshal(clean)
	if err != nil {
		return nil, err
	}
	if err := archsql.New(tx).SetRelationAttrs(ctx, archsql.SetRelationAttrsParams{ID: id, Attrs: cleanJSON}); err != nil {
		return nil, err
	}
	if err := engine.AddActivity(ctx, tx, rel.SourceID, actor.MemberID, "relation", rel.Type+".attrs", struct {
		Target string         `json:"target"`
		Attrs  map[string]any `json:"attrs"`
	}{rel.TargetID, clean}, nil); err != nil {
		return nil, err
	}
	if err := s.auditEA(ctx, tx, actor, "relation.update", "relation", id, relationAudit{rel.Type}); err != nil {
		return nil, err
	}
	return relationByID(ctx, tx, id)
}

// DeleteRelation elimina una relazione e lascia traccia nell'attività dell'elemento di partenza e nel registro; serve PermWrite.
func (s *Service) DeleteRelation(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string) error {
	if !actor.Has(PermWrite) {
		return engine.ErrForbidden
	}
	rel, err := relationByID(ctx, tx, id)
	if err != nil {
		return err
	}
	if err := archsql.New(tx).DeleteRelation(ctx, id); err != nil {
		return err
	}
	if err := engine.AddActivity(ctx, tx, rel.SourceID, actor.MemberID, "relation", "removed", nil, struct {
		Target string `json:"target"`
	}{rel.TargetID}); err != nil {
		return err
	}
	return s.auditEA(ctx, tx, actor, "relation.delete", "relation", id, relationDeletedAudit{relationAudit{rel.Type}, rel.SourceID, rel.TargetID})
}

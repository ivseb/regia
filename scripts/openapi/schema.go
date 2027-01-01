package main

import (
	"go/types"
	"reflect"
	"sort"
	"strings"
)

// schemaGen traduce i tipi Go nello schema JSON che encoding/json produce.
// Le struct con nome diventano componenti; il resto resta nel punto d'uso.
type schemaGen struct {
	components map[string]map[string]any // chiave: tipo completo, valore: schema
	named      map[string]*types.Named
	pending    map[string]bool
	loose      map[string]bool // «Tipo.campo» che resta senza schema preciso
}

func newSchemaGen() *schemaGen {
	return &schemaGen{
		components: map[string]map[string]any{},
		named:      map[string]*types.Named{},
		pending:    map[string]bool{},
		loose:      map[string]bool{},
	}
}

const refPrefix = "#/components/schemas/"

func ref(key string) map[string]any { return map[string]any{"$ref": refPrefix + key} }

// schema restituisce lo schema di t. Gli schemi liberi sono mappe vuote.
func (g *schemaGen) schema(t types.Type) map[string]any {
	t = types.Unalias(t)
	switch x := t.(type) {
	case *types.Named:
		return g.namedSchema(x)
	case *types.Basic:
		return basicSchema(x)
	case *types.Pointer:
		return nullable(g.schema(x.Elem()))
	case *types.Slice:
		return g.listSchema(x.Elem())
	case *types.Array:
		return g.listSchema(x.Elem())
	case *types.Map:
		return g.mapSchema(x)
	case *types.Struct:
		return g.structSchema(x, "")
	}
	return map[string]any{}
}

func (g *schemaGen) listSchema(elem types.Type) map[string]any {
	if b, ok := types.Unalias(elem).(*types.Basic); ok && b.Kind() == types.Uint8 {
		return map[string]any{"type": "string", "format": "byte"}
	}
	return map[string]any{"type": "array", "items": g.schema(elem)}
}

func (g *schemaGen) mapSchema(m *types.Map) map[string]any {
	extra := any(true)
	if !isInterface(m.Elem()) {
		extra = g.schema(m.Elem())
	}
	return map[string]any{"type": "object", "additionalProperties": extra}
}

func basicSchema(b *types.Basic) map[string]any {
	switch info := b.Info(); {
	case info&types.IsBoolean != 0:
		return map[string]any{"type": "boolean"}
	case info&types.IsString != 0:
		return map[string]any{"type": "string"}
	case info&types.IsInteger != 0:
		s := map[string]any{"type": "integer"}
		switch b.Kind() {
		case types.Int32:
			s["format"] = "int32"
		case types.Int, types.Int64:
			s["format"] = "int64"
		}
		return s
	case info&types.IsFloat != 0:
		return map[string]any{"type": "number"}
	}
	return map[string]any{}
}

// nullable aggiunge null: i puntatori Go diventano null nel JSON.
func nullable(s map[string]any) map[string]any {
	if len(s) == 0 {
		return s
	}
	if _, ok := s["$ref"]; ok {
		return map[string]any{"oneOf": []any{s, map[string]any{"type": "null"}}}
	}
	if t, ok := s["type"].(string); ok {
		out := map[string]any{}
		for k, v := range s {
			out[k] = v
		}
		out["type"] = []any{t, "null"}
		return out
	}
	return s
}

func (g *schemaGen) namedSchema(n *types.Named) map[string]any {
	if n.Obj().Pkg() != nil {
		switch n.Obj().Pkg().Path() + "." + n.Obj().Name() {
		case "time.Time":
			return map[string]any{"type": "string", "format": "date-time"}
		case "time.Duration":
			return map[string]any{"type": "integer", "format": "int64"}
		}
	}
	switch customEncoding(n) {
	case encodesJSON:
		return map[string]any{}
	case encodesText:
		return map[string]any{"type": "string"}
	}
	if _, ok := n.Underlying().(*types.Struct); !ok {
		return g.schema(n.Underlying())
	}
	key := types.TypeString(n, nil)
	if _, done := g.components[key]; !done && !g.pending[key] {
		g.pending[key] = true
		g.named[key] = n
		g.components[key] = g.structSchema(n.Underlying().(*types.Struct), types.TypeString(n, func(p *types.Package) string { return p.Name() }))
		delete(g.pending, key)
	}
	return ref(key)
}

type encoding int

const (
	encodesDefault encoding = iota
	encodesJSON
	encodesText
)

// customEncoding dice se il tipo si serializza con MarshalJSON o MarshalText propri.
func customEncoding(t types.Type) encoding {
	for _, cand := range []types.Type{t, types.NewPointer(t)} {
		set := types.NewMethodSet(cand)
		if set.Lookup(nil, "MarshalJSON") != nil {
			return encodesJSON
		}
	}
	for _, cand := range []types.Type{t, types.NewPointer(t)} {
		if types.NewMethodSet(cand).Lookup(nil, "MarshalText") != nil {
			return encodesText
		}
	}
	return encodesDefault
}

type jsonField struct {
	name     string
	typ      types.Type
	required bool
	asString bool
}

// structSchema legge i campi come encoding/json: tag, omitempty, incorporati.
func (g *schemaGen) structSchema(st *types.Struct, owner string) map[string]any {
	props := map[string]any{}
	var required []string
	for _, f := range jsonFields(st, map[*types.Struct]bool{}) {
		s := g.schema(f.typ)
		if f.asString {
			s = map[string]any{"type": "string"}
		}
		props[f.name] = s
		if isLoose(f.typ) {
			g.loose[owner+"."+f.name] = true
		}
		if f.required {
			required = append(required, f.name)
		}
	}
	out := map[string]any{"type": "object"}
	if len(props) > 0 {
		out["properties"] = props
	}
	if len(required) > 0 {
		sort.Strings(required)
		out["required"] = required
	}
	return out
}

// jsonFields elenca i campi visibili al JSON. I campi propri hanno la precedenza
// su quelli incorporati con lo stesso nome (come in encoding/json, senza il
// calcolo completo della profondità).
func jsonFields(st *types.Struct, seen map[*types.Struct]bool) []jsonField {
	if seen[st] {
		return nil
	}
	seen[st] = true
	var own, embedded []jsonField
	for i := 0; i < st.NumFields(); i++ {
		f := st.Field(i)
		name, opts, skip := parseTag(st.Tag(i), f.Name())
		if skip {
			continue
		}
		if f.Anonymous() && name == "" {
			if inner := embeddedStruct(f.Type()); inner != nil {
				embedded = append(embedded, jsonFields(inner, seen)...)
				continue
			}
		}
		if !f.Exported() {
			continue
		}
		if name == "" {
			name = f.Name()
		}
		own = append(own, jsonField{name: name, typ: f.Type(), required: !opts["omitempty"] && !opts["omitzero"], asString: opts["string"] && isScalar(f.Type())})
	}
	used := map[string]bool{}
	for _, f := range own {
		used[f.name] = true
	}
	for _, f := range embedded {
		if !used[f.name] {
			own = append(own, f)
		}
	}
	return own
}

func embeddedStruct(t types.Type) *types.Struct {
	if p, ok := types.Unalias(t).(*types.Pointer); ok {
		t = p.Elem()
	}
	st, _ := types.Unalias(t).Underlying().(*types.Struct)
	return st
}

// parseTag legge il tag json; name vuoto vale «nome del campo».
func parseTag(tag, field string) (name string, opts map[string]bool, skip bool) {
	raw, ok := reflect.StructTag(tag).Lookup("json")
	if !ok {
		return "", map[string]bool{}, false
	}
	if raw == "-" {
		return "", nil, true
	}
	parts := strings.Split(raw, ",")
	opts = map[string]bool{}
	for _, o := range parts[1:] {
		opts[o] = true
	}
	return parts[0], opts, false
}

func isScalar(t types.Type) bool {
	b, ok := types.Unalias(t).Underlying().(*types.Basic)
	return ok && b.Info()&(types.IsBoolean|types.IsNumeric|types.IsString) != 0
}

// isLoose dice se il tipo non permette uno schema preciso: interfacce,
// RawMessage e tipi con MarshalJSON proprio, anche dentro liste e mappe.
func isLoose(t types.Type) bool {
	t = types.Unalias(t)
	switch x := t.(type) {
	case *types.Pointer:
		return isLoose(x.Elem())
	case *types.Slice:
		return isLoose(x.Elem())
	case *types.Array:
		return isLoose(x.Elem())
	case *types.Map:
		return isLoose(x.Elem())
	case *types.Named:
		if p := x.Obj().Pkg(); p != nil && p.Path() == "time" && x.Obj().Name() == "Time" {
			return false
		}
		if customEncoding(x) == encodesJSON {
			return true
		}
		return isLoose(x.Underlying())
	case *types.Interface, *types.TypeParam:
		return true
	}
	return false
}

// shortName è il nome breve del tipo con i suoi argomenti: ItemsOut_Campaign.
func shortName(t types.Type) string {
	t = types.Unalias(t)
	switch x := t.(type) {
	case *types.Named:
		name := x.Obj().Name()
		if args := x.TypeArgs(); args != nil {
			for i := 0; i < args.Len(); i++ {
				name += "_" + shortName(args.At(i))
			}
		}
		return name
	case *types.Pointer:
		return shortName(x.Elem())
	case *types.Slice:
		return "List" + shortName(x.Elem())
	case *types.Map:
		return "Map" + shortName(x.Elem())
	case *types.Basic:
		return x.Name()
	}
	return "Any"
}

// componentNames assegna un nome univoco a ogni componente: il breve se basta,
// altrimenti con i segmenti del percorso del pacchetto, finché non coincide più nulla.
func (g *schemaGen) componentNames() map[string]string {
	keys := make([]string, 0, len(g.named))
	for k := range g.named {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	names := map[string]string{}
	for _, k := range keys {
		names[k] = sanitize(shortName(g.named[k]))
	}
	for depth := 1; depth < 8; depth++ {
		groups := map[string][]string{}
		for k, n := range names {
			groups[n] = append(groups[n], k)
		}
		clash := false
		for _, group := range groups {
			if len(group) < 2 {
				continue
			}
			clash = true
			for _, k := range group {
				names[k] = sanitize(qualify(g.named[k], depth))
			}
		}
		if !clash {
			break
		}
	}
	return names
}

func qualify(n *types.Named, depth int) string {
	path := ""
	if n.Obj().Pkg() != nil {
		path = n.Obj().Pkg().Path()
	}
	segs := strings.Split(path, "/")
	segs = segs[max(0, len(segs)-depth):]
	return strings.Join(segs, "_") + "_" + shortName(n)
}

func sanitize(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '_', r == '-', r == '.':
			b.WriteRune(r)
		default:
			b.WriteByte('_')
		}
	}
	return b.String()
}

// rewriteRefs sostituisce le chiavi provvisorie dei $ref con i nomi finali.
func rewriteRefs(v any, names map[string]string) {
	switch x := v.(type) {
	case map[string]any:
		for k, item := range x {
			if s, ok := item.(string); ok && k == "$ref" && strings.HasPrefix(s, refPrefix) {
				// Lo stesso schema può comparire in più punti: la riscrittura si ripete senza danni.
				if name, found := names[strings.TrimPrefix(s, refPrefix)]; found {
					x[k] = refPrefix + name
				}
				continue
			}
			rewriteRefs(item, names)
		}
	case []any:
		for _, item := range x {
			rewriteRefs(item, names)
		}
	}
}

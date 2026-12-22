package engine

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"regia/internal/engine/internal/processsql"
	"regia/internal/platform/sqlval"
)

// availableFacts elenca i fatti del tipo: quelli di base, quelli descritti dai moduli,
// i campi personalizzati, i ruoli e, se esiste un elemento del tipo, i suoi fatti con
// i valori come esempio (così compaiono anche i fatti che nessuno ha descritto).
func (s *Service) availableFacts(ctx context.Context, tx pgx.Tx, actor Actor, t *TypeInfo, roles []NamedKey) ([]FactInfo, string, error) {
	out, sample, err := s.availableFactsIt(ctx, tx, actor, t, roles)
	return localizeFacts(ctx, out), sample, err
}

// availableFactsIt elenca i fatti con i nomi nella lingua dei moduli (italiano); availableFacts
// li porta nella lingua di chi chiama.
func (s *Service) availableFactsIt(ctx context.Context, tx pgx.Tx, actor Actor, t *TypeInfo, roles []NamedKey) ([]FactInfo, string, error) {
	fs := &factSet{idx: map[string]int{}, out: []FactInfo{}}
	q := processsql.New(tx)
	if err := s.addBaseFacts(ctx, q, t, fs); err != nil {
		return nil, "", err
	}
	if err := s.addFieldFacts(ctx, tx, t, fs); err != nil {
		return nil, "", err
	}
	if err := addRoleFacts(ctx, q, t, roles, fs); err != nil {
		return nil, "", err
	}
	key, err := s.addSampleFacts(ctx, tx, actor, q, t, fs)
	if err != nil {
		return nil, "", err
	}
	return fs.out, key, nil
}

// factSet raccoglie i dati disponibili senza doppioni, completando quelli già noti.
type factSet struct {
	out []FactInfo
	idx map[string]int
}

// add inserisce un dato; se la chiave c'è già ne completa solo gli esempi e i valori mancanti.
func (fs *factSet) add(f FactInfo) {
	if i, ok := fs.idx[f.Key]; ok {
		// Già noto: si completano solo i dati mancanti.
		if fs.out[i].Example == "" {
			fs.out[i].Example = f.Example
		}
		if len(fs.out[i].Values) == 0 {
			fs.out[i].Values = f.Values
		}
		if len(fs.out[i].ValueNames) == 0 {
			fs.out[i].ValueNames = f.ValueNames
		}
		return
	}
	fs.idx[f.Key] = len(fs.out)
	fs.out = append(fs.out, f)
}

// addBaseFacts aggiunge i dati di ogni elemento (tipo, fase, categoria, spazio) e quelli descritti dal modulo.
func (s *Service) addBaseFacts(ctx context.Context, q *processsql.Queries, t *TypeInfo, fs *factSet) error {
	phases := make([]string, 0, len(t.options))
	for _, o := range t.options {
		phases = append(phases, o.Name)
	}
	cats := make([]string, 0, len(phaseCategoryNames))
	for _, c := range phaseCategoryNames {
		cats = append(cats, c.Key)
	}
	spaces, err := q.ListSpaceKeysOfType(ctx, t.ID)
	if err != nil {
		return err
	}
	fs.add(FactInfo{Key: "type", Name: "Tipo di elemento", Kind: "text", Values: []string{t.Name}, Source: "base"})
	fs.add(FactInfo{Key: "state", Name: "Fase attuale", Kind: "text", Values: phases, Source: "base"})
	fs.add(FactInfo{Key: "category", Name: "Categoria della fase", Kind: "text", Values: cats, ValueNames: phaseCategoryValueNames(), Source: "base"})
	fs.add(FactInfo{Key: "space", Name: "Spazio", Kind: "text", Values: spaces, Source: "base"})

	s.editor.mu.RLock()
	described := slices.Clone(s.editor.facts[t.Key])
	if len(described) == 0 {
		described = slices.Clone(s.editor.modFacts[t.Module])
	}
	s.editor.mu.RUnlock()
	for _, f := range described {
		fs.add(f)
	}
	return nil
}

// addFieldFacts aggiunge i campi del tipo e quelli dell'elemento genitore (con prefisso).
func (s *Service) addFieldFacts(ctx context.Context, tx pgx.Tx, t *TypeInfo, fs *factSet) error {
	defs, err := loadTypeFields(ctx, tx, t.ID)
	if err != nil {
		return err
	}
	for _, d := range defs {
		f, err := fieldFactInfo(ctx, tx, d, "", "")
		if err != nil {
			return err
		}
		fs.add(f)
	}
	// Campi di un altro elemento (il progetto del work package), con prefisso.
	pfs, err := s.parentFactInfos(ctx, tx, t.Key)
	if err != nil {
		return err
	}
	for _, f := range pfs {
		fs.add(f)
	}
	return nil
}

// addRoleFacts aggiunge un dato di presenza per ogni ruolo, nascondendo come avanzati quelli mai assegnati.
func addRoleFacts(ctx context.Context, q *processsql.Queries, t *TypeInfo, roles []NamedKey, fs *factSet) error {
	// Due ruoli con lo stesso nome (es. «Compliance») si distinguono con la chiave.
	byName := map[string]int{}
	for _, r := range roles {
		byName[strings.ToLower(r.Name)]++
	}
	// Nel contesto del tipo stanno i ruoli che qualche suo elemento ha già assegnato. Se nessuno è
	// in uso (tenant nuovo) non si nasconde nulla: sarebbe un menu vuoto.
	usedKeys, err := q.ListUsedRoleKeysOfType(ctx, t.ID)
	if err != nil {
		return err
	}
	used := map[string]bool{}
	for _, k := range usedKeys {
		used[sqlval.Deref(k)] = true
	}
	for _, r := range roles {
		name := "Ruolo " + r.Name
		if byName[strings.ToLower(r.Name)] > 1 {
			name += " (" + r.Key + ")"
		}
		fs.add(FactInfo{Key: "role." + r.Key, Name: name, Kind: "presence", Source: "role", Advanced: len(used) > 0 && !used[r.Key]})
	}
	return nil
}

// addSampleFacts aggiunge gli esempi presi dall'elemento più recente del tipo che chi configura può leggere.
func (s *Service) addSampleFacts(ctx context.Context, tx pgx.Tx, actor Actor, q *processsql.Queries, t *TypeInfo, fs *factSet) (string, error) {
	sampleID, err := q.LatestSampleElementOfType(ctx, t.ID)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	el, err := s.Get(ctx, tx, actor, sampleID)
	if errors.Is(err, ErrNotFound) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	facts, err := s.ElementFacts(ctx, tx, el)
	if err != nil {
		return "", err
	}
	keys := make([]string, 0, len(facts))
	for k := range facts {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	for _, k := range keys {
		vals := facts[k]
		if len(vals) == 0 {
			continue
		}
		if strings.HasPrefix(k, "role.") {
			continue // i ruoli sono già elencati sopra, con il loro nome
		}
		f := FactInfo{Key: k, Name: factLabel(k), Kind: valueKind(vals[0]), Example: exampleOf(vals), Source: "element"}
		if f.Kind == "text" {
			f.Values = textValues(vals)
		}
		fs.add(f)
	}
	return el.Key, nil
}

// factLabel dà un nome leggibile a un fatto che nessun modulo ha descritto: la chiave senza
// trattini bassi, con la prima lettera maiuscola («open_children» diventa «Figli aperti»).
func factLabel(key string) string {
	t := strings.ReplaceAll(key, "_", " ")
	if t == "" {
		return key
	}
	r := []rune(t)
	return strings.ToUpper(string(r[:1])) + string(r[1:])
}

func fieldKind(dataType string) string {
	switch dataType {
	case "integer", "duration", "decimal", "money":
		return "number"
	case "boolean":
		return "bool"
	case "date":
		return "date"
	}
	return "text"
}

func valueKind(v any) string {
	switch x := v.(type) {
	case float64:
		return "number"
	case bool:
		return "bool"
	case string:
		if len(x) == 10 {
			if _, err := time.Parse(time.DateOnly, x); err == nil {
				return "date"
			}
		}
	}
	return "text"
}

func formatFact(v any) string {
	switch x := v.(type) {
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	case bool:
		if x {
			return "sì"
		}
		return "no"
	case string:
		return x
	}
	return ""
}

// exampleOf mostra i valori di un fatto, accorciati.
func exampleOf(vals []any) string {
	parts := make([]string, 0, len(vals))
	for _, v := range vals {
		if s := formatFact(v); s != "" {
			parts = append(parts, s)
		}
	}
	s := strings.Join(parts, ", ")
	if r := []rune(s); len(r) > 60 {
		s = string(r[:59]) + "…"
	}
	return s
}

func textValues(vals []any) []string {
	out := []string{}
	for _, v := range vals {
		if s, ok := v.(string); ok && s != "" && !slices.Contains(out, s) && len(out) < 20 {
			out = append(out, s)
		}
	}
	return out
}

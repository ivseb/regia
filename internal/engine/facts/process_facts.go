package facts

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine/core"
	"regia/internal/engine/fields"
	"regia/internal/engine/internal/processsql"
	"regia/internal/engine/visibility"
	"regia/internal/platform/sqlval"
)

// AvailableFacts elenca i fatti del tipo: quelli di base, quelli descritti dai moduli,
// i campi personalizzati, i ruoli e, se esiste un elemento del tipo, i suoi fatti con
// i valori come esempio (così compaiono anche i fatti che nessuno ha descritto).
func (s *Service) AvailableFacts(ctx context.Context, tx pgx.Tx, actor core.Actor, t *core.TypeInfo, roles []visibility.NamedKey) ([]core.FactInfo, string, error) {
	out, sample, err := s.AvailableFactsIt(ctx, tx, actor, t, roles)
	return core.LocalizeFacts(ctx, out), sample, err
}

// AvailableFactsIt elenca i fatti con i nomi nella lingua dei moduli (italiano); availableFacts
// li porta nella lingua di chi chiama.
func (s *Service) AvailableFactsIt(ctx context.Context, tx pgx.Tx, actor core.Actor, t *core.TypeInfo, roles []visibility.NamedKey) ([]core.FactInfo, string, error) {
	fs := &factSet{idx: map[string]int{}, out: []core.FactInfo{}}
	q := processsql.New(tx)
	if err := s.addBaseFacts(ctx, tx, q, t, fs); err != nil {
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
	out []core.FactInfo
	idx map[string]int
}

// add inserisce un dato; se la chiave c'è già ne completa solo gli esempi e i valori mancanti.
func (fs *factSet) add(f core.FactInfo) {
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
		if len(fs.out[i].Aliases) == 0 {
			fs.out[i].Aliases = f.Aliases
		}
		return
	}
	fs.idx[f.Key] = len(fs.out)
	fs.out = append(fs.out, f)
}

// addBaseFacts aggiunge i dati di ogni elemento (tipo, fase, categoria, spazio) e quelli descritti dal modulo.
func (s *Service) addBaseFacts(ctx context.Context, tx pgx.Tx, q *processsql.Queries, t *core.TypeInfo, fs *factSet) error {
	phases := make([]string, 0, len(t.Options))
	for _, o := range t.Options {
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
	fs.add(core.FactInfo{Key: "type", Name: "Tipo di elemento", Kind: "text", Values: []string{t.Name}, Source: "base"})
	fs.add(core.FactInfo{Key: "state", Name: "Fase attuale", Kind: "text", Values: phases, Source: "base"})
	fs.add(core.FactInfo{Key: "category", Name: "Categoria della fase", Kind: "text", Values: cats, ValueNames: phaseCategoryValueNames(), Source: "base"})
	fs.add(core.FactInfo{Key: "space", Name: "Spazio", Kind: "text", Values: spaces, Source: "base"})

	s.Editor.Mu.RLock()
	described := slices.Clone(s.Editor.Facts[t.Key])
	if len(described) == 0 {
		described = slices.Clone(s.Editor.ModFacts[t.Module])
	}
	s.Editor.Mu.RUnlock()
	for _, f := range described {
		if f.Live != nil {
			if f.Values, f.Aliases, err = f.Live(ctx, tx); err != nil {
				return err
			}
		}
		fs.add(f)
	}
	return nil
}

// addFieldFacts aggiunge i campi del tipo e quelli dell'elemento genitore (con prefisso).
func (s *Service) addFieldFacts(ctx context.Context, tx pgx.Tx, t *core.TypeInfo, fs *factSet) error {
	defs, err := fields.LoadTypeFields(ctx, tx, t.ID)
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
func addRoleFacts(ctx context.Context, q *processsql.Queries, t *core.TypeInfo, roles []visibility.NamedKey, fs *factSet) error {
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
		fs.add(core.FactInfo{Key: "role." + r.Key, Name: name, Kind: "presence", Source: "role", Advanced: len(used) > 0 && !used[r.Key]})
	}
	return nil
}

// addSampleFacts aggiunge gli esempi presi dall'elemento più recente del tipo che chi configura può leggere.
func (s *Service) addSampleFacts(ctx context.Context, tx pgx.Tx, actor core.Actor, q *processsql.Queries, t *core.TypeInfo, fs *factSet) (string, error) {
	sampleID, err := q.LatestSampleElementOfType(ctx, t.ID)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	el, err := s.Get(ctx, tx, actor, sampleID)
	if errors.Is(err, core.ErrNotFound) {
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
		f := core.FactInfo{Key: k, Name: factLabel(k), Kind: valueKind(vals[0]), Example: exampleOf(vals), Source: "element"}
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

// FormatFact scrive un valore come testo, nella forma con cui si confronta nelle condizioni.
func FormatFact(v any) string {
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
		if s := FormatFact(v); s != "" {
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

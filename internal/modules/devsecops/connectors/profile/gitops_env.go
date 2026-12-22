package profile

import (
	"fmt"
	"path"
	"sort"
	"strings"

	"go.yaml.in/yaml/v3"
)

// EnvService è un servizio letto da un file di un ambiente.
type EnvService struct {
	Key     string `json:"key"`
	Name    string `json:"name,omitempty"`
	Version string `json:"version"`
	Image   string `json:"image,omitempty"`
	Digest  string `json:"digest,omitempty"`
	Commit  string `json:"commit,omitempty"`
}

// EnvPath restituisce la cartella di un ambiente.
func (g *GitOpsSpec) EnvPath(env string) string {
	p := g.Path
	if p == "" {
		p = "envs/{environment}"
	}
	return strings.Trim(strings.ReplaceAll(p, "{environment}", env), "/")
}

// EnvBase restituisce la cartella che contiene gli ambienti (per scoprirli) e se la
// struttura lo consente ({environment} come ultima parte del percorso).
func (g *GitOpsSpec) EnvBase() (string, bool) {
	p := g.Path
	if p == "" {
		p = "envs/{environment}"
	}
	p = strings.Trim(p, "/")
	dir, last := path.Split(p)
	if last != "{environment}" {
		return "", false
	}
	return strings.Trim(dir, "/"), true
}

// EnvName traduce il nome di una cartella nell'ambiente del contratto.
func (g *GitOpsSpec) EnvName(dir string) string {
	if n, ok := g.EnvironmentNames[dir]; ok && n != "" {
		return n
	}
	return dir
}

// MatchFile dice se un file della cartella va letto.
func (g *GitOpsSpec) MatchFile(name string) bool {
	globs := g.Files
	if len(globs) == 0 {
		globs = []string{"*.yaml", "*.yml", "*.json"}
	}
	for _, gl := range globs {
		if ok, _ := path.Match(gl, name); ok {
			return true
		}
	}
	return false
}

// ParseEnvFile legge i servizi di un file di un ambiente (YAML o JSON).
func (g *GitOpsSpec) ParseEnvFile(name string, raw []byte) ([]EnvService, error) {
	var doc any
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		return nil, fmt.Errorf("%s non è un YAML/JSON valido: %v", name, firstLine(err.Error()))
	}
	doc = normalizeYAML(doc)
	base := strings.TrimSuffix(path.Base(name), path.Ext(name))
	var out []EnvService
	read := func(key string, block any) {
		s := EnvService{Key: key}
		get := func(k string) string {
			if p, ok := g.Fields[k]; ok {
				return p.Text(block)
			}
			return ""
		}
		s.Version, s.Image, s.Digest, s.Commit, s.Name = get("version"), get("image"), get("digest"), get("commit"), get("name")
		if s.Version != "" {
			out = append(out, s)
		}
	}
	if g.Services == "" {
		read(base, doc)
		return out, nil
	}
	v, ok := Path{g.Services}.Value(doc)
	if !ok {
		return nil, nil
	}
	m, ok := v.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("%s: %s non è un oggetto nome → servizio", name, g.Services)
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		read(k, m[k])
	}
	return out, nil
}

func firstLine(s string) string {
	s, _, _ = strings.Cut(s, "\n")
	return s
}

// normalizeYAML porta i valori di yaml.v3 nei tipi di encoding/json (mappe con chiavi
// stringa, numeri float64), così i percorsi funzionano allo stesso modo.
func normalizeYAML(v any) any {
	switch x := v.(type) {
	case map[string]any:
		for k, e := range x {
			x[k] = normalizeYAML(e)
		}
		return x
	case map[any]any:
		m := make(map[string]any, len(x))
		for k, e := range x {
			m[fmt.Sprint(k)] = normalizeYAML(e)
		}
		return m
	case []any:
		for i, e := range x {
			x[i] = normalizeYAML(e)
		}
		return x
	case int:
		return float64(x)
	case int64:
		return float64(x)
	case uint64:
		return float64(x)
	}
	return v
}

// ImageName restituisce il nome dell'immagine senza registry, tag e digest
// (registry.example.com/team/orders-api:1.2 → orders-api).
func ImageName(image string) string {
	image = strings.TrimSpace(image)
	if i := strings.IndexByte(image, '@'); i >= 0 {
		image = image[:i]
	}
	if i := strings.LastIndexByte(image, '/'); i >= 0 {
		image = image[i+1:]
	}
	if i := strings.IndexByte(image, ':'); i >= 0 {
		image = image[:i]
	}
	return strings.ToLower(image)
}

package devsecops

import (
	"net/url"
	"strconv"
	"strings"
)

// Versioni e link per la scheda d'impatto di un rimedio. Nessuna chiamata di rete: tutto si
// ricava dalle versioni dei finding e dal package URL del componente.

// versionParts scompone una versione in numeri (1.2.3 → [1 2 3]) e in un resto di prerilascio
// («-rc.1», «.beta»). Un prefisso «v» o «go» e i metadati di build (+…) non contano.
func versionParts(v string) (nums []int, pre string) {
	v = strings.TrimSpace(v)
	// La libreria standard di Go si presenta come «go1.25.0».
	if rest, ok := strings.CutPrefix(v, "go"); ok && rest != "" && rest[0] >= '0' && rest[0] <= '9' {
		v = rest
	}
	v = strings.TrimPrefix(strings.TrimPrefix(v, "v"), "V")
	if i := strings.IndexByte(v, '+'); i >= 0 {
		v = v[:i]
	}
	// L'epoca delle versioni deb/rpm («1:2.3») non è un numero della versione.
	if i := strings.IndexByte(v, ':'); i >= 0 {
		v = v[i+1:]
	}
	rest := v
	for rest != "" {
		j := 0
		for j < len(rest) && rest[j] >= '0' && rest[j] <= '9' {
			j++
		}
		if j == 0 {
			break
		}
		n, err := strconv.Atoi(rest[:min(j, 9)])
		if err != nil {
			break
		}
		nums = append(nums, n)
		rest = rest[j:]
		if len(rest) > 0 && rest[0] == '.' {
			rest = rest[1:]
			continue
		}
		break
	}
	return nums, strings.Trim(rest, "-._ ")
}

// CompareVersions confronta due versioni con la regola di semver, che basta per la grande
// maggioranza dei pacchetti: i numeri uno per uno, e a parità un prerilascio sta sotto la versione
// piena. Versioni che non si leggono come numeri si confrontano come testo.
func CompareVersions(a, b string) int {
	na, pa := versionParts(a)
	nb, pb := versionParts(b)
	if len(na) == 0 || len(nb) == 0 {
		return strings.Compare(a, b)
	}
	for i := 0; i < max(len(na), len(nb)); i++ {
		x, y := 0, 0
		if i < len(na) {
			x = na[i]
		}
		if i < len(nb) {
			y = nb[i]
		}
		if x != y {
			if x < y {
				return -1
			}
			return 1
		}
	}
	switch {
	case pa == pb:
		return 0
	case pa == "":
		return 1
	case pb == "":
		return -1
	}
	return strings.Compare(pa, pb)
}

// fixCandidates sono le versioni che chiudono una vulnerabilità, come le dà lo scanner:
// «1.2.4, 2.0.1» vuol dire corretta in 1.2.4 per chi sta sulla 1.x e in 2.0.1 per chi sta sulla 2.x.
func fixCandidates(fixedIn string) []string {
	var out []string
	for _, c := range strings.FieldsFunc(fixedIn, func(r rune) bool { return r == ',' || r == ';' }) {
		if c = strings.TrimSpace(c); c != "" {
			out = append(out, c)
		}
	}
	return out
}

// TargetFor è la versione più bassa che chiude la vulnerabilità a partire da quella installata:
// la più bassa sulla stessa linea maggiore (un salto di patch o di minor) e, solo se non ce n'è
// nessuna, la più bassa di tutte (un salto di major). Vuota se non c'è nessuna correzione.
func TargetFor(installed, fixedIn string) string {
	cands := fixCandidates(fixedIn)
	if len(cands) == 0 {
		return ""
	}
	inst, _ := versionParts(installed)
	var higher, sameLine []string
	for _, c := range cands {
		if installed != "" && CompareVersions(c, installed) <= 0 {
			continue
		}
		higher = append(higher, c)
		if cn, _ := versionParts(c); len(cn) > 0 && len(inst) > 0 && cn[0] == inst[0] {
			sameLine = append(sameLine, c)
		}
	}
	pool := sameLine
	if len(pool) == 0 {
		pool = higher
	}
	if len(pool) == 0 {
		pool = cands
		best := pool[0]
		for _, c := range pool[1:] {
			if CompareVersions(c, best) > 0 {
				best = c
			}
		}
		return best
	}
	best := pool[0]
	for _, c := range pool[1:] {
		if CompareVersions(c, best) < 0 {
			best = c
		}
	}
	return best
}

// Salti di versione, secondo semver.
const (
	JumpPatch   = "patch"
	JumpMinor   = "minor"
	JumpMajor   = "major"
	JumpUnknown = "unknown"
)

// VersionJump dice di che salto si tratta tra due versioni. Con un major a 0 (0.x) ogni salto di
// minor può rompere la compatibilità: lo dice il secondo valore.
func VersionJump(from, to string) (jump string, unstable bool) {
	f, _ := versionParts(from)
	t, _ := versionParts(to)
	if len(f) == 0 || len(t) == 0 {
		return JumpUnknown, false
	}
	at := func(n []int, i int) int {
		if i < len(n) {
			return n[i]
		}
		return 0
	}
	unstable = f[0] == 0
	switch {
	case at(f, 0) != at(t, 0):
		return JumpMajor, unstable
	case at(f, 1) != at(t, 1):
		return JumpMinor, unstable
	default:
		return JumpPatch, unstable
	}
}

// ReleaseLink è dove leggere cosa cambia in una versione di un pacchetto. Kind: «releases» se è la
// pagina dei rilasci del repository, «package» se è la pagina del pacchetto nel registro.
type ReleaseLink struct {
	URL  string `json:"url"`
	Kind string `json:"kind"`
}

// NewReleaseLink ricava dal package URL il collegamento alle note di rilascio. Solo indirizzi
// costruiti da purl noti, senza chiamate di rete; nil se il tipo non si conosce.
func NewReleaseLink(purl, target string) *ReleaseLink {
	rest, ok := strings.CutPrefix(purl, "pkg:")
	if !ok {
		return nil
	}
	rest, _, _ = strings.Cut(rest, "?")
	rest, _, _ = strings.Cut(rest, "#")
	typ, path, ok := strings.Cut(rest, "/")
	if !ok {
		return nil
	}
	path, _, _ = strings.Cut(path, "@")
	if p, err := url.PathUnescape(path); err == nil {
		path = p
	}
	typ = strings.ToLower(typ)
	tag := strings.TrimPrefix(target, "v")
	switch typ {
	case "golang":
		parts := strings.Split(path, "/")
		if len(parts) >= 3 && strings.EqualFold(parts[0], "github.com") {
			base := "https://github.com/" + url.PathEscape(parts[1]) + "/" + url.PathEscape(strings.TrimSuffix(parts[2], ".git"))
			return &ReleaseLink{URL: base + "/releases", Kind: "releases"}
		}
		return &ReleaseLink{URL: "https://pkg.go.dev/" + path, Kind: "package"}
	case "github":
		parts := strings.Split(path, "/")
		if len(parts) >= 2 {
			return &ReleaseLink{URL: "https://github.com/" + url.PathEscape(parts[0]) + "/" + url.PathEscape(parts[1]) + "/releases", Kind: "releases"}
		}
	case "npm":
		return &ReleaseLink{URL: "https://www.npmjs.com/package/" + path + "?activeTab=versions", Kind: "package"}
	case "pypi":
		return &ReleaseLink{URL: "https://pypi.org/project/" + url.PathEscape(path) + "/" + url.PathEscape(tag) + "/", Kind: "package"}
	case "cargo":
		return &ReleaseLink{URL: "https://crates.io/crates/" + url.PathEscape(path) + "/" + url.PathEscape(tag), Kind: "package"}
	case "gem":
		return &ReleaseLink{URL: "https://rubygems.org/gems/" + url.PathEscape(path) + "/versions/" + url.PathEscape(tag), Kind: "package"}
	case "nuget":
		return &ReleaseLink{URL: "https://www.nuget.org/packages/" + url.PathEscape(path) + "/" + url.PathEscape(tag), Kind: "package"}
	case "maven":
		if g, a, ok := strings.Cut(path, "/"); ok {
			return &ReleaseLink{URL: "https://central.sonatype.com/artifact/" + url.PathEscape(g) + "/" + url.PathEscape(a) + "/" + url.PathEscape(tag), Kind: "package"}
		}
	case "composer":
		return &ReleaseLink{URL: "https://packagist.org/packages/" + path, Kind: "package"}
	}
	return nil
}

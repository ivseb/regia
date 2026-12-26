package discovery

import (
	"cmp"
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"
)

const (
	// Un nome che sta in tante applicazioni, o in tante righe, è gergo comune: non dice da dove passa il dato.
	nameApps  = 4
	nameLines = 12
	nameHints = 14
	nameWidth = 500
)

var (
	upperName = regexp.MustCompile(`\b[A-Z][A-Z0-9]+(?:[._][A-Z0-9]+)+`)
	lowerName = regexp.MustCompile(`["'\x60]([a-z][a-z0-9-]*(?:\.[a-z0-9-]+){2,})["'\x60]`)
	routeName = regexp.MustCompile(`(?:/[A-Za-z][\w-]*){2,}`)
	// commonName: pacchetti, chiavi di configurazione e nomi di file, che molte applicazioni hanno uguali.
	commonName = regexp.MustCompile(`(?i)^(?:com|org|net|io|it|java|javax|jakarta|spring|logging|management|server|www)\.|\.(?:js|ts|tsx|css|json|html|xml|java|sql|ya?ml|com|org|net|it|io)$`)
)

// place è dove un nome compare in un'applicazione: quante righe, e le prime due.
type place struct {
	lines int
	at    []string
}

// Names sono i nomi con cui un'applicazione parla con le altre: code, eventi, tabelle, percorsi.
type Names map[string]place

// NamesOf li cerca nel codice, senza AI. Note, prove e file scritti su una riga sola non contano.
func NamesOf(repos []Repo) Names {
	out := Names{}
	for _, r := range repos {
		files := make([]string, 0, len(r.Files))
		for file := range r.Files {
			files = append(files, file)
		}
		slices.Sort(files)
		for _, file := range files {
			if ext := path.Ext(file); ext == ".md" || ext == ".lock" || codeRank(file) == 4 {
				continue
			}
			for i, line := range strings.Split(r.Files[file], "\n") {
				if len(line) > nameWidth {
					continue
				}
				for _, name := range namesIn(line) {
					p := out[name]
					if p.lines++; len(p.at) < 2 {
						p.at = append(p.at, fmt.Sprintf("%s:%d", file, i+1))
					}
					out[name] = p
				}
			}
		}
	}
	return out
}

func namesIn(line string) (names []string) {
	names = upperName.FindAllString(line, -1)
	for _, m := range lowerName.FindAllStringSubmatch(line, -1) {
		names = append(names, m[1])
	}
	for _, route := range routeName.FindAllString(line, -1) {
		parts := strings.Split(strings.Trim(route, "/"), "/")
		for i := range len(parts) - 1 {
			names = append(names, parts[i]+"/"+parts[i+1])
		}
	}
	names = slices.DeleteFunc(names, func(n string) bool { return len(n) < 6 })
	slices.Sort(names)
	return slices.Compact(names)
}

// SharedNames dice, per ogni applicazione, quali nomi ha in comune con quelle a cui è collegata e dove li usa.
// linked dice se Architettura collega due applicazioni.
func SharedNames(apps []Names, linked func(i, j int) bool) [][]string {
	type owner struct{ app, lines int }
	owners := map[string][]owner{}
	for i, names := range apps {
		for name, p := range names {
			owners[name] = append(owners[name], owner{i, p.lines})
		}
	}
	type hint struct {
		lines int
		text  string
	}
	hints := make([][]hint, len(apps))
	for name, list := range owners {
		total := 0
		for _, o := range list {
			total += o.lines
		}
		if len(list) < 2 || len(list) > nameApps || total > nameLines {
			continue
		}
		for _, a := range list {
			for _, b := range list {
				if a.app != b.app && linked(a.app, b.app) {
					hints[a.app] = append(hints[a.app], hint{total, fmt.Sprintf("con A%d: «%s» in %s", b.app+1, name, strings.Join(apps[a.app][name].at, ", "))})
				}
			}
		}
	}
	out := make([][]string, len(apps))
	for i, list := range hints {
		slices.SortFunc(list, func(x, y hint) int {
			return cmp.Or(cmp.Compare(x.lines, y.lines), strings.Compare(x.text, y.text))
		})
		for _, h := range list[:min(len(list), nameHints)] {
			out[i] = append(out[i], h.text)
		}
	}
	return out
}

// Meeting è un nome che due applicazioni usano entrambe: Road è fra quelle guardate, Beyond fra le altre.
type Meeting struct {
	Road, Beyond int
	Name         string
}

// Meetings trova le applicazioni fuori strada che usano la stessa coda o lo stesso evento di una guardata: è il segno
// di un collegamento che in Architettura manca. Valgono solo i nomi con il punto, che quasi mai coincidono per caso.
func Meetings(road, beyond []Names) (out []Meeting) {
	owners := map[string]int{}
	for _, apps := range [][]Names{road, beyond} {
		for _, names := range apps {
			for name := range names {
				owners[name]++
			}
		}
	}
	for j, theirs := range beyond {
		for i, mine := range road {
			best := ""
			for name, p := range theirs {
				q, both := mine[name]
				if !both || !strings.Contains(name, ".") || commonName.MatchString(name) || owners[name] > nameApps || p.lines+q.lines > nameLines {
					continue
				}
				if best == "" || owners[name] < owners[best] || owners[name] == owners[best] && name < best {
					best = name
				}
			}
			if best != "" {
				out = append(out, Meeting{Road: i, Beyond: j, Name: best})
			}
		}
	}
	return out
}

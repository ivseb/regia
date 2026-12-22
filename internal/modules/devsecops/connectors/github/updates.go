package github

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"regia/internal/modules/devsecops/connectors/github/ghapi"
	"regia/internal/modules/devsecops/contract"
)

// Aggiornamenti delle dipendenze letti dalle pull request aperte dei robot,
// senza job nel CI. Codice comune ai connettori GitHub e Gitea: dal titolo, dal corpo e dal
// branch di una pull request di Renovate o Dependabot si ricavano i pacchetti (nome, da, a, tipo
// di dipendenza) e il tipo dell'aggiornamento (patch, minor, major, digest, pin, lockfile, other).

// maxPullBody: del corpo si legge solo l'inizio (le tabelle di Renovate stanno in cima).
const maxPullBody = 64 << 10

// UpdateEngine dice quale motore ha aperto la pull request: dependabot se l'autore o il branch
// lo dicono, altrimenti renovate (anche gli autori in più, di solito un Renovate self-hosted).
func UpdateEngine(author, branch string) string {
	if strings.Contains(strings.ToLower(author), "dependabot") || strings.HasPrefix(branch, "dependabot/") {
		return contract.EngineDependabot
	}
	return contract.EngineRenovate
}

// BuildDependencyUpdates sceglie tra le pull request aperte quelle dei robot (IsUpdateAuthor con
// gli autori in più) e le traduce nel contratto: un elenco per ogni motore di
// contract.UpdateEngines, anche vuoto (chi manca si chiude). Le impronte, per motore, riassumono
// il risultato: uguale a quella dell'ultima volta, quel motore non ha niente da consegnare; un
// motore senza aggiornamenti non ha impronta (nil se non ce n'è nessuno).
func BuildDependencyUpdates(svc contract.Service, pulls []ghapi.OpenPull, extra []string) ([]contract.DependencyUpdates, map[string]string) {
	by := map[string][]contract.DependencyUpdate{}
	seen := map[string]bool{}
	for _, p := range pulls {
		ref := strings.TrimSpace(p.Head.Ref)
		if ref == "" || seen[ref] || !IsUpdateAuthor(p.User.Login, extra) {
			continue
		}
		seen[ref] = true
		kind, pkgs, auto := ParseUpdatePull(p.Title, p.Body, ref)
		u := contract.DependencyUpdate{Ref: ref, Title: strings.TrimSpace(p.Title), URL: p.HTMLURL, UpdateType: kind, Automerge: auto, Packages: pkgs}
		if !p.CreatedAt.IsZero() {
			u.OpenedAt = p.CreatedAt.UTC()
		}
		eng := UpdateEngine(p.User.Login, ref)
		by[eng] = append(by[eng], u)
	}
	out := make([]contract.DependencyUpdates, 0, len(contract.UpdateEngines))
	var fps map[string]string
	for _, eng := range contract.UpdateEngines {
		ups := by[eng]
		if len(ups) == 0 {
			out = append(out, contract.DependencyUpdates{Service: svc, Engine: eng, Updates: []contract.DependencyUpdate{}})
			continue
		}
		slices.SortFunc(ups, func(a, b contract.DependencyUpdate) int { return strings.Compare(a.Ref, b.Ref) })
		out = append(out, contract.DependencyUpdates{Service: svc, Engine: eng, Updates: ups})
		raw, _ := json.Marshal(ups)
		sum := sha256.Sum256(raw)
		if fps == nil {
			fps = map[string]string{}
		}
		fps[eng] = hex.EncodeToString(sum[:16])
	}
	return out, fps
}

var (
	// Prefissi convenzionali («chore(deps): », «build(deps-dev): ») ed etichette («[Security] »).
	updPrefixRe = regexp.MustCompile(`^(?:\[[^\]]*\]\s*)*(?:[A-Za-z]+(?:\([^)]*\))?!?:\s*)?(?:\[[^\]]*\]\s*)*`)
	// Code aggiunte da Renovate al titolo.
	updSuffixRe = regexp.MustCompile(`(?i)\s*(?:-\s*(?:autoclosed|abandoned)|\[security\]|\((?:major|minor|patch)\))\s*$`)

	lockfileRe  = regexp.MustCompile(`(?i)^lock\s*file\s+maintenance\b`)
	pinRe       = regexp.MustCompile(`(?i)^pin\s+dependenc(?:y|ies)\b(?:\s+(\S+)\s+to\s+(\S+))?`)
	digestRe    = regexp.MustCompile(`(?i)^update\s+(.+?)\s+digests?\s+to\s+(\S+)$`)
	renovateRe  = regexp.MustCompile(`(?i)^update\s+(.+?)\s+to\s+(\S+)$`)
	bumpRe      = regexp.MustCompile(`(?i)^bump\s+(\S+)\s+from\s+(\S+)\s+to\s+(\S+?)(?:\s+in\s+\S+)?$`)
	topicPreRe  = regexp.MustCompile(`(?i)^(?:dependency|devdependency|module|rust\s+crate|plugin|terraform|gem|package|image|docker\s+image)\s+`)
	topicPostRe = regexp.MustCompile(`(?i)\s+(?:action|docker\s+tag|docker\s+digest|helm\s+release|orb|image|monorepo|packages?)$`)

	// Corpo di Dependabot: «Updates `x` from 1.0 to 1.1».
	dependabotLineRe = regexp.MustCompile("(?m)Updates\\s+`([^`]+)`\\s+from\\s+(\\S+?)\\s+to\\s+(\\S+?)\\.?\\s*$")
	// Cella «Change» di Renovate: «`v0.30.0` -> `v0.33.0`» (anche con la freccia →, dentro un link).
	changeRe    = regexp.MustCompile("`([^`]+)`\\s*(?:->|→|➔)\\s*`([^`]+)`")
	linkTextRe  = regexp.MustCompile(`\[([^\]]+)\]\(`)
	automergeRe = regexp.MustCompile(`(?i)\*\*automerge\*\*:\s*enabled`)

	versionRe = regexp.MustCompile(`^(\d+)(?:\.(\d+))?(?:\.(\d+))?`)
	digestVRe = regexp.MustCompile(`^(?:sha256:)?[0-9a-f]{7,64}$`)
	majorToRe = regexp.MustCompile(`^v?\d+$`)
)

// updateRow è un pacchetto letto dalla pull request, con il tipo dichiarato dalla colonna «Update» di Renovate (se c'è).
type updateRow struct {
	pkg  contract.DependencyPackage
	kind string
}

// updateRows raccoglie i pacchetti di una pull request, senza doppi e al più cento.
type updateRows []updateRow

// add aggiunge un pacchetto se ha un nome e non c'è già (stesso nome e tipo di dipendenza).
func (rows *updateRows) add(r updateRow) {
	r.pkg.Name = strings.Trim(strings.TrimSpace(r.pkg.Name), "`")
	if r.pkg.Name == "" || len(*rows) >= 100 || slices.ContainsFunc(*rows, func(x updateRow) bool { return x.pkg.Name == r.pkg.Name && x.pkg.DepType == r.pkg.DepType }) {
		return
	}
	*rows = append(*rows, r)
}

// cleanUpdateTitle toglie al titolo prefissi e suffissi aggiunti dai robot, per riconoscerne la forma.
func cleanUpdateTitle(title string) string {
	t := strings.TrimSpace(title)
	t = strings.TrimSpace(updPrefixRe.ReplaceAllString(t, ""))
	for {
		c := updSuffixRe.ReplaceAllString(t, "")
		if c == t {
			break
		}
		t = c
	}
	return t
}

// updateRowsFromBody legge i pacchetti dal corpo: tabella di Renovate o righe di Dependabot.
func updateRowsFromBody(body string) updateRows {
	var rows updateRows
	for _, r := range renovateTable(body) {
		rows.add(updateRow{pkg: r.pkg, kind: r.update})
	}
	if len(rows) == 0 {
		for _, m := range dependabotLineRe.FindAllStringSubmatch(body, 100) {
			rows.add(updateRow{pkg: contract.DependencyPackage{Name: m[1], From: m[2], To: m[3]}})
		}
	}
	return rows
}

// fromTitle riconosce la forma del titolo: restituisce il tipo che il titolo da solo decide
// e se è un salto di major dichiarato da Renovate; se il corpo non aveva pacchetti, li ricava dal titolo.
func (rows *updateRows) fromTitle(t string) (titleKind string, singleMajor bool) {
	switch {
	case lockfileRe.MatchString(t):
		titleKind = "lockfile"
	case pinRe.MatchString(t):
		titleKind = "pin"
		if m := pinRe.FindStringSubmatch(t); m[1] != "" && len(*rows) == 0 {
			rows.add(updateRow{pkg: contract.DependencyPackage{Name: m[1], To: m[2]}})
		}
	case digestRe.MatchString(t):
		titleKind = "digest"
		if m := digestRe.FindStringSubmatch(t); len(*rows) == 0 {
			rows.add(updateRow{pkg: contract.DependencyPackage{Name: topicName(m[1]), To: m[2]}})
		}
	case bumpRe.MatchString(t):
		if m := bumpRe.FindStringSubmatch(t); len(*rows) == 0 && !strings.EqualFold(m[1], "the") {
			rows.add(updateRow{pkg: contract.DependencyPackage{Name: m[1], From: m[2], To: m[3]}})
		}
	case renovateRe.MatchString(t):
		m := renovateRe.FindStringSubmatch(t)
		singleMajor = majorToRe.MatchString(m[2])
		if len(*rows) == 0 {
			rows.add(updateRow{pkg: contract.DependencyPackage{Name: topicName(m[1]), To: m[2]}})
		}
	}
	return titleKind, singleMajor
}

// branchUpdateKind dà il tipo dal branch, se il titolo è stato riscritto: renovate/lock-file-maintenance, renovate/pin-dependencies.
func branchUpdateKind(branch string) string {
	switch b := strings.ToLower(branch); {
	case strings.HasSuffix(b, "lock-file-maintenance"):
		return "lockfile"
	case strings.HasSuffix(b, "pin-dependencies"):
		return "pin"
	}
	return ""
}

// kindFromRows dà il tipo dalle versioni dei pacchetti (o dalla colonna «Update»): vince il salto più grande.
func kindFromRows(rows updateRows, singleMajor bool) string {
	var kinds []string
	for _, r := range rows {
		k := VersionKind(r.pkg.From, r.pkg.To)
		if k == "" {
			k = strings.ToLower(strings.TrimSpace(r.kind))
		}
		if k != "" {
			kinds = append(kinds, k)
		}
	}
	if k := combineKinds(kinds); k != "" {
		return k
	}
	if singleMajor { // Renovate scrive «to v2» solo per le major
		return "major"
	}
	return "other"
}

// ParseUpdatePull ricava da titolo, corpo e branch di una pull request di Renovate o Dependabot il
// tipo dell'aggiornamento, i pacchetti e se Renovate la unirà da sé.
func ParseUpdatePull(title, body, branch string) (kind string, pkgs []contract.DependencyPackage, automerge bool) {
	if len(body) > maxPullBody {
		body = body[:maxPullBody]
	}
	t := cleanUpdateTitle(title)
	automerge = automergeRe.MatchString(body)
	rows := updateRowsFromBody(body)
	titleKind, singleMajor := rows.fromTitle(t)
	if titleKind == "" {
		titleKind = branchUpdateKind(branch)
	}
	for _, r := range rows {
		pkgs = append(pkgs, r.pkg)
	}
	if pkgs == nil {
		pkgs = []contract.DependencyPackage{}
	}
	if titleKind != "" {
		return titleKind, pkgs, automerge
	}
	return kindFromRows(rows, singleMajor), pkgs, automerge
}

// topicName toglie dall'argomento del titolo di Renovate le parole del gestore
// («dependency foo», «module golang.org/x/net», «rust crate serde», «actions/checkout action»).
func topicName(topic string) string {
	t := strings.TrimSpace(topicPreRe.ReplaceAllString(strings.TrimSpace(topic), ""))
	return strings.TrimSpace(topicPostRe.ReplaceAllString(t, ""))
}

type tableRow struct {
	pkg    contract.DependencyPackage
	update string
}

// renovateTable legge la tabella dei pacchetti di Renovate: colonne «Package» e «Change», con
// «Type» (tipo di dipendenza) e «Update» (patch, minor, major…) se ci sono.
func renovateTable(body string) []tableRow {
	lines := strings.Split(body, "\n")
	var out []tableRow
	for i := 0; i < len(lines); i++ {
		head := tableCells(lines[i])
		if head == nil {
			continue
		}
		col := map[string]int{}
		for j, h := range head {
			h = strings.ToLower(strings.Trim(strings.TrimSpace(h), "*_"))
			if _, dup := col[h]; !dup {
				col[h] = j
			}
		}
		pc, okP := col["package"]
		cc, okC := col["change"]
		if !okP || !okC || i+1 >= len(lines) || !separatorRow(lines[i+1]) {
			continue
		}
		i += 2
		for ; i < len(lines); i++ {
			cells := tableCells(lines[i])
			if cells == nil {
				break
			}
			cell := func(k int, ok bool) string {
				if !ok || k >= len(cells) {
					return ""
				}
				return strings.TrimSpace(cells[k])
			}
			name := cell(pc, true)
			if m := linkTextRe.FindStringSubmatch(name); m != nil {
				name = m[1]
			} else if f := strings.Fields(name); len(f) > 0 {
				name = f[0]
			}
			r := tableRow{pkg: contract.DependencyPackage{Name: strings.Trim(name, "` ")}}
			if m := changeRe.FindStringSubmatch(cell(cc, true)); m != nil {
				r.pkg.From, r.pkg.To = strings.TrimSpace(m[1]), strings.TrimSpace(m[2])
			}
			tc, okT := col["type"]
			r.pkg.DepType = strings.Trim(cell(tc, okT), "` ")
			uc, okU := col["update"]
			r.update = strings.Trim(cell(uc, okU), "` ")
			out = append(out, r)
		}
	}
	return out
}

func tableCells(line string) []string {
	l := strings.TrimSpace(line)
	if !strings.HasPrefix(l, "|") {
		return nil
	}
	l = strings.TrimSuffix(strings.TrimPrefix(l, "|"), "|")
	return strings.Split(l, "|")
}

func separatorRow(line string) bool {
	cells := tableCells(line)
	if cells == nil {
		return false
	}
	for _, c := range cells {
		if strings.Trim(strings.TrimSpace(c), ":-") != "" {
			return false
		}
	}
	return true
}

// VersionKind confronta due versioni: major, minor o patch (il primo componente che cambia),
// digest tra due impronte, pin da un intervallo («^1.2.3») alla stessa versione esatta; vuoto se
// non si capisce.
func VersionKind(from, to string) string {
	f, t := strings.Trim(strings.TrimSpace(from), "`"), strings.Trim(strings.TrimSpace(to), "`")
	if f == "" || t == "" {
		return ""
	}
	if isDigest(f) && isDigest(t) {
		return "digest"
	}
	fv, fr, ok1 := parseVersion(f)
	tv, tr, ok2 := parseVersion(t)
	if !ok1 || !ok2 {
		return ""
	}
	switch {
	case fv[0] != tv[0]:
		return "major"
	case fv[1] != tv[1]:
		return "minor"
	case fv[2] != tv[2]:
		return "patch"
	case fr && !tr:
		return "pin"
	}
	return "patch"
}

func isDigest(s string) bool {
	s = strings.ToLower(s)
	return digestVRe.MatchString(s) && strings.ContainsAny(strings.TrimPrefix(s, "sha256:"), "abcdef")
}

// parseVersion legge i primi tre numeri di una versione («v1.2.3», «^1.2», «1.0.0-rc.1»); ranged
// dice che era un intervallo.
func parseVersion(s string) (v [3]int, ranged bool, ok bool) {
	s = strings.TrimSpace(s)
	ranged = strings.ContainsAny(s[:min(len(s), 2)], "^~<>") || strings.HasPrefix(s, ">=")
	s = strings.TrimLeft(s, "^~=<> vV")
	m := versionRe.FindStringSubmatch(s)
	if m == nil {
		return v, ranged, false
	}
	for i := 0; i < 3; i++ {
		if m[i+1] != "" {
			v[i], _ = strconv.Atoi(m[i+1])
		}
	}
	return v, ranged, true
}

// combineKinds: il salto più grande tra patch, minor e major; altrimenti digest o pin se tutti
// uguali; vuoto se non c'è niente.
func combineKinds(kinds []string) string {
	rank := map[string]int{"patch": 1, "minor": 2, "major": 3}
	best, other := "", ""
	for _, k := range kinds {
		if r, ok := rank[k]; ok {
			if best == "" || r > rank[best] {
				best = k
			}
			continue
		}
		switch {
		case other == "":
			other = k
		case other != k:
			other = "other"
		}
	}
	if best != "" {
		return best
	}
	if slices.Contains([]string{"digest", "pin", "lockfile"}, other) {
		return other
	}
	return ""
}

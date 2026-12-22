package vulns

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/contract"
	"regia/internal/modules/devsecops/core"
	"regia/internal/modules/devsecops/internal/vulnsql"
	"regia/internal/platform/db"
)

// SBOM: CycloneDX (JSON, 1.4-1.6) e SPDX (JSON, 2.2-2.3). Si tengono purl, nome, versione,
// licenza e ambito dichiarato di ogni componente, e il grafo delle dipendenze (chi dipende da chi,
// a partire dalla radice) se il documento lo riporta; il documento non si conserva (resta nella
// pipeline), se ne tiene lo SHA-256 per riconoscere un invio ripetuto.

// MaxComponents è il limite di componenti per SBOM (un'immagine grande ne ha qualche migliaio).
const MaxComponents = 50000

type comp struct {
	PURL, Name, Version, License string
	// Scope: l'ambito dichiarato dallo SBOM (required, optional, excluded, development); vuoto se non c'è.
	Scope string
	// Ref: l'identificativo del componente dentro il documento (bom-ref, SPDXID), per le dipendenze.
	// Non si salva.
	Ref string
}

// depEdge è «from dipende da to», con gli identificativi del documento; from vuoto è la radice.
type depEdge struct{ From, To string }

// PurlType è il tipo del package URL (pkg:npm/... → npm).
func PurlType(p string) string {
	rest, ok := strings.CutPrefix(p, "pkg:")
	if !ok {
		return ""
	}
	t, _, _ := strings.Cut(rest, "/")
	return strings.ToLower(t)
}

// genericPURL costruisce un purl per i componenti che non lo dichiarano.
func genericPURL(name, version string) string {
	p := "pkg:generic/" + url.PathEscape(name)
	if version != "" {
		p += "@" + url.PathEscape(version)
	}
	return p
}

// purlName: nome dal purl, per i componenti senza nome.
func purlName(p string) string {
	rest, ok := strings.CutPrefix(p, "pkg:")
	if !ok {
		return p
	}
	rest, _, _ = strings.Cut(rest, "?")
	rest, _, _ = strings.Cut(rest, "@")
	if i := strings.LastIndex(rest, "/"); i >= 0 {
		rest = rest[i+1:]
	}
	if n, err := url.PathUnescape(rest); err == nil {
		return n
	}
	return rest
}

func detectFormat(doc []byte) string {
	var probe struct {
		BOMFormat   string `json:"bomFormat"`
		SPDXVersion string `json:"spdxVersion"`
	}
	if json.Unmarshal(doc, &probe) != nil {
		return ""
	}
	switch {
	case strings.EqualFold(probe.BOMFormat, "CycloneDX"):
		return "cyclonedx"
	case probe.SPDXVersion != "":
		return "spdx"
	}
	return ""
}

type cdxComponent struct {
	BOMRef string `json:"bom-ref"`
	Scope  string `json:"scope"`
	Props  []struct {
		Name  string `json:"name"`
		Value string `json:"value"`
	} `json:"properties"`
	Type     string `json:"type"`
	Name     string `json:"name"`
	Group    string `json:"group"`
	Version  string `json:"version"`
	PURL     string `json:"purl"`
	Licenses []struct {
		License *struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		} `json:"license"`
		Expression string `json:"expression"`
	} `json:"licenses"`
	Components []cdxComponent `json:"components"`
}

// cdxScope è l'ambito che il documento dichiara per un componente: lo scope di CycloneDX
// (required, optional, excluded) o «development» se il generatore lo segna come dipendenza di
// sviluppo (cyclonedx-npm: cdx:npm:package:development). Vuoto se non lo dice.
func cdxScope(c cdxComponent) string {
	for _, p := range c.Props {
		if strings.EqualFold(p.Name, "cdx:npm:package:development") && strings.EqualFold(p.Value, "true") {
			return "development"
		}
	}
	switch sc := strings.ToLower(strings.TrimSpace(c.Scope)); sc {
	case "required", "optional", "excluded":
		return sc
	}
	return ""
}

// cdxEdges legge il grafo di un CycloneDX: metadata.component è la radice e «dependencies» dice chi
// dipende da chi. Senza la radice dichiarata, la radice è chi dipende da altri senza che altri dipendano da lui.
// has è falso se il documento non ha l'elenco delle dipendenze.
func cdxEdges(doc []byte) (edges []depEdge, has bool) {
	var bom struct {
		Metadata struct {
			Component struct {
				BOMRef string `json:"bom-ref"`
			} `json:"component"`
		} `json:"metadata"`
		Dependencies []struct {
			Ref       string   `json:"ref"`
			DependsOn []string `json:"dependsOn"`
		} `json:"dependencies"`
	}
	if json.Unmarshal(doc, &bom) != nil || len(bom.Dependencies) == 0 {
		return nil, false
	}
	root := bom.Metadata.Component.BOMRef
	if root == "" {
		targets := map[string]bool{}
		for _, d := range bom.Dependencies {
			for _, t := range d.DependsOn {
				targets[t] = true
			}
		}
		for _, d := range bom.Dependencies {
			if !targets[d.Ref] && len(d.DependsOn) > 0 {
				root = d.Ref
				break
			}
		}
	}
	for _, d := range bom.Dependencies {
		from := d.Ref
		if from == root {
			from = ""
		}
		for _, t := range d.DependsOn {
			if t != "" && t != root {
				edges = append(edges, depEdge{From: from, To: t})
			}
		}
	}
	return edges, len(edges) > 0
}

func parseCycloneDX(doc []byte) ([]comp, string, error) {
	var bom struct {
		SpecVersion string         `json:"specVersion"`
		Components  []cdxComponent `json:"components"`
	}
	if err := json.Unmarshal(doc, &bom); err != nil {
		return nil, "", fmt.Errorf("CycloneDX non valido: %w", err)
	}
	var out []comp
	var walk func([]cdxComponent)
	walk = func(cs []cdxComponent) {
		for _, c := range cs {
			if len(out) > MaxComponents {
				return
			}
			name := c.Name
			if c.Group != "" && PurlType(c.PURL) != "maven" {
				name = c.Group + "/" + c.Name
			}
			lic := ""
			for _, l := range c.Licenses {
				switch {
				case l.Expression != "":
					lic = l.Expression
				case l.License != nil && l.License.ID != "":
					lic = l.License.ID
				case l.License != nil:
					lic = l.License.Name
				}
				if lic != "" {
					break
				}
			}
			out = append(out, comp{PURL: c.PURL, Name: name, Version: c.Version, License: lic, Scope: cdxScope(c), Ref: c.BOMRef})
			walk(c.Components)
		}
	}
	walk(bom.Components)
	return out, bom.SpecVersion, nil
}

func parseSPDX(doc []byte) ([]comp, string, error) {
	var d struct {
		SPDXVersion string `json:"spdxVersion"`
		Packages    []struct {
			SPDXID           string `json:"SPDXID"`
			Name             string `json:"name"`
			VersionInfo      string `json:"versionInfo"`
			LicenseConcluded string `json:"licenseConcluded"`
			LicenseDeclared  string `json:"licenseDeclared"`
			ExternalRefs     []struct {
				Category string `json:"referenceCategory"`
				Type     string `json:"referenceType"`
				Locator  string `json:"referenceLocator"`
			} `json:"externalRefs"`
		} `json:"packages"`
	}
	if err := json.Unmarshal(doc, &d); err != nil {
		return nil, "", fmt.Errorf("SPDX non valido: %w", err)
	}
	out := make([]comp, 0, len(d.Packages))
	for _, p := range d.Packages {
		c := comp{Name: p.Name, Version: p.VersionInfo, Ref: p.SPDXID}
		for _, r := range p.ExternalRefs {
			if strings.EqualFold(r.Type, "purl") {
				c.PURL = r.Locator
				break
			}
		}
		for _, l := range []string{p.LicenseConcluded, p.LicenseDeclared} {
			if l != "" && l != "NOASSERTION" && l != "NONE" {
				c.License = l
				break
			}
		}
		out = append(out, c)
	}
	return out, strings.TrimPrefix(d.SPDXVersion, "SPDX-"), nil
}

// spdxEdges legge il grafo di un SPDX: «A DEPENDS_ON B» e «B DEPENDENCY_OF A» dicono che A dipende
// da B; la radice è ciò che il documento descrive (DESCRIBES, documentDescribes).
func spdxEdges(doc []byte) (edges []depEdge, has bool) {
	var d struct {
		Describes     []string `json:"documentDescribes"`
		Relationships []struct {
			From string `json:"spdxElementId"`
			Type string `json:"relationshipType"`
			To   string `json:"relatedSpdxElement"`
		} `json:"relationships"`
	}
	if json.Unmarshal(doc, &d) != nil || len(d.Relationships) == 0 {
		return nil, false
	}
	roots := map[string]bool{}
	for _, r := range d.Describes {
		roots[r] = true
	}
	for _, r := range d.Relationships {
		if strings.EqualFold(r.Type, "DESCRIBES") {
			roots[r.To] = true
		}
	}
	for _, r := range d.Relationships {
		var from, to string
		switch strings.ToUpper(r.Type) {
		case "DEPENDS_ON":
			from, to = r.From, r.To
		case "DEPENDENCY_OF":
			from, to = r.To, r.From
		default:
			continue
		}
		if roots[to] {
			continue
		}
		if roots[from] {
			from = ""
		}
		edges = append(edges, depEdge{From: from, To: to})
	}
	return edges, len(edges) > 0
}

// regComp normalizza un componente; senza purl se ne costruisce uno generico. Falso se non
// ha né purl né nome.
func regComp(c comp) (comp, bool) {
	c.Name, c.Version, c.License, c.PURL = core.Clip(c.Name, 300), core.Clip(c.Version, 120), core.Clip(c.License, 200), core.Clip(c.PURL, 1000)
	if c.PURL == "" {
		if c.Name == "" {
			return c, false
		}
		c.PURL = genericPURL(c.Name, c.Version)
	}
	if c.Name == "" {
		c.Name = core.Clip(purlName(c.PURL), 300)
	}
	return c, true
}

// cleanComps normalizza e deduplica per purl; senza purl se ne costruisce uno generico.
func cleanComps(in []comp) []comp {
	seen := map[string]int{}
	out := make([]comp, 0, len(in))
	for _, c := range in {
		c, ok := regComp(c)
		if !ok {
			continue
		}
		if i, ok := seen[c.PURL]; ok {
			if out[i].License == "" {
				out[i].License = c.License
			}
			if out[i].Scope == "" {
				out[i].Scope = c.Scope
			}
			continue
		}
		seen[c.PURL] = len(out)
		out = append(out, c)
	}
	return out
}

// upsertComponents crea i componenti mancanti e restituisce gli id per purl.
func upsertComponents(ctx context.Context, tx pgx.Tx, cs []comp) (map[string]string, error) {
	ids := map[string]string{}
	for start := 0; start < len(cs); start += 5000 {
		end := min(start+5000, len(cs))
		purls, names, versions, lics := make([]string, 0, end-start), make([]string, 0, end-start), make([]string, 0, end-start), make([]string, 0, end-start)
		for _, c := range cs[start:end] {
			purls, names, versions, lics = append(purls, c.PURL), append(names, c.Name), append(versions, c.Version), append(lics, c.License)
		}
		q := vulnsql.New(tx)
		if err := q.InsertComponents(ctx, vulnsql.InsertComponentsParams{Purls: purls, Names: names, Versions: versions, Licenses: lics}); err != nil {
			return nil, err
		}
		// La licenza arriva spesso solo da una delle SBOM: si completa senza sovrascrivere.
		if err := q.CompleteComponentLicenses(ctx, vulnsql.CompleteComponentLicensesParams{Purls: purls, Licenses: lics}); err != nil {
			return nil, err
		}
		rows, err := q.ComponentIDsByPurl(ctx, purls)
		if err != nil {
			return nil, err
		}
		for _, r := range rows {
			ids[r.Purl] = r.ID
		}
	}
	return ids, nil
}

// IngestSBOM scompone la SBOM nei componenti. La stessa SBOM (servizio, versione, digest,
// formato e contenuto) ricevuta di nuovo non cambia nulla; un contenuto diverso la sostituisce.
func (s *Service) IngestSBOM(ctx context.Context, tx pgx.Tx, actor engine.Actor, in contract.SBOM) error {
	_, err := s.ReceiveSBOM(ctx, tx, actor, in)
	return err
}

// ReceiveSBOM salva la SBOM e dà la ricevuta; scrive nel registro di audit e prende un blocco
// per servizio. Una SBOM identica a quella già salvata non cambia nulla.
func (s *Service) ReceiveSBOM(ctx context.Context, tx pgx.Tx, actor engine.Actor, in contract.SBOM) (*Receipt, error) {
	d, err := parseSBOMDocument(in)
	if err != nil {
		return nil, err
	}
	version, digest, err := resolveVersion(ctx, tx, in.Service, in.Version, in.Digest)
	if err != nil {
		return nil, err
	}
	ref, err := s.EnsureService(ctx, tx, actor, in.Service, "pipeline", true)
	if err != nil {
		return nil, err
	}
	if err := core.Lock(ctx, tx, "dso/sbom/"+ref.ID); err != nil {
		return nil, err
	}
	sum := sha256.Sum256(d.raw)
	hash := hex.EncodeToString(sum[:])
	rc := &Receipt{Kind: "sbom", Service: ref.Name, ServiceID: ref.ID, Application: ref.AppID, Components: len(d.comps)}
	q := vulnsql.New(tx)
	id, already, err := storeSBOMRow(ctx, q, ref, d, version, digest, hash, rc)
	if err != nil {
		return nil, err
	}
	if already {
		return rc, nil
	}
	if err := s.linkSBOMComponents(ctx, tx, q, ref, id, d, version); err != nil {
		return nil, err
	}
	rc.ID, rc.Changed = id, true
	rc.Summary = fmt.Sprintf("SBOM %s di %s %s: %d componenti", d.format, ref.Name, version, len(d.comps))
	return rc, vulnAudit(ctx, tx, actor, "devsecops.sbom", "sbom", id, vulnSBOMAudit{Service: ref.ID, Format: d.format,
		Components: len(d.comps), SHA256: hash})
}

// sbomDoc è la SBOM ricevuta già validata e scomposta.
type sbomDoc struct {
	raw     []byte
	format  string
	spec    string
	comps   []comp
	edges   []depEdge
	refPURL map[string]string
}

// parseSBOMDocument controlla e scompone il documento: formato, componenti e dipendenze.
func parseSBOMDocument(in contract.SBOM) (*sbomDoc, error) {
	doc := bytes.TrimSpace(in.Document)
	if len(doc) == 0 || doc[0] != '{' {
		return nil, engine.Required("document", "serve il documento SBOM (oggetto JSON CycloneDX o SPDX)")
	}
	format := strings.ToLower(strings.TrimSpace(in.Format))
	if format == "" || format == strings.ToLower(contract.Version) {
		format = detectFormat(doc)
	}
	var cs []comp
	var spec string
	var err error
	var edges []depEdge
	switch format {
	case "cyclonedx":
		cs, spec, err = parseCycloneDX(doc)
		edges, _ = cdxEdges(doc)
	case "spdx":
		cs, spec, err = parseSPDX(doc)
		edges, _ = spdxEdges(doc)
	default:
		return nil, engine.InvalidValue("format", "formato della SBOM non riconosciuto (cyclonedx, spdx)")
	}
	if err != nil {
		return nil, engine.InvalidParams("validation.devsecops.sbom_invalid", "document", map[string]any{"detail": err.Error()}, "%s", err.Error())
	}
	// Dagli identificativi del documento ai purl normalizzati: servono a scrivere le dipendenze.
	refPURL := map[string]string{}
	for _, c := range cs {
		if n, ok := regComp(c); ok && c.Ref != "" {
			refPURL[c.Ref] = n.PURL
		}
	}
	cs = cleanComps(cs)
	if len(cs) > MaxComponents {
		return nil, engine.InvalidParams("validation.devsecops.sbom_too_many_components", "document", map[string]any{"max": MaxComponents}, "troppi componenti (massimo %d)", MaxComponents)
	}
	return &sbomDoc{raw: doc, format: format, spec: spec, comps: cs, edges: edges, refPURL: refPURL}, nil
}

// resolveVersion restituisce versione e digest ripuliti; senza versione la cerca dal digest
// di un artefatto già rilasciato.
func resolveVersion(ctx context.Context, tx pgx.Tx, svc contract.Service, rawVersion, rawDigest string) (string, string, error) {
	version, digest := core.Clip(rawVersion, 200), core.Clip(rawDigest, 200)
	var err error
	if version == "" {
		if version, err = versionOfDigest(ctx, tx, svc, digest); err != nil {
			return "", "", err
		}
	}
	if version == "" {
		return "", "", engine.Required("version", "serve la versione (o il digest di un artefatto già rilasciato)")
	}
	return version, digest, nil
}

// storeSBOMRow inserisce la riga della SBOM, oppure la sostituisce se il contenuto è cambiato
// (svuotando componenti e dipendenze). already è vero quando lo stesso documento era già
// stato ricevuto: la ricevuta è completa e non c'è altro da fare.
func storeSBOMRow(ctx context.Context, q *vulnsql.Queries, ref SvcRef, d *sbomDoc, version, digest, hash string, rc *Receipt) (id string, already bool, err error) {
	old, err := q.FindSBOM(ctx, vulnsql.FindSBOMParams{ServiceID: ref.ID, Version: version, Digest: digest, Format: d.format})
	id, oldHash, hadGraph := old.ID, old.DocumentSha256, old.HasGraph
	switch {
	// Lo stesso documento non cambia nulla, salvo uno ricevuto prima che si tenesse il grafo: si rilegge.
	case err == nil && oldHash == hash && (hadGraph || len(d.edges) == 0):
		rc.ID, rc.Summary = id, fmt.Sprintf("SBOM %s di %s %s già ricevuta", d.format, ref.Name, version)
		return id, true, nil
	case err == nil:
		if err := q.DeleteSBOMComponents(ctx, id); err != nil {
			return "", false, err
		}
		if err := q.DeleteSBOMEdges(ctx, id); err != nil {
			return "", false, err
		}
		// I componenti sono al più MaxComponents (controllato sopra): stanno in un int32.
		if err := q.ReplaceSBOM(ctx, vulnsql.ReplaceSBOMParams{ID: id, DocumentSha256: hash, SpecVersion: core.IngestOptional(d.spec), Components: int32(len(d.comps))}); err != nil {
			return "", false, err
		}
	case errors.Is(err, pgx.ErrNoRows):
		id, rc.Created = db.NewID(), true
		if err := q.InsertSBOM(ctx, vulnsql.InsertSBOMParams{ID: id, ServiceID: ref.ID, Version: version, Digest: digest, Format: d.format,
			SpecVersion: core.IngestOptional(d.spec), DocumentSha256: hash, Components: int32(len(d.comps))}); err != nil {
			return "", false, err
		}
	default:
		return "", false, err
	}
	return id, false, nil
}

// linkSBOMComponents scrive componenti, dipendenze e uso nell'applicazione della SBOM id.
func (s *Service) linkSBOMComponents(ctx context.Context, tx pgx.Tx, q *vulnsql.Queries, ref SvcRef, id string, d *sbomDoc, version string) error {
	ids, err := upsertComponents(ctx, tx, d.comps)
	if err != nil {
		return err
	}
	compIDs, scopes := make([]string, 0, len(ids)), make([]string, 0, len(ids))
	for _, c := range d.comps {
		compIDs, scopes = append(compIDs, ids[c.PURL]), append(scopes, c.Scope)
	}
	if err := q.InsertSBOMComponents(ctx, vulnsql.InsertSBOMComponentsParams{SbomID: id, ComponentIds: compIDs, Scopes: scopes}); err != nil {
		return err
	}
	if err := saveSBOMEdges(ctx, tx, id, d.edges, d.refPURL, ids); err != nil {
		return err
	}
	if ref.AppID != "" {
		if err := q.TouchComponentUsages(ctx, vulnsql.TouchComponentUsagesParams{ApplicationID: ref.AppID, ComponentIds: compIDs}); err != nil {
			return err
		}
	}
	// Le correzioni di questa versione confrontano le librerie mosse con quelle dichiarate.
	return s.RecheckFixes(ctx, tx, ref.ID, version)
}

// versionOfDigest trova la versione di un artefatto dal digest (rilasci e deploy del servizio).
func versionOfDigest(ctx context.Context, tx pgx.Tx, svc contract.Service, digest string) (string, error) {
	if digest == "" {
		return "", nil
	}
	v, err := vulnsql.New(tx).VersionOfDigest(ctx, vulnsql.VersionOfDigestParams{Service: strings.TrimSpace(svc.Name), Digest: digest})
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	return v, err
}

// maxSBOMEdges: oltre questo numero di dipendenze il grafo non si salva (non si salva a metà:
// un grafo parziale darebbe percorsi sbagliati).
const maxSBOMEdges = 500000

// saveSBOMEdges salva il grafo delle dipendenze dello SBOM. Le dipendenze che puntano a componenti
// che il documento non elenca si scartano. Se il grafo non c'è o è troppo grande, has_graph resta falso:
// il pannello dirà «percorso non disponibile» invece di inventarlo.
func saveSBOMEdges(ctx context.Context, tx pgx.Tx, sbomID string, edges []depEdge, refPURL, compIDs map[string]string) error {
	if len(edges) == 0 || len(edges) > maxSBOMEdges {
		return nil
	}
	froms, tos := make([]string, 0, len(edges)), make([]string, 0, len(edges))
	for _, e := range edges {
		to := compIDs[refPURL[e.To]]
		from := ""
		if e.From != "" {
			if from = compIDs[refPURL[e.From]]; from == "" {
				continue
			}
		}
		if to == "" || to == from {
			continue
		}
		froms, tos = append(froms, from), append(tos, to)
	}
	if len(tos) == 0 {
		return nil
	}
	q := vulnsql.New(tx)
	if err := q.InsertSBOMEdges(ctx, vulnsql.InsertSBOMEdgesParams{SbomID: sbomID, Froms: froms, Tos: tos}); err != nil {
		return err
	}
	return q.MarkSBOMHasGraph(ctx, sbomID)
}

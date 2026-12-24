package vulns

import (
	"context"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/core"
)

// Rimedi: le vulnerabilità da correggere raggruppate per l'intervento che le chiude, non per CVE.
//
// Una libreria con tre CVE si corregge una volta sola, portandola alla versione più bassa che le
// chiude tutte; i pacchetti del sistema operativo di un'immagine si correggono ricostruendo
// l'immagine; quelle senza correzione disponibile vanno decise (eccezione o mitigazione). Tre tipi:
//
//	image    ricostruire l'immagine: tutte le vulnerabilità dei pacchetti di sistema che hanno una correzione
//	library  portare una libreria alla versione obiettivo (diretta o transitiva: vedi Path)
//	no_fix   nessuna correzione disponibile: va deciso
//
// Il gruppo è per servizio: l'intervento si fa nel repository di quel servizio.

// Tipi di rimedio.
const (
	RemedyImage   = "image"
	RemedyLibrary = "library"
	RemedyNoFix   = "no_fix"
)

// Remedy è un intervento che chiude una o più vulnerabilità di un servizio.
type Remedy struct {
	// ID: servizio, tipo, pacchetto e versione attuale; stabile tra una lettura e l'altra.
	ID   string `json:"id"`
	Kind string `json:"kind"`
	// Layer: image o app, come nei finding.
	Layer        string  `json:"layer"`
	Package      string  `json:"package"`
	PURL         *string `json:"purl"`
	Current      string  `json:"current"`
	Target       string  `json:"target"`
	Jump         string  `json:"jump"`
	JumpUnstable bool    `json:"jump_unstable"`
	// Findings: le vulnerabilità chiuse da questo intervento (finding aperti).
	Findings     int        `json:"findings"`
	CVEs         []string   `json:"cves"`
	CVECount     int        `json:"cve_count"`
	Packages     []string   `json:"packages"`
	PackageCount int        `json:"package_count"`
	MaxSeverity  string     `json:"max_severity"`
	KEV          bool       `json:"kev"`
	DueAt        *time.Time `json:"due_at"`
	Overdue      bool       `json:"overdue"`
	FindingIDs   []string   `json:"finding_ids"`
	ServiceID    string     `json:"service_id"`
	Service      string     `json:"service"`
	AppID        *string    `json:"application_id"`
	AppKey       *string    `json:"application_key"`
	App          *string    `json:"application"`
	// Where: gli ambienti dove una versione del servizio con queste vulnerabilità gira adesso: sono
	// i posti da ritestare dopo l'intervento.
	Where   []VulnWhere       `json:"where"`
	Release *core.ReleaseLink `json:"release"`
	// Path: come il pacchetto arriva nel servizio (diretta, transitiva, non disponibile).
	Path *DepPath `json:"path"`
	// Image: l'immagine di base da cambiare, se si sa; ImageFiles i file che la usano; ImageFixes quanti dei suoi problemi
	// hanno già una correzione pubblicata.
	Image      string   `json:"image,omitempty"`
	ImageFiles []string `json:"image_files,omitempty"`
	ImageFixes int      `json:"image_fixes,omitempty"`
}

// RemedyList è la risposta di GET …/vuln/remedies.
type RemedyList struct {
	Items []Remedy `json:"items"`
	// Findings: le vulnerabilità da correggere considerate; WithFix quelle con una correzione.
	Findings int `json:"findings"`
	WithFix  int `json:"with_fix"`
	// Truncated: ce n'erano più di quante se ne leggono.
	Truncated bool `json:"truncated"`
	// Manual: i rilievi inseriti a mano (penetration test, audit) da correggere con gli stessi
	// filtri. Non hanno un pacchetto né una versione: nessun rimedio li raggruppa.
	Manual int `json:"manual"`
}

// RemedyRow è un rilievo da correggere prima del raggruppamento per rimedio: una riga per
// vulnerabilità, con servizio, applicazione, scadenza e se qualcuno l'ha in carico.
type RemedyRow struct {
	Source                                       string
	Assignee                                     string
	First                                        time.Time
	ID, CVE, Sev, Pkg, Installed, FixedIn, Layer string
	Due                                          *time.Time
	KEV                                          bool
	ServiceID, Service                           string
	AppID, AppKey, App, PURL                     *string
	Assigned                                     bool // qualcuno l'ha in carico
	Image                                        string
	ImageFiles                                   []string
}

// Remedies raggruppa le vulnerabilità da correggere per rimedio, con gli stessi filtri
// dell'elenco (applicazione, team, gravità, ambiente, ricerca).
func (s *Service) Remedies(ctx context.Context, tx pgx.Tx, actor engine.Actor, fl VulnFilter) (*RemedyList, error) {
	if !actor.Has(core.PermRead) {
		return nil, engine.ErrForbidden
	}
	all, out, err := s.RemedyRows(ctx, tx, actor, fl)
	if err != nil {
		return nil, err
	}
	out.Items, out.Findings, out.WithFix = GroupRemedies(all, s.NowUTC())
	if err := remedyWhere(ctx, tx, all, out.Items); err != nil {
		return nil, err
	}
	if err := s.RemedyPaths(ctx, tx, out.Items); err != nil {
		return nil, err
	}
	return out, nil
}

// RemedyRows legge le vulnerabilità da correggere del filtro, una riga per vulnerabilità.
func (s *Service) RemedyRows(ctx context.Context, tx pgx.Tx, actor engine.Actor, fl VulnFilter) ([]RemedyRow, *RemedyList, error) {
	return s.RemedyRowsFor(ctx, tx, actor, fl, nil)
}

// RemedyRowsFor è RemedyRows ristretta alle CVE indicate (nil = tutte); considera sempre e solo
// i rilievi da correggere, perché un rimedio è un lavoro ancora da fare.
func (s *Service) RemedyRowsFor(ctx context.Context, tx pgx.Tx, actor engine.Actor, fl VulnFilter, cves []string) ([]RemedyRow, *RemedyList, error) {
	pol, err := LoadVulnPolicy(ctx, tx)
	if err != nil {
		return nil, nil, err
	}
	now := s.NowUTC()
	// Si guardano solo le da correggere: un rimedio è un lavoro da fare.
	fl.Stage, fl.Due = "open", ""
	where, args := fl.Where(1, actor.MemberID, false, now, pol.SoonDays)
	if cves != nil {
		args = append(args, cves)
		where += " and f.cve=any($" + core.Itoa(len(args)) + "::text[])"
	}
	// SQL testuale: il filtro (where) e le colonne di base (vulnFrom) si compongono a runtime, e gli stessi frammenti servono anche al conteggio dei rilievi a mano.
	rows, err := tx.Query(ctx, `select f.id::text, f.cve, f.severity, coalesce(f.package, ''), coalesce(f.installed_version, ''), coalesce(f.fixed_in, ''),
		coalesce(f.layer, 'app'), f.due_at, f.kev, f.service_id::text, sv.name, f.application_element_id::text, ae.ref, ae.title, cmp.purl, f.assignee_id is not null,coalesce(am.display_name,''), f.first_seen, f.source`+
		VulnFrom+` left join components cmp on cmp.tenant_id = f.tenant_id and cmp.id = f.component_id
		where f.service_id is not null and `+where+` order by f.cve, f.id`, args...)
	if err != nil {
		return nil, nil, err
	}
	var all []RemedyRow
	for rows.Next() {
		var r RemedyRow
		if err := rows.Scan(&r.ID, &r.CVE, &r.Sev, &r.Pkg, &r.Installed, &r.FixedIn, &r.Layer, &r.Due, &r.KEV, &r.ServiceID, &r.Service, &r.AppID, &r.AppKey, &r.App, &r.PURL, &r.Assigned, &r.Assignee, &r.First, &r.Source); err != nil {
			rows.Close()
			return nil, nil, err
		}
		all = append(all, r)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, nil, err
	}
	if err := fillImages(ctx, tx, all); err != nil {
		return nil, nil, err
	}
	out := &RemedyList{Items: []Remedy{}}
	if err := tx.QueryRow(ctx, "select count(*)::int "+VulnFrom+" where f.service_id is null and f.source like 'manual:%' and "+where, args...).Scan(&out.Manual); err != nil {
		return nil, nil, err
	}
	return all, out, nil
}

// remedyAcc accumula le righe di un gruppo di rimedi prima della rifinitura.
type remedyAcc struct {
	r      Remedy
	cves   map[string]bool
	pkgs   map[string]bool
	target string
}

// GroupRemedies raggruppa le righe per servizio e intervento e ordina i gruppi: prima le
// vulnerabilità più gravi e sfruttate, poi quelle che ne chiudono di più.
func GroupRemedies(rows []RemedyRow, now time.Time) (items []Remedy, total, withFix int) {
	byID := map[string]*remedyAcc{}
	var order []string
	for _, f := range rows {
		total++
		target := core.TargetFor(f.Installed, f.FixedIn)
		kind, pkg, cur := RemedyLibrary, f.Pkg, f.Installed
		switch {
		case f.Image != "":
			// Si sa da quale immagine viene: si cambia quella, anche se non si sa ancora quale versione la corregge.
			kind, pkg, cur = RemedyImage, "", f.Image
		case target == "":
			// Senza correzione: per le librerie un gruppo per pacchetto; per l'immagine uno solo per servizio.
			kind = RemedyNoFix
			if f.Layer == "image" {
				pkg, cur = "", ""
			}
		case f.Layer == "image":
			kind, pkg, cur = RemedyImage, "", ""
		}
		if target != "" {
			withFix++
		}
		id := f.ServiceID + "|" + kind + "|" + f.Layer + "|" + pkg + "|" + cur
		a := byID[id]
		if a == nil {
			a = &remedyAcc{r: Remedy{ID: id, Kind: kind, Layer: f.Layer, Package: pkg, Current: cur, MaxSeverity: "info", ServiceID: f.ServiceID, Service: f.Service,
				AppID: f.AppID, AppKey: f.AppKey, App: f.App, PURL: f.PURL, CVEs: []string{}, Packages: []string{}, FindingIDs: []string{}, Where: []VulnWhere{}},
				cves: map[string]bool{}, pkgs: map[string]bool{}}
			byID[id] = a
			order = append(order, id)
		}
		a.r.ImageFiles = imageFiles(a.r.ImageFiles, f.ImageFiles)
		if f.Image != "" {
			a.r.Image = f.Image
			if target != "" {
				a.r.ImageFixes++
			}
		}
		a.add(f, kind, target)
	}
	for _, id := range order {
		items = append(items, byID[id].finish(now))
	}
	sortRemedies(items)
	return items, total, withFix
}

// add aggiunge al gruppo la riga f.
func (a *remedyAcc) add(f RemedyRow, kind, target string) {
	a.r.Findings++
	a.r.FindingIDs = append(a.r.FindingIDs, f.ID)
	a.cves[f.CVE] = true
	a.pkgs[f.Pkg] = true
	if SevRank[f.Sev] > SevRank[a.r.MaxSeverity] {
		a.r.MaxSeverity = f.Sev
	}
	a.r.KEV = a.r.KEV || f.KEV
	if f.Due != nil && (a.r.DueAt == nil || f.Due.Before(*a.r.DueAt)) {
		d := *f.Due
		a.r.DueAt = &d
	}
	// La versione obiettivo del gruppo è la più alta tra quelle che servono a ogni vulnerabilità.
	if target != "" && kind != RemedyImage && (a.target == "" || core.CompareVersions(target, a.target) > 0) {
		a.target = target
	}
}

// finish chiude il gruppo: elenchi ordinati e troncati, salto di versione, scadenza.
func (a *remedyAcc) finish(now time.Time) Remedy {
	r := a.r
	r.Target = a.target
	for c := range a.cves {
		r.CVEs = append(r.CVEs, c)
	}
	sort.Strings(r.CVEs)
	r.CVECount = len(r.CVEs)
	if len(r.CVEs) > 12 {
		r.CVEs = r.CVEs[:12]
	}
	for p := range a.pkgs {
		if p != "" {
			r.Packages = append(r.Packages, p)
		}
	}
	sort.Strings(r.Packages)
	r.PackageCount = len(r.Packages)
	if len(r.Packages) > 12 {
		r.Packages = r.Packages[:12]
	}
	if r.Kind == RemedyLibrary {
		r.Jump, r.JumpUnstable = core.VersionJump(r.Current, r.Target)
		if r.PURL != nil {
			r.Release = core.NewReleaseLink(*r.PURL, r.Target)
		}
	}
	if r.Kind != RemedyLibrary {
		r.PURL = nil
	}
	r.Overdue = r.DueAt != nil && r.DueAt.Before(now)
	return r
}

func sortRemedies(items []Remedy) {
	slices.SortStableFunc(items, func(a, b Remedy) int {
		switch {
		case a.Kind == RemedyNoFix != (b.Kind == RemedyNoFix):
			// I rimedi veri prima di quelli da decidere.
			if a.Kind == RemedyNoFix {
				return 1
			}
			return -1
		case SevRank[a.MaxSeverity] != SevRank[b.MaxSeverity]:
			return SevRank[b.MaxSeverity] - SevRank[a.MaxSeverity]
		case a.KEV != b.KEV:
			if a.KEV {
				return -1
			}
			return 1
		case a.Findings != b.Findings:
			return b.Findings - a.Findings
		}
		return strings.Compare(a.Service+"|"+a.Package, b.Service+"|"+b.Package)
	})
}

// remedyWhere riempie Where: gli ambienti dove gira una versione con le vulnerabilità del gruppo.
func remedyWhere(ctx context.Context, tx pgx.Tx, rows []RemedyRow, items []Remedy) error {
	vs := make([]VulnItem, len(rows))
	at := map[string]int{}
	for i, r := range rows {
		sid := r.ServiceID
		vs[i] = VulnItem{ID: r.ID, ServiceID: &sid}
		at[r.ID] = i
	}
	if err := FillVulnWhere(ctx, tx, vs); err != nil {
		return err
	}
	for i := range items {
		for _, fid := range items[i].FindingIDs {
			for _, w := range vs[at[fid]].Where {
				if !slices.ContainsFunc(items[i].Where, func(x VulnWhere) bool { return strings.EqualFold(x.Environment, w.Environment) }) {
					items[i].Where = append(items[i].Where, w)
				}
			}
		}
	}
	return nil
}

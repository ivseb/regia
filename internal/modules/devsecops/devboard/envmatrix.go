package devboard

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/core"
	"regia/internal/modules/devsecops/deploy"
	"regia/internal/modules/devsecops/internal/devboardsql"
	"regia/internal/modules/devsecops/vulns"
)

// Viste per ambiente: dove gira ogni versione di ogni servizio, con le CVE della versione che
// gira, e le analisi dei rami («in arrivo»). Gli ambienti sono quelli che Regia vede nei deploy,
// con i loro nomi: Regia non impone int, pre o prod.

// EnvColumn è un ambiente, nell'ordine del catalogo (ordinal) e poi per nome.
type EnvColumn struct {
	Name       string `json:"name"`
	Production bool   `json:"production"`
}

// EnvMatrix è la matrice applicazioni × ambienti.
type EnvMatrix struct {
	Envs        []EnvColumn `json:"envs"`
	Apps        []MatrixApp `json:"apps"`
	HasBranches bool        `json:"has_branches"`
	// HasPublished: almeno un servizio ha una versione pubblicata che non gira in nessun ambiente.
	HasPublished bool `json:"has_published"`
	Truncated    bool `json:"truncated"`
	// NoData sono le applicazioni del catalogo (negli stessi filtri) senza deploy né analisi:
	// non hanno righe nella matrice, ma chi guarda deve sapere che esistono.
	NoData []MatrixAppRef `json:"no_data"`
	// Temporary: gli ambienti temporanei, fuori dalle colonne e dai numeri.
	Temporary []TemporaryEnv `json:"temporary"`
}

// MatrixAppRef è un'applicazione nominata fuori dalla matrice.
type MatrixAppRef struct {
	Ref    string `json:"ref"`
	Title  string `json:"title"`
	Origin string `json:"origin"`
}

// MatrixApp è un'applicazione con i suoi servizi. ID vuoto: servizi senza applicazione.
type MatrixApp struct {
	ID       string          `json:"id"`
	Ref      *string         `json:"ref"`
	Title    string          `json:"title"`
	TeamID   *string         `json:"team_id"`
	Team     *string         `json:"team"`
	Origin   string          `json:"origin"` // internal | third_party
	Services []MatrixService `json:"services"`
}

// MatrixService è una riga della matrice: le celle sono per nome dell'ambiente.
type MatrixService struct {
	ID       string                 `json:"id"`
	Name     string                 `json:"name"`
	Cells    map[string]*MatrixCell `json:"cells"`
	Branches []BranchCell           `json:"branches"`
	// Published è l'ultima versione pubblicata (rilascio senza ambiente), con le sue CVE: non vuol
	// dire installata. Nil se il servizio non ne ha, se quella versione gira già in un ambiente o se ciò
	// che gira è arrivato dopo.
	Published *MatrixCell `json:"published"`
}

// MatrixCell è la versione che gira in un ambiente. Senza analisi di quella versione Analyzed è
// falso e i conteggi sono zero: «mai analizzata», non «pulita».
type MatrixCell struct {
	Version         string        `json:"version"`
	Since           time.Time     `json:"since"`
	ReleaseID       *string       `json:"release_id"`
	Analyzed        bool          `json:"analyzed"`
	ScannedAt       *time.Time    `json:"scanned_at"`
	Critical        int           `json:"critical"`
	High            int           `json:"high"`
	KEV             int           `json:"kev"`
	FixableCritical int           `json:"fixable_critical"`
	Failed          *FailedDeploy `json:"failed"`
	// OtherScan c'è solo se questa versione non è mai stata analizzata ma un'altra sì: l'ultima
	// analisi del servizio, di una versione diversa (per esempio un tag senza rilascio).
	OtherScan *OtherScan `json:"other_scan"`
	// Source: chi ha detto che gira qui (gitops, pipeline, manual, release); SignalAt: l'ultimo segnale.
	Source   string     `json:"source"`
	SignalAt *time.Time `json:"signal_at"`
	Health   string     `json:"health"` // healthy | degraded | unknown | ""
	URL      *string    `json:"url"`
	Exposure string     `json:"exposure"`
	// Waiting: una versione approvata e non ancora installata. Con Version vuota non gira ancora niente.
	Waiting *WaitingCell `json:"waiting"`
	// Behind: l'ambiente precedente del percorso ha una versione più nuova di questa. Hotfix: questa versione viene
	// da un ramo che al principale non è mai tornato, quindi l'ambiente precedente non ce l'ha.
	Behind string `json:"behind"`
	Hotfix string `json:"hotfix"`
}

// WaitingCell è una versione approvata che in un ambiente non c'è ancora.
type WaitingCell struct {
	Version    string     `json:"version"`
	At         time.Time  `json:"at"`
	ApprovedAt *time.Time `json:"approved_at"`
	Note       string     `json:"note"`
}

// OtherScan è l'ultima analisi di un servizio fatta su una versione diversa da quella che gira.
type OtherScan struct {
	Version   string    `json:"version"`
	ScannedAt time.Time `json:"scanned_at"`
}

// FailedDeploy è un deploy fallito dopo quello che gira: nell'ambiente gira ancora la versione
// precedente.
type FailedDeploy struct {
	Version string    `json:"version"`
	At      time.Time `json:"at"`
}

// BranchCell è l'ultima analisi di un ramo: cosa sta arrivando, fuori dai numeri degli ambienti.
type BranchCell struct {
	Branch    string    `json:"branch"`
	Version   string    `json:"version"`
	ScannedAt time.Time `json:"scanned_at"`
	Critical  int       `json:"critical"`
	High      int       `json:"high"`
}

// MatrixFilter restringe la matrice. Mine: le applicazioni dei team di chi guarda.
type MatrixFilter struct {
	ApplicationReleases bool `json:"-"`
	Team                string
	Application         string
	Mine                bool
	Q                   string
	// Origin: third_party, internal o vuoto (tutte), come in VulnFilter.
	Origin string
}

// branchDays: le analisi dei rami più vecchie non si mostrano.
const branchDays = 60

// maxBranches per servizio, le più recenti.
const maxBranches = 6

// EnvServiceScope costruisce la condizione sui servizi (alias sv, ae, a) per team e applicazione. I
// servizi di un'applicazione riservata si vedono solo se chi guarda può vedere l'applicazione.
func EnvServiceScope(team, application, origin string, mine bool, member, q string, args *[]any) string {
	arg := func(v any) string {
		*args = append(*args, v)
		return "$" + strconv.Itoa(len(*args))
	}
	cond := []string{"sv.archived_at is null", "(ae.confidential_root_id is null or conf_viewer_ok(ae.confidential_root_id))"}
	switch {
	case team == "none":
		cond = append(cond, "a.owner_team_id is null")
	case team != "":
		cond = append(cond, "a.owner_team_id::text = "+arg(team))
	}
	if c := vulns.OriginCond(origin, "a.origin"); c != "" {
		cond = append(cond, c)
	}
	if application != "" {
		p := arg(application)
		cond = append(cond, "(ae.id::text = "+p+" or ae.id = element_ref_id("+p+"))")
	}
	if mine && member != "" {
		cond = append(cond, "a.owner_team_id in (select tm.unit_id from unit_members tm where tm.member_id::text = "+arg(member)+")")
	}
	if q = strings.TrimSpace(q); q != "" {
		p := arg("%" + strings.ToLower(q) + "%")
		cond = append(cond, "(lower(sv.name) like "+p+" or lower(coalesce(ae.title, '')) like "+p+" or lower(coalesce(ae.ref, '')) like "+p+")")
	}
	return strings.Join(cond, " and ")
}

// EnvServiceFrom è la clausola FROM comune delle query sui servizi: servizio, applicazione (se non
// cancellata), suo dettaglio e team proprietario. I filtri di EnvServiceScope usano questi alias.
const EnvServiceFrom = `
	from services sv
	left join elements ae on ae.tenant_id = sv.tenant_id and ae.id = sv.application_element_id and ae.deleted_at is null
	left join ext_application a on a.tenant_id = ae.tenant_id and a.element_id = ae.id
	left join org_units t on t.tenant_id = a.tenant_id and t.id = a.owner_team_id`

// EnvMatrix calcola la matrice applicazioni × ambienti per i servizi che hanno almeno un deploy
// o un'analisi.
func (s *Service) EnvMatrix(ctx context.Context, tx pgx.Tx, actor engine.Actor, fl MatrixFilter) (*EnvMatrix, error) {
	if !actor.Has(core.PermRead) {
		return nil, engine.ErrForbidden
	}
	var args []any
	scope := EnvServiceScope(fl.Team, fl.Application, fl.Origin, fl.Mine, actor.MemberID, fl.Q, &args)
	// Testuale: il filtro dei servizi (envServiceScope, envServiceFrom) si compone a runtime.
	rows, err := tx.Query(ctx, `select sv.id::text, sv.name, ae.id::text, ae.ref, ae.title, t.id::text, t.name, coalesce(a.origin, 'internal')`+EnvServiceFrom+`
		where `+scope+` and (exists (select 1 from deployments d where d.tenant_id = sv.tenant_id and d.service_id = sv.id)
		  or exists (select 1 from releases r where r.tenant_id = sv.tenant_id and r.service_id = sv.id)
		  or exists (select 1 from vuln_reports r where r.tenant_id = sv.tenant_id and r.service_id = sv.id))
		order by lower(ae.title) nulls last, lower(sv.name)`, args...)
	if err != nil {
		return nil, err
	}
	out := &EnvMatrix{Envs: []EnvColumn{}, Apps: []MatrixApp{}, NoData: []MatrixAppRef{}, Temporary: []TemporaryEnv{}}
	type pos struct{ app, svc int }
	at := map[string]pos{}
	var ids []string
	appAt := map[string]int{}
	for rows.Next() {
		var sid, sname string
		var appID, ref, title, teamID, team *string
		var origin string
		if err := rows.Scan(&sid, &sname, &appID, &ref, &title, &teamID, &team, &origin); err != nil {
			rows.Close()
			return nil, err
		}
		key := ""
		if appID != nil {
			key = *appID
		}
		i, ok := appAt[key]
		if !ok {
			app := MatrixApp{ID: key, Ref: ref, TeamID: teamID, Team: team, Origin: origin, Services: []MatrixService{}}
			if title != nil {
				app.Title = *title
			}
			out.Apps = append(out.Apps, app)
			i = len(out.Apps) - 1
			appAt[key] = i
		}
		out.Apps[i].Services = append(out.Apps[i].Services, MatrixService{ID: sid, Name: sname, Cells: map[string]*MatrixCell{}, Branches: []BranchCell{}})
		at[sid] = pos{i, len(out.Apps[i].Services) - 1}
		ids = append(ids, sid)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	// I servizi senza applicazione in fondo.
	slices.SortStableFunc(out.Apps, func(a, b MatrixApp) int {
		if (a.ID == "") != (b.ID == "") {
			if a.ID == "" {
				return 1
			}
			return -1
		}
		return 0
	})
	for i := range out.Apps {
		for j, sv := range out.Apps[i].Services {
			at[sv.ID] = pos{i, j}
		}
	}
	if fl.Application == "" && !out.Truncated {
		if err := s.matrixNoData(ctx, tx, actor, fl, out); err != nil {
			return nil, err
		}
	}
	if len(ids) == 0 {
		// Matrice vuota: le applicazioni senza dati sono già nominate qui sopra.
		return out, nil
	}
	svc := func(id string) *MatrixService { p := at[id]; return &out.Apps[p.app].Services[p.svc] }

	// Le versioni che girano, con le CVE della versione e l'ultimo deploy fallito dopo.
	only := "d.service_id = any($1::uuid[])"
	// Testuale: il filtro dei servizi (envServiceScope, envServiceFrom) e le condizioni sulle vulnerabilità (countSev, envOpenCond) si compongono a runtime.
	rows, err = tx.Query(ctx, `
		with run as (`+vulns.EnvRunningSQL(only)+`),
		rep as (`+vulns.EnvReportsSQL(only)+`),
		cnt as (
			select rep.service_id, rep.environment_id, max(rep.scanned_at) as scanned_at,
				`+vulns.CountSev("critical", "")+` as critical,
				`+vulns.CountSev("high", "")+` as high,
				`+vulns.CountVulns(`f.kev`)+` as kev,
				`+vulns.CountSev("critical", `f.fixed_in is not null`)+` as fixable
			from rep
			left join vuln_report_findings l on l.report_id = rep.report_id
			left join findings f on f.id = l.finding_id and `+vulns.EnvOpenCond+`
			group by 1, 2
		), fail as (
			select distinct on (d.service_id, d.environment_id) d.service_id, d.environment_id, d.version, d.started_at
			from deployments d where `+only+` and d.status = 'failed'
			order by d.service_id, d.environment_id, d.started_at desc
		)
		select run.service_id::text, run.name, run.is_production, run.ordinal, run.version, run.started_at, run.release_id::text,
			coalesce((select d.source from deployments d where d.service_id = run.service_id and d.environment_id = run.environment_id and d.version = run.version
				and d.started_at = run.started_at order by d.received_at desc limit 1), ''), i.signal_at, coalesce(i.health, ''), i.url, coalesce(i.exposure, ''),
			cnt.scanned_at, coalesce(cnt.critical, 0), coalesce(cnt.high, 0), coalesce(cnt.kev, 0), coalesce(cnt.fixable, 0),
			fail.version, fail.started_at
		from run
		left join installations i on i.service_id = run.service_id and i.environment_id = run.environment_id
		left join cnt on cnt.service_id = run.service_id and cnt.environment_id = run.environment_id
		left join fail on fail.service_id = run.service_id and fail.environment_id = run.environment_id and fail.started_at > run.started_at
		order by run.ordinal, run.name`, ids)
	if err != nil {
		return nil, err
	}
	var sid, env string
	var prod bool
	var ord int
	var failV *string
	var failAt *time.Time
	var c MatrixCell
	_, err = pgx.ForEachRow(rows, []any{&sid, &env, &prod, &ord, &c.Version, &c.Since, &c.ReleaseID, &c.Source, &c.SignalAt, &c.Health, &c.URL, &c.Exposure, &c.ScannedAt, &c.Critical, &c.High, &c.KEV,
		&c.FixableCritical, &failV, &failAt}, func() error {
		if !slices.ContainsFunc(out.Envs, func(e EnvColumn) bool { return e.Name == env }) {
			out.Envs = append(out.Envs, EnvColumn{Name: env, Production: prod})
		}
		cell := c
		cell.Analyzed = c.ScannedAt != nil
		if failV != nil && failAt != nil {
			cell.Failed = &FailedDeploy{Version: *failV, At: *failAt}
		}
		svc(sid).Cells[env] = &cell
		return nil
	})
	if err != nil {
		return nil, err
	}

	// L'ultima versione pubblicata che non gira da nessuna parte: Since è la data di pubblicazione.
	// Testuale: il filtro dei servizi (envServiceScope, envServiceFrom) e le condizioni sulle vulnerabilità (countSev, envOpenCond) si compongono a runtime.
	rows, err = tx.Query(ctx, `
		with pub as (
			select distinct on (r.service_id) r.service_id, r.id, r.version, r.released_at from releases r
			where r.service_id = any($1::uuid[]) and r.environment_id is null
			order by r.service_id, r.released_at desc, r.id desc
		), rep as (
			select distinct on (pub.service_id, vr.scanner) pub.service_id, vr.id, vr.scanned_at
			from pub join vuln_reports vr on vr.service_id = pub.service_id and lower(vr.version) = lower(pub.version)
			order by pub.service_id, vr.scanner, vr.scanned_at desc
		)
		select pub.service_id::text, pub.version, pub.released_at, pub.id::text, max(rep.scanned_at),
			`+vulns.CountSev("critical", "")+`, `+vulns.CountSev("high", "")+`,
			`+vulns.CountVulns(`f.kev`)+`, `+vulns.CountSev("critical", `f.fixed_in is not null`)+`
		from pub
		left join rep on rep.service_id = pub.service_id
		left join vuln_report_findings l on l.report_id = rep.id
		left join findings f on f.id = l.finding_id and `+vulns.EnvOpenCond+`
		group by 1, 2, 3, 4`, ids)
	if err != nil {
		return nil, err
	}
	var p MatrixCell
	_, err = pgx.ForEachRow(rows, []any{&sid, &p.Version, &p.Since, &p.ReleaseID, &p.ScannedAt, &p.Critical, &p.High, &p.KEV, &p.FixableCritical}, func() error {
		// Già installata da qualche parte, o superata da ciò che gira (in produzione, se c'è): non è in attesa.
		var last, lastProd time.Time
		for env, cell := range svc(sid).Cells {
			if strings.EqualFold(cell.Version, p.Version) {
				return nil
			}
			if cell.Since.After(last) {
				last = cell.Since
			}
			if cell.Since.After(lastProd) && slices.ContainsFunc(out.Envs, func(e EnvColumn) bool { return e.Name == env && e.Production }) {
				lastProd = cell.Since
			}
		}
		if !lastProd.IsZero() {
			last = lastProd
		}
		if last.After(p.Since) {
			return nil
		}
		cell := p
		cell.Analyzed = p.ScannedAt != nil
		svc(sid).Published = &cell
		out.HasPublished = true
		return nil
	})
	if err != nil {
		return nil, err
	}

	// Versioni mai analizzate: se il servizio ha un'analisi di un'altra versione lo si dice, perché
	// «mai analizzata» accanto a un elenco di vulnerabilità di quel servizio sembra un errore.
	others, err := devboardsql.New(tx).EnvLastScans(ctx, ids)
	if err != nil {
		return nil, err
	}
	for _, r := range others {
		o := OtherScan{Version: r.Version, ScannedAt: r.ScannedAt}
		for _, cell := range svc(r.ServiceID).Cells {
			if !cell.Analyzed && !strings.EqualFold(cell.Version, o.Version) {
				other := o
				cell.OtherScan = &other
			}
		}
	}

	// Le analisi dei rami: l'ultima per ramo, con le CVE ancora da decidere.
	durable, err := deploy.DurableBranches(ctx, tx)
	if err != nil {
		return nil, err
	}
	// Testuale: il filtro dei servizi (envServiceScope, envServiceFrom) e le condizioni sulle vulnerabilità (countSev, envOpenCond) si compongono a runtime.
	rows, err = tx.Query(ctx, `
		with br as (
			select distinct on (r.service_id, r.branch) r.id, r.service_id, r.branch, r.version, r.scanned_at
			from vuln_reports r
			where r.service_id = any($1::uuid[]) and r.branch <> '' and r.scanned_at > now() - $2::int * interval '1 day'
			order by r.service_id, r.branch, r.scanned_at desc
		)
		select br.service_id::text, br.branch, br.version, br.scanned_at,
			`+vulns.CountSev("critical", "")+`, `+vulns.CountSev("high", "")+`
		from br
		left join vuln_report_findings l on l.report_id = br.id
		left join findings f on f.id = l.finding_id and `+vulns.EnvOpenCond+`
		group by 1, 2, 3, 4 order by 1, 4 desc`, ids, branchDays)
	if err != nil {
		return nil, err
	}
	var b BranchCell
	_, err = pgx.ForEachRow(rows, []any{&sid, &b.Branch, &b.Version, &b.ScannedAt, &b.Critical, &b.High}, func() error {
		// Solo i rami duraturi: quelli effimeri (feature/*, pull request) non stanno nella matrice.
		if !deploy.BranchIsDurable(durable, b.Branch) {
			return nil
		}
		out.HasBranches = true
		if sv := svc(sid); len(sv.Branches) < maxBranches {
			sv.Branches = append(sv.Branches, b)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, s.matrixAhead(ctx, tx, actor, fl, out)
}

// matrixAhead aggiunge ciò che sta tra un ambiente e l'altro: le versioni approvate e non installate, chi è
// indietro rispetto all'ambiente precedente, le correzioni urgenti mai tornate nel ramo principale, e gli
// ambienti temporanei.
func (s *Service) matrixAhead(ctx context.Context, tx pgx.Tx, actor engine.Actor, fl MatrixFilter, out *EnvMatrix) error {
	board, _, err := s.LoadBoard(ctx, tx, actor.MemberID, fl)
	if err != nil {
		return err
	}
	if out.Temporary, err = s.TemporaryEnvs(ctx, tx, board); err != nil {
		return err
	}
	by := map[string]*BoardService{}
	for _, b := range board {
		by[b.ID] = b
	}
	type col struct {
		name string
		prod bool
	}
	var extra []col
	for i := range out.Apps {
		for j := range out.Apps[i].Services {
			sv := &out.Apps[i].Services[j]
			b := by[sv.ID]
			if b == nil {
				continue
			}
			for k, r := range b.Running {
				cell := sv.Cells[r.Env]
				if cell == nil {
					continue
				}
				if x := b.Unmerged(r.Commit); x != nil && r.Production { // in prova è il giro normale, non una correzione urgente
					cell.Hotfix = x.Ref
				}
				if k > 0 && cell.Hotfix == "" {
					// Il confronto è con l'ambiente precedente più vicino; tra produzioni vale quella più avanti.
					prev := b.Running[k-1]
					if core.CompareVersions(prev.Version, r.Version) > 0 && prev.Since.After(r.Since) {
						cell.Behind = prev.Env
					}
				}
			}
			for _, w := range b.Waiting {
				cell := sv.Cells[w.Env]
				if cell == nil {
					cell = &MatrixCell{}
					sv.Cells[w.Env] = cell
					extra = append(extra, col{w.Env, w.Production})
				}
				cell.Waiting = &WaitingCell{Version: w.Version, At: w.At.UTC(), ApprovedAt: w.ApprovedAt, Note: w.Note}
			}
		}
	}
	for _, c := range extra {
		if !slices.ContainsFunc(out.Envs, func(e EnvColumn) bool { return e.Name == c.name }) {
			out.Envs = append(out.Envs, EnvColumn{Name: c.name, Production: c.prod})
		}
	}
	return nil
}

// matrixNoData elenca le applicazioni del catalogo che la matrice non mostra perché nessun loro
// servizio ha un deploy o un'analisi, con gli stessi filtri di team e di ricerca.
func (s *Service) matrixNoData(ctx context.Context, tx pgx.Tx, actor engine.Actor, fl MatrixFilter, out *EnvMatrix) error {
	out.NoData = out.NoData[:0] // chiamata una volta sola; se ripetuta non raddoppia l'elenco
	shown := []string{}
	for _, a := range out.Apps {
		if a.ID != "" {
			shown = append(shown, a.ID)
		}
	}
	args := []any{shown}
	arg := func(v any) string {
		args = append(args, v)
		return "$" + strconv.Itoa(len(args))
	}
	// Un'applicazione ritirata dall'inventario (senza più servizi attivi) non è «senza dati»: non c'è più.
	cond := "ae.deleted_at is null and ae.id <> all($1::uuid[]) and coalesce(a.lifecycle, '') <> 'retired'" +
		" and (ae.confidential_root_id is null or conf_viewer_ok(ae.confidential_root_id))"
	switch {
	case fl.Team == "none":
		cond += " and a.owner_team_id is null"
	case fl.Team != "":
		cond += " and a.owner_team_id::text = " + arg(fl.Team)
	}
	if fl.Mine && actor.MemberID != "" {
		cond += " and a.owner_team_id in (select tm.unit_id from unit_members tm where tm.member_id::text = " + arg(actor.MemberID) + ")"
	}
	if c := vulns.OriginCond(fl.Origin, "a.origin"); c != "" {
		cond += " and " + c
	}
	if q := strings.TrimSpace(fl.Q); q != "" {
		p := arg("%" + strings.ToLower(q) + "%")
		cond += " and (lower(ae.title) like " + p + " or lower(ae.ref) like " + p + ")"
	}
	// Testuale: il filtro dell'elenco (envServiceScope e condizioni facoltative) si compone a runtime.
	rows, err := tx.Query(ctx, `select ae.ref, ae.title, a.origin from elements ae
		join ext_application a on a.tenant_id = ae.tenant_id and a.element_id = ae.id
		where `+cond+` order by lower(ae.title)`, args...)
	if err != nil {
		return err
	}
	var r MatrixAppRef
	_, err = pgx.ForEachRow(rows, []any{&r.Ref, &r.Title, &r.Origin}, func() error {
		out.NoData = append(out.NoData, r)
		return nil
	})
	return err
}

// Envs elenca gli ambienti con almeno una versione che ci gira, per il selettore «Stai guardando».
func (s *Service) Envs(ctx context.Context, tx pgx.Tx, actor engine.Actor) ([]EnvColumn, error) {
	if !actor.Has(core.PermRead) {
		return nil, engine.ErrForbidden
	}
	rows, err := devboardsql.New(tx).EnvActive(ctx)
	if err != nil {
		return nil, err
	}
	out := []EnvColumn{}
	for _, r := range rows {
		out = append(out, EnvColumn{Name: r.Name, Production: r.IsProduction})
	}
	return out, nil
}

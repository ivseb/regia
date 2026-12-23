package devboard

import (
	"context"
	"errors"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/core"
	"regia/internal/modules/devsecops/deploy"
	"regia/internal/modules/devsecops/internal/devboardsql"
	"regia/internal/modules/devsecops/vulns"
	"regia/internal/platform/sqlval"
)

// Sviluppo: una riga per ogni ramo o pull request attiva. Si seguono i rami, non le persone.

// DevBranch è una riga del pannello.
type DevBranch struct {
	ID      string `json:"id"`
	Service string `json:"service_id"`
	Ref     string `json:"ref"`
	Kind    string `json:"kind"` // branch | pull_request
	Number  int    `json:"number"`
	Title   string `json:"title"`
	Target  string `json:"target"`
	State   string `json:"state"`  // open | draft
	Origin  string `json:"origin"` // person | bot
	Default bool   `json:"default"`
	// Lasting: resta in vista anche fermo (principale, duraturo o legato a un ambiente).
	Lasting     bool       `json:"lasting"`
	Environment string     `json:"environment"`
	Ahead       *int       `json:"ahead"`
	Behind      *int       `json:"behind"`
	URL         *string    `json:"url"`
	OpenedAt    *time.Time `json:"opened_at"`
	LastAt      time.Time  `json:"last_at"`
	Pipeline    Pipeline   `json:"pipeline"`
	Vulns       BranchDiff `json:"vulns"`
	// Runs: dove gira una versione uscita da questo ramo. Released e Unreleased valgono per il ramo principale:
	// l'ultima versione pubblicata e quanti commit non sono ancora usciti (né pubblicati né installati).
	Runs       []BranchRun `json:"runs"`
	Released   string      `json:"released"`
	ReleasedAt *time.Time  `json:"released_at"`
	Unreleased int         `json:"unreleased"`
	// Updates: gli aggiornamenti in attesa, sulla riga del ramo principale.
	Updates int `json:"updates"`
	// Attention: perché la riga chiede qualcosa a qualcuno; nil se non c'è niente da fare.
	Attention *Attention `json:"attention"`
	// Turn: chi deve muoversi perché il ramo vada avanti. broken, review, fix, going; vuoto se è un ramo che resta e sta bene.
	Turn string `json:"turn"`
}

// BranchRun è un ambiente in cui gira una versione del ramo. Exact: gira proprio l'ultimo commit del ramo.
type BranchRun struct {
	Environment string `json:"environment"`
	Production  bool   `json:"production"`
	Version     string `json:"version"`
	Exact       bool   `json:"exact"`
	// Temporary: l'ambiente è nato per questo ramo e si spegne con lui.
	Temporary bool `json:"temporary"`
}

// AddTemporary aggiunge ai rami gli ambienti temporanei nati per loro.
func AddTemporary(service string, rows []DevBranch, temps []TemporaryEnv) {
	for _, t := range temps {
		for i := range rows {
			if t.ServiceID == service && t.Branch != "" && rows[i].Ref == t.Branch {
				rows[i].Runs = append(rows[i].Runs, BranchRun{Environment: t.Name, Version: t.Version, Temporary: true})
			}
		}
	}
}

// describedCommit è il commit in fondo alle versioni di «git describe»: 1.4.0-12-g3f2a9bc.
var describedCommit = regexp.MustCompile(`-g([0-9a-f]{7,40})$`)

// branchRuns: dove gira il ramo. Un ramo secondario si riconosce dal commit o dall'ambiente che alimenta; tutto ciò
// che non viene da un ramo secondario è uscito dal principale.
func (b *BoardService) branchRuns(x *boardBranch) []BranchRun {
	out := []BranchRun{}
	feeds := func(y *boardBranch, r BoardRun) bool {
		return y.Environment != "" && strings.EqualFold(y.Environment, r.Env) || sameCommit(y.Commit, r.Commit)
	}
	def := b.defaultBranch()
	for _, r := range b.Running {
		if m := describedCommit.FindStringSubmatch(r.Version); r.Commit == "" && m != nil {
			r.Commit = m[1]
		}
		mine := feeds(x, r)
		if x == def && !mine {
			mine = !slices.ContainsFunc(b.Branches, func(y boardBranch) bool {
				return y.ID != x.ID && (y.State == "open" || y.State == "draft") && feeds(&y, r)
			})
		}
		if mine {
			out = append(out, BranchRun{Environment: r.Env, Production: r.Production, Version: r.Version, Exact: sameCommit(x.Commit, r.Commit)})
		}
	}
	return out
}

// BranchDiff confronta le critiche e le alte del ramo con quelle della sua destinazione.
type BranchDiff struct {
	Analyzed bool `json:"analyzed"`
	// Version: i numeri sono di questa versione e non del ramo (il principale, quando la pipeline analizza solo le versioni).
	Version string `json:"version"`
	// Base: con che cosa si confronta. branch, production, environment, published; vuoto se non c'è un termine di paragone.
	Base      string     `json:"base"`
	BaseName  string     `json:"base_name"`
	Added     int        `json:"added"`
	Fixed     int        `json:"fixed"`
	Critical  int        `json:"critical"`
	High      int        `json:"high"`
	ScannedAt *time.Time `json:"scanned_at"`
}

// Attention è un motivo, con i numeri per dirlo, e l'azione che lo risolve.
type Attention struct {
	// Code: new_vulns, failed, blocked, ready, hotfix, unmerged, review, never_ran, never_scanned.
	Code string `json:"code"`
	N    int    `json:"n"`
	Days int    `json:"days"`
	Name string `json:"name"`
	// Action: rerun, merge_update, rescan o open (si apre la pagina del repository).
	Action string `json:"action"`
	// Update: l'aggiornamento (dependency_updates) a cui si riferisce l'azione.
	Update string `json:"update,omitempty"`
}

// DevService è un servizio con le sue righe.
type DevService struct {
	ID       string      `json:"id"`
	Name     string      `json:"name"`
	Provider string      `json:"provider"`
	AppRef   *string     `json:"application_ref"`
	App      *string     `json:"application"`
	TeamID   *string     `json:"team_id"`
	Team     *string     `json:"team"`
	Branches []DevBranch `json:"branches"`
}

// Development è il pannello Sviluppo.
type Development struct {
	Services []DevService `json:"services"`
	// Closed e Stale: i rami fuori dalla vista, già uniti o chiusi negli ultimi 90 giorni e fermi da più di Days giorni.
	Closed    int  `json:"closed"`
	Stale     int  `json:"stale"`
	Days      int  `json:"days"`
	Truncated bool `json:"truncated"`
	// Silent: i servizi nostri di cui non arriva nessun ramo.
	Silent []MatrixAppRef `json:"silent"`
}

// DaysSince conta i giorni interi trascorsi da «at» a «now»; mai negativo, anche se «at» è nel futuro.
func DaysSince(now, at time.Time) int { return max(0, int(now.Sub(at).Hours()/24)) }

// branchDiff confronta un ramo con la destinazione, se è stata analizzata, altrimenti con ciò che gira.
func (b *BoardService) branchDiff(x *boardBranch) BranchDiff {
	out := BranchDiff{}
	sc := b.branchScans[x.Ref]
	if sc == nil {
		if v := b.Scan(b.lastScanned); v != nil && x == b.defaultBranch() {
			at := v.At.UTC()
			return BranchDiff{Analyzed: true, Version: b.lastScanned, Critical: v.Critical, High: v.High, ScannedAt: &at}
		}
		return out
	}
	at := sc.At.UTC()
	out.Analyzed, out.Critical, out.High, out.ScannedAt = true, sc.Critical, sc.High, &at
	var base *BoardScan
	if !x.Default {
		target := x.Target
		if target == "" {
			if d := b.defaultBranch(); d != nil {
				target = d.Ref
			}
		}
		if target != "" && target != x.Ref {
			if base = b.branchScans[target]; base != nil {
				out.Base, out.BaseName = "branch", target
			}
		}
	}
	if base == nil {
		kind, v := b.Reference()
		if base = b.Scan(v); base != nil {
			out.Base, out.BaseName = kind, v
		}
	}
	if base != nil {
		out.Added, out.Fixed = sc.Diff(base)
	}
	return out
}

// lasting: il ramo resta in vista anche fermo.
func (x *boardBranch) lasting() bool { return x.Default || x.Durable || x.Environment != "" }

func (b *BoardService) attention(x *boardBranch, d BranchDiff, now time.Time) *Attention {
	p := x.Pipeline
	u := b.openUpdate(x)
	upID := ""
	if u != nil {
		upID = u.ID
	}
	bot := x.Origin == "bot" || u != nil
	if a := attentionPipeline(x, d, now, bot, upID); a != nil {
		// Il ramo principale si conta da quando ha smesso di passare, non dall'ultimo tentativo.
		if since, _ := b.FailingSince(); a.Code == "failed" && since != nil && x == b.defaultBranch() {
			a.Days = DaysSince(now, *since)
		}
		return a
	}
	if a := b.attentionUnmerged(x); a != nil {
		return a
	}
	since := x.LastAt
	if p.At != nil && p.At.After(since) {
		since = *p.At
	}
	return b.attentionIdle(x, d, now, since, bot, upID)
}

// openUpdate è l'aggiornamento di dipendenze ancora aperto su un ramo.
func (b *BoardService) openUpdate(x *boardBranch) *DependencyUpdate {
	for i := range b.Updates {
		if b.Updates[i].Ref == x.Ref && b.Updates[i].State == "open" {
			return &b.Updates[i]
		}
	}
	return nil
}

// attentionPipeline segnala le nuove vulnerabilità e le pipeline fallite di un ramo.
func attentionPipeline(x *boardBranch, d BranchDiff, now time.Time, bot bool, upID string) *Attention {
	p := x.Pipeline
	switch {
	case d.Analyzed && d.Added > 0 && !x.lasting():
		return &Attention{Code: "new_vulns", N: d.Added, Action: "open"}
	case p.State == PipelineFailed && bot:
		return &Attention{Code: "blocked", N: d.Fixed, Days: DaysSince(now, *p.At), Name: p.Stage, Action: "rerun", Update: upID}
	case p.State == PipelineFailed:
		return &Attention{Code: "failed", Days: DaysSince(now, *p.At), Name: p.Stage, Action: "rerun"}
	}
	return nil
}

// attentionUnmerged segnala il ramo da cui è uscita una versione che al principale non è mai tornata.
func (b *BoardService) attentionUnmerged(x *boardBranch) *Attention {
	for _, r := range b.Running {
		if r.Production {
			if m := b.Unmerged(r.Commit); m != nil && m.ID == x.ID {
				return &Attention{Code: "hotfix", Name: r.Version, N: IntOr(x.Ahead), Action: "open"}
			}
		}
	}
	if r := b.LastRelease(); r != nil && !b.onTrial(r.Version) {
		if m := b.Unmerged(r.Commit); m != nil && m.ID == x.ID {
			return &Attention{Code: "unmerged", Name: r.Version, N: IntOr(x.Ahead), Action: "open"}
		}
	}
	return nil
}

// attentionIdle segnala i rami fermi: da unire, da rivedere, mai eseguiti o mai analizzati.
func (b *BoardService) attentionIdle(x *boardBranch, d BranchDiff, now, since time.Time, bot bool, upID string) *Attention {
	p := x.Pipeline
	pr := x.Kind == "pull_request" && x.State == "open"
	switch {
	case pr && bot && p.State == PipelinePassed && DaysSince(now, since) >= deploy.ReadyDays:
		return &Attention{Code: "ready", Days: DaysSince(now, since), Action: "merge_update", Update: upID}
	case pr && p.State == PipelinePassed && DaysSince(now, since) >= deploy.ReviewDays:
		return &Attention{Code: "review", Days: DaysSince(now, since), Action: "open"}
	case p.State == PipelineNone && !x.Default && (b.anyRun || x.Kind == "pull_request") && DaysSince(now, x.LastAt) >= 1:
		return &Attention{Code: "never_ran", Days: DaysSince(now, x.LastAt), Action: "rerun"}
	case x.Default && !d.Analyzed && b.Origin != "third_party":
		return &Attention{Code: "never_scanned", Action: "rescan"}
	}
	return nil
}

// BranchStaleDays dà i giorni senza attività dopo cui un ramo è «fermo»: il valore configurato
// dall'organizzazione, o quello predefinito se non è stato impostato.
func BranchStaleDays(ctx context.Context, tx pgx.Tx) (int, error) {
	n, err := devboardsql.New(tx).BranchStaleDays(ctx)
	if errors.Is(err, pgx.ErrNoRows) {
		return deploy.DefaultBranchDays, nil
	}
	return int(n), err
}

// DevBranches sono le righe in vista di un servizio, dal ramo principale in poi, con quelle fuori.
func (b *BoardService) DevBranches(now time.Time, days int) (rows []DevBranch, closed, stale int) {
	rows = []DevBranch{}
	for i := range b.Branches {
		x := &b.Branches[i]
		if x.State != "open" && x.State != "draft" {
			if DaysSince(now, x.LastAt) <= 90 {
				closed++
			}
			continue
		}
		if !x.lasting() && DaysSince(now, x.LastAt) > days {
			stale++
			continue
		}
		d := b.branchDiff(x)
		r := DevBranch{ID: x.ID, Service: b.ID, Ref: x.Ref, Kind: x.Kind, Number: x.Number, Title: x.Title, Target: x.Target, State: x.State, Origin: x.Origin,
			Default: x.Default, Lasting: x.lasting(), Environment: x.Environment, Ahead: x.Ahead, Behind: x.Behind, URL: x.URL, OpenedAt: x.OpenedAt, LastAt: x.LastAt.UTC(),
			Pipeline: x.Pipeline, Vulns: d, Attention: b.attention(x, d, now), Runs: b.branchRuns(x)}
		r.Turn = turnOf(&r, b.anyRun)
		if x.Default {
			r.Updates, r.Unreleased = len(b.Updates), b.Pending
			if l := b.LastRelease(); l != nil {
				at := l.At.UTC()
				r.Released, r.ReleasedAt = l.Version, &at
			}
		}
		rows = append(rows, r)
	}
	slices.SortStableFunc(rows, func(a, c DevBranch) int {
		rank := func(r DevBranch) int {
			switch {
			case r.Default:
				return 0
			case r.Lasting:
				return 1
			case r.Origin == "bot":
				return 3
			}
			return 2
		}
		if d := rank(a) - rank(c); d != 0 {
			return d
		}
		return c.LastAt.Compare(a.LastAt)
	})
	return rows, closed, stale
}

// DevelopmentOf compone il pannello Sviluppo.
func (s *Service) DevelopmentOf(ctx context.Context, tx pgx.Tx, actor engine.Actor, fl MatrixFilter) (*Development, error) {
	if !actor.Has(core.PermRead) {
		return nil, engine.ErrForbidden
	}
	fl.Origin = "internal" // il software di terze parti non ha rami nostri
	days, err := BranchStaleDays(ctx, tx)
	if err != nil {
		return nil, err
	}
	board, truncated, err := s.LoadBoard(ctx, tx, actor.MemberID, fl)
	if err != nil {
		return nil, err
	}
	out := &Development{Services: []DevService{}, Days: days, Truncated: truncated, Silent: []MatrixAppRef{}}
	now := s.NowUTC()
	temps, err := s.TemporaryEnvs(ctx, tx, board)
	if err != nil {
		return nil, err
	}
	for _, b := range board {
		rows, closed, stale := b.DevBranches(now, days)
		AddTemporary(b.ID, rows, temps)
		out.Closed, out.Stale = out.Closed+closed, out.Stale+stale
		if len(b.Branches) == 0 {
			out.Silent = append(out.Silent, MatrixAppRef{Ref: sqlval.Deref(b.AppRef), Title: b.Name, Origin: b.Origin})
			continue
		}
		if len(rows) > 0 {
			out.Services = append(out.Services, DevService{ID: b.ID, Name: b.Name, Provider: b.Provider, AppRef: b.AppRef, App: b.App, TeamID: b.TeamID, Team: b.Team, Branches: rows})
		}
	}
	slices.SortStableFunc(out.Silent, func(a, c MatrixAppRef) int {
		return strings.Compare(strings.ToLower(a.Title), strings.ToLower(c.Title))
	})
	return out, nil
}

// UpdatesRow riassume per servizio le versioni più nuove proposte dagli strumenti.
type UpdatesRow struct {
	ServiceID string  `json:"service_id"`
	Service   string  `json:"service"`
	AppRef    *string `json:"application_ref"`
	// Engines: chi propone (renovate, dependabot, other).
	Engines []string `json:"engines"`
	Major   int      `json:"major"`
	Minor   int      `json:"minor"`
	// Open: le proposte con una pull request aperta; Pending quelle che lo strumento apre solo se qualcuno lo chiede.
	Open    int                `json:"open"`
	Pending int                `json:"pending"`
	Items   []DependencyUpdate `json:"items"`
}

// ImageRow è un'immagine che conviene ricostruire: farlo chiude vulnerabilità dei pacchetti di sistema.
type ImageRow struct {
	ServiceID string    `json:"service_id"`
	Service   string    `json:"service"`
	AppRef    *string   `json:"application_ref"`
	Version   string    `json:"version"`
	BuiltAt   time.Time `json:"built_at"`
	Days      int       `json:"days"`
	Closes    int       `json:"closes"`
}

// UpdatesBoard è la seconda vista di Sviluppo.
type UpdatesBoard struct {
	Items  []UpdatesRow `json:"items"`
	Images []ImageRow   `json:"images"`
}

// UpdatesOf compone la vista Aggiornamenti. Un'immagine si segnala solo se ricostruirla chiude qualcosa, non
// per la sola età.
func (s *Service) UpdatesOf(ctx context.Context, tx pgx.Tx, actor engine.Actor, fl MatrixFilter) (*UpdatesBoard, error) {
	if !actor.Has(core.PermRead) {
		return nil, engine.ErrForbidden
	}
	fl.Origin = "internal"
	board, _, err := s.LoadBoard(ctx, tx, actor.MemberID, fl)
	if err != nil {
		return nil, err
	}
	out := &UpdatesBoard{Items: []UpdatesRow{}, Images: []ImageRow{}}
	by := map[string]*BoardService{}
	for _, b := range board {
		by[b.ID] = b
		if len(b.Updates) == 0 {
			continue
		}
		r := updatesRowOf(b)
		out.Items = append(out.Items, r)
	}
	rem, err := s.Remedies(ctx, tx, actor, vulns.VulnFilter{Team: fl.Team, Application: fl.Application, Q: "", Origin: "internal"})
	if err != nil {
		return nil, err
	}
	now := s.NowUTC()
	for _, r := range rem.Items {
		b := by[r.ServiceID]
		if r.Kind != vulns.RemedyImage || b == nil {
			continue
		}
		row := imageRowOf(b, r, now)
		out.Images = append(out.Images, row)
	}
	slices.SortStableFunc(out.Images, func(a, c ImageRow) int { return c.Closes - a.Closes })
	return out, nil
}

// updatesRowOf riepiloga gli aggiornamenti di dipendenze di un servizio per tipo e stato.
func updatesRowOf(b *BoardService) UpdatesRow {
	r := UpdatesRow{ServiceID: b.ID, Service: b.Name, AppRef: b.AppRef, Engines: []string{}, Items: b.Updates}
	for _, u := range b.Updates {
		if !slices.Contains(r.Engines, u.Engine) {
			r.Engines = append(r.Engines, u.Engine)
		}
		if u.UpdateType == "major" {
			r.Major++
		} else {
			r.Minor++
		}
		if u.State == "open" {
			r.Open++
		} else {
			r.Pending++
		}
	}
	return r
}

// imageRowOf descrive l'immagine da ricostruire per un rimedio, con la data di costruzione
// ricavata dai rilasci o, in mancanza, dalle esecuzioni in corso.
func imageRowOf(b *BoardService, r vulns.Remedy, now time.Time) ImageRow {
	row := ImageRow{ServiceID: b.ID, Service: b.Name, AppRef: b.AppRef, Closes: r.Findings}
	_, row.Version = b.Reference()
	for _, v := range b.Releases {
		if strings.EqualFold(v.Version, row.Version) {
			row.BuiltAt = v.At.UTC()
		}
	}
	if row.BuiltAt.IsZero() {
		for _, x := range b.Running {
			if strings.EqualFold(x.Version, row.Version) && (row.BuiltAt.IsZero() || x.Since.Before(row.BuiltAt)) {
				row.BuiltAt = x.Since.UTC()
			}
		}
	}
	if !row.BuiltAt.IsZero() {
		row.Days = DaysSince(now, row.BuiltAt)
	}
	return row
}

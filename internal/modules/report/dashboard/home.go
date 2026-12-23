package dashboard

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"slices"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/report/internal/reportsql"
)

// ---------------------------------------------------------------------------
// Pagina iniziale: una vista per attività, più il riepilogo per chi ne ha più di una.

// Viste della pagina iniziale.
const (
	HomeRequests = "requests"
	HomeProjects = "projects"
	HomeReleases = "releases"
	HomeSecurity = "security"
)

// HomeViews sono le viste della pagina iniziale, nell'ordine di default.
var HomeViews = []string{HomeRequests, HomeProjects, HomeReleases, HomeSecurity}

const (
	homeName = "home"
	maxTiles = 24
	tileHalf = "half"
	tileFull = "full"
)

// tileRE: il nome di un riquadro pronto oppure «chart:» con l'id di un grafico salvato.
var tileRE = regexp.MustCompile(`^([a-z][a-z_]{0,39}|chart:[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12})$`)

// HomeTile è un riquadro della pagina iniziale: quale e quanto è largo (half o full).
type HomeTile struct {
	ID   string `json:"id"`
	Size string `json:"size"`
}

// HomeView è una vista della persona. Tiles è nil finché la vista resta com'è di serie: così riceve
// anche i riquadri che si aggiungono in seguito.
type HomeView struct {
	Key   string     `json:"key"`
	Tiles []HomeTile `json:"tiles"`
}

// Home è la pagina iniziale di una persona: le sue viste in ordine, i riquadri del riepilogo (nil: di
// serie) e le viste che può ancora aggiungere.
type Home struct {
	Overview  []HomeTile `json:"overview"`
	Views     []HomeView `json:"views"`
	Available []string   `json:"available"`
}

// HomeInput è la pagina iniziale scelta dalla persona: una vista che manca è stata tolta.
type HomeInput struct {
	Overview []HomeTile `json:"overview"`
	Views    []HomeView `json:"views"`
}

// homeLayout è ciò che si salva. Added e Hidden sono le differenze rispetto alle viste date dai ruoli:
// un ruolo nuovo porta la sua vista e un ruolo tolto se la riprende, anche dopo una personalizzazione.
type homeLayout struct {
	Order    []string              `json:"order"`
	Added    []string              `json:"added"`
	Hidden   []string              `json:"hidden"`
	Overview []HomeTile            `json:"overview"`
	Tiles    map[string][]HomeTile `json:"tiles"`
}

// HomePage restituisce la pagina iniziale. suggested sono le viste date dai ruoli, allowed quelle che la
// persona può avere con i suoi permessi: una vista non concede mai l'accesso a dei dati.
func (s *Service) HomePage(ctx context.Context, tx pgx.Tx, actor engine.Actor, suggested, allowed []string) (*Home, error) {
	raw, err := reportsql.New(tx).GetDashboardLayout(ctx, reportsql.GetDashboardLayoutParams{OwnerID: actor.MemberID, Name: homeName})
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	var saved homeLayout
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &saved); err != nil {
			return nil, err
		}
	}
	return saved.resolve(suggested, allowed), nil
}

// resolve applica le scelte salvate alle viste date dai ruoli.
func (l homeLayout) resolve(suggested, allowed []string) *Home {
	has := func(k string) bool {
		return slices.Contains(allowed, k) && !slices.Contains(l.Hidden, k) && (slices.Contains(suggested, k) || slices.Contains(l.Added, k))
	}
	h := &Home{Overview: l.Overview, Views: []HomeView{}, Available: []string{}}
	taken := map[string]bool{}
	for _, k := range slices.Concat(l.Order, HomeViews) {
		if has(k) && !taken[k] {
			taken[k] = true
			h.Views = append(h.Views, HomeView{Key: k, Tiles: l.Tiles[k]})
		}
	}
	for _, k := range HomeViews {
		if slices.Contains(allowed, k) && !taken[k] {
			h.Available = append(h.Available, k)
		}
	}
	return h
}

// SaveHomePage salva la pagina iniziale della persona e la restituisce.
func (s *Service) SaveHomePage(ctx context.Context, tx pgx.Tx, actor engine.Actor, in HomeInput, suggested, allowed []string) (*Home, error) {
	if actor.MemberID == "" {
		return nil, engine.ErrForbidden
	}
	l, err := layoutOf(in, suggested, allowed)
	if err != nil {
		return nil, err
	}
	raw, err := json.Marshal(l)
	if err != nil {
		return nil, err
	}
	if err := reportsql.New(tx).SaveDashboardLayout(ctx, reportsql.SaveDashboardLayoutParams{Name: homeName, OwnerID: actor.MemberID, Layout: raw}); err != nil {
		return nil, err
	}
	return l.resolve(suggested, allowed), nil
}

// layoutOf controlla la scelta e ne ricava le differenze rispetto alle viste date dai ruoli.
func layoutOf(in HomeInput, suggested, allowed []string) (homeLayout, error) {
	l := homeLayout{Order: []string{}, Added: []string{}, Hidden: []string{}, Tiles: map[string][]HomeTile{}}
	if err := checkTiles(in.Overview); err != nil {
		return l, err
	}
	l.Overview = in.Overview
	for _, v := range in.Views {
		if !slices.Contains(allowed, v.Key) || slices.Contains(l.Order, v.Key) {
			return l, engine.InvalidValue("views", "vista «%s» non disponibile o ripetuta", v.Key)
		}
		if err := checkTiles(v.Tiles); err != nil {
			return l, err
		}
		l.Order = append(l.Order, v.Key)
		if v.Tiles != nil {
			l.Tiles[v.Key] = v.Tiles
		}
		if !slices.Contains(suggested, v.Key) {
			l.Added = append(l.Added, v.Key)
		}
	}
	for _, k := range suggested {
		if slices.Contains(allowed, k) && !slices.Contains(l.Order, k) {
			l.Hidden = append(l.Hidden, k)
		}
	}
	return l, nil
}

func checkTiles(tiles []HomeTile) error {
	if len(tiles) > maxTiles {
		return engine.InvalidValue("tiles", "troppi riquadri (al massimo %d)", maxTiles)
	}
	seen := map[string]bool{}
	for _, t := range tiles {
		if !tileRE.MatchString(t.ID) || seen[t.ID] || (t.Size != tileHalf && t.Size != tileFull) {
			return engine.InvalidValue("tiles", "riquadro «%s» non valido o ripetuto", t.ID)
		}
		seen[t.ID] = true
	}
	return nil
}

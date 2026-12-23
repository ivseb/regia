package hosting

import (
	"cmp"
	"context"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/deploy"
	"regia/internal/modules/devsecops/devboard"
	"regia/internal/modules/devsecops/internal/hostingsql"
)

// Undescribed è un'installazione da descrivere.
type Undescribed struct {
	ID             string `json:"id"`
	Service        string `json:"service"`
	Environment    string `json:"environment"`
	Production     bool   `json:"production"`
	URL            string `json:"url"`
	ApplicationKey string `json:"application_key"`
	Application    string `json:"application"`
	Exposure       string `json:"exposure"`
	// Odd: ciò che è scritto non torna (private_address, public_address, isolated_called).
	Odd string `json:"odd,omitempty"`
}

// Group mette insieme le installazioni per cui vale la stessa proposta: si conferma una volta per tutte.
type Group struct {
	Network string `json:"network"`
	Hosting string `json:"hosting"`
	// Exposure e Platform sono la proposta, vuoti se non ce n'è; i From dicono da che cosa nasce.
	Exposure     string `json:"exposure"`
	ExposureFrom string `json:"exposure_from"`
	PlatformID   string `json:"platform_id"`
	Platform     string `json:"platform"`
	PlatformFrom string `json:"platform_from"`
	// NoExposure e NoPlatform: che cosa manca.
	NoExposure bool          `json:"no_exposure"`
	NoPlatform bool          `json:"no_platform"`
	Sure       bool          `json:"sure"`
	Items      []Undescribed `json:"items"`
}

// Missing è ciò che resta da scrivere, già raggruppato.
type Missing struct {
	Groups []Group `json:"groups"`
	// Differences è ciò che la pipeline dice e che aspetta una persona.
	Differences []Difference  `json:"differences"`
	Odd         []Undescribed `json:"odd"`
	// NoExposure e NoPlatform contano le installazioni; Total sono tutte quelle guardate.
	NoExposure int  `json:"no_exposure"`
	NoPlatform int  `json:"no_platform"`
	Total      int  `json:"total"`
	CanManage  bool `json:"can_manage"`
}

// ToDescribe raccoglie ciò che nessuno ha ancora scritto e propone come completarlo. Senza everywhere guarda solo la
// produzione: è lì che non saperlo pesa.
func (s *Service) ToDescribe(ctx context.Context, tx pgx.Tx, actor engine.Actor, everywhere bool) (*Missing, error) {
	if !describes(actor) {
		return nil, engine.ErrForbidden
	}
	q := hostingsql.New(tx)
	all, err := q.InstallationsToDescribe(ctx)
	if err != nil {
		return nil, err
	}
	platforms, err := q.Platforms(ctx)
	if err != nil {
		return nil, err
	}
	guards, err := deploy.LoadGuards(ctx, tx)
	if err != nil {
		return nil, err
	}
	out := group(all, platforms, everywhere)
	if out.Differences, err = differences(all, platforms, guards, everywhere); err != nil {
		return nil, err
	}
	out.CanManage = true
	return out, nil
}

func group(all []install, platforms []hostingsql.PlatformsRow, everywhere bool) *Missing {
	names := map[string]string{}
	for _, p := range platforms {
		names[p.ID] = p.Name
	}
	adv := newAdvisor(all, platforms)
	out := &Missing{Groups: []Group{}, Odd: []Undescribed{}}
	byKey := map[string]int{}
	for _, i := range all {
		x := undescribed(i)
		if x.Odd != "" {
			out.Odd = append(out.Odd, x)
		}
		if !everywhere && !i.IsProduction {
			continue
		}
		out.Total++
		noExposure, noPlatform := i.Exposure == "", i.PlatformID == "" && len(platforms) > 0
		if noExposure {
			out.NoExposure++
		}
		if i.PlatformID == "" {
			out.NoPlatform++
		}
		if !noExposure && !noPlatform {
			continue
		}
		h := adv.hint(i)
		g := Group{Network: h.Network, Exposure: h.Exposure, ExposureFrom: h.ExposureFrom, PlatformID: h.Platform, Platform: names[h.Platform], PlatformFrom: h.PlatformFrom,
			NoExposure: noExposure, NoPlatform: noPlatform, Sure: h.Sure}
		// Senza una rete da nominare, ciò che accomuna le installazioni è quello che dice la scheda.
		if g.Network == "" {
			g.Hosting = strings.TrimSpace(i.Hosting)
		}
		key := g.key()
		n, ok := byKey[key]
		if !ok {
			n = len(out.Groups)
			byKey[key] = n
			out.Groups = append(out.Groups, g)
		}
		out.Groups[n].Items = append(out.Groups[n].Items, x)
	}
	slices.SortStableFunc(out.Groups, func(x, y Group) int {
		return cmp.Or(cmp.Compare(y.rank(), x.rank()), cmp.Compare(len(y.Items), len(x.Items)), strings.Compare(x.Network, y.Network))
	})
	return out
}

func undescribed(i install) Undescribed {
	return Undescribed{ID: i.ID, Service: i.Service, Environment: i.Environment, Production: i.IsProduction, URL: i.Url, ApplicationKey: i.ApplicationKey,
		Application: i.Application, Exposure: i.Exposure, Odd: odd(i)}
}

func (g Group) key() string {
	flags := ""
	if g.NoExposure {
		flags = "e"
	}
	if g.NoPlatform {
		flags += "p"
	}
	return strings.Join([]string{g.Network, strings.ToLower(g.Hosting), g.Exposure, g.ExposureFrom, g.PlatformID, g.PlatformFrom, flags}, "|")
}

// rank mette prima ciò che si conferma con un clic, e in fondo ciò a cui manca solo la piattaforma.
func (g Group) rank() int {
	r := 0
	if g.NoExposure {
		r += 4
	}
	if g.Exposure != "" || g.PlatformID != "" {
		r += 2
	}
	if g.Sure {
		r++
	}
	return r
}

// DescribeInput descrive più installazioni insieme. Ciò che è vuoto non cambia, e un'esposizione già scritta resta.
type DescribeInput struct {
	Installations []string `json:"installations"`
	Exposure      string   `json:"exposure"`
	PlatformID    string   `json:"platform_id"`
}

const maxDescribe = 1000

// Describe conferma una proposta, o ciò che la persona ha scelto al suo posto. Restituisce quante ne ha descritte.
func (s *Service) Describe(ctx context.Context, tx pgx.Tx, actor engine.Actor, in DescribeInput) (int, error) {
	if !describes(actor) {
		return 0, engine.ErrForbidden
	}
	if in.Exposure == "" && in.PlatformID == "" {
		return 0, engine.Required("exposure", "scegli da dove si raggiungono o dove girano")
	}
	if len(in.Installations) == 0 || len(in.Installations) > maxDescribe {
		return 0, engine.InvalidValue("installations", "da 1 a %d installazioni per volta", maxDescribe)
	}
	change := devboard.InstallationInput{FillExposure: in.Exposure}
	if in.PlatformID != "" {
		change.PlatformID = &in.PlatformID
	}
	for _, id := range in.Installations {
		if err := s.DescribeInstallation(ctx, tx, actor, id, change); err != nil {
			return 0, err
		}
	}
	return len(in.Installations), s.recompute(ctx, tx)
}

package hosting

import (
	"context"
	"net/url"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/core"
	"regia/internal/modules/devsecops/devboard"
	"regia/internal/modules/devsecops/internal/hostingsql"
)

// SheetRow è una riga del foglio. Row è il suo numero nel file, per dire dove correggere. ID è il codice che Regia mette
// nel foglio da scaricare: un elenco nato altrove non ce l'ha, e si riconosce dall'indirizzo o da applicazione e ambiente.
type SheetRow struct {
	Row         int    `json:"row"`
	ID          string `json:"id"`
	Application string `json:"application"`
	Service     string `json:"service"`
	Environment string `json:"environment"`
	Address     string `json:"address"`
	Exposure    string `json:"exposure"`
	Platform    string `json:"platform"`
}

// SheetList sono le righe del foglio da scaricare, con ciò che Regia sa già.
type SheetList struct {
	Items []SheetRow `json:"items"`
}

// SheetInput è il foglio compilato. Senza Confirm dice che cosa cambierebbe e non scrive niente.
type SheetInput struct {
	Rows    []SheetRow `json:"rows"`
	Confirm bool       `json:"confirm"`
}

// SheetChange è ciò che una riga cambia. Un campo To vuoto resta com'è.
type SheetChange struct {
	Row          int    `json:"row"`
	Application  string `json:"application"`
	Service      string `json:"service"`
	Environment  string `json:"environment"`
	Address      string `json:"address"`
	ExposureFrom string `json:"exposure_from"`
	ExposureTo   string `json:"exposure_to"`
	PlatformFrom string `json:"platform_from"`
	PlatformTo   string `json:"platform_to"`
	AddressTo    string `json:"address_to"`

	id string
}

// SheetProblem è una riga che non si può usare, con il motivo: unknown, ambiguous, repeated, exposure, address, addresses.
type SheetProblem struct {
	Row    int    `json:"row"`
	Code   string `json:"code"`
	Name   string `json:"name"`
	Detail string `json:"detail"`
}

// SheetPlan è l'esito della lettura del foglio.
type SheetPlan struct {
	Changes  []SheetChange  `json:"changes"`
	Problems []SheetProblem `json:"problems"`
	// Same: le righe che dicono ciò che Regia sa già. NewPlatforms: quelle che nascono con questo foglio.
	Same         int      `json:"same"`
	NewPlatforms []string `json:"new_platforms"`
	Saved        bool     `json:"saved"`
}

const maxSheetRows = 5000

// Sheet dà le righe del foglio da compilare: tutte le installazioni che chi guarda può vedere.
func (s *Service) Sheet(ctx context.Context, tx pgx.Tx, actor engine.Actor) (*SheetList, error) {
	if !describes(actor) {
		return nil, engine.ErrForbidden
	}
	all, platforms, err := described(ctx, tx)
	if err != nil {
		return nil, err
	}
	names := platformNames(platforms)
	out := &SheetList{Items: make([]SheetRow, len(all))}
	for i, x := range all {
		out.Items[i] = SheetRow{Row: i + 2, ID: x.ID, Application: x.Application, Service: x.Service, Environment: x.Environment, Address: x.Url, Exposure: x.Exposure,
			Platform: names[x.PlatformID]}
	}
	return out, nil
}

// FillFromSheet legge il foglio compilato: dice che cosa cambia e, con la conferma, lo scrive. Una cella vuota non toglie
// niente, e una riga che non torna non ferma le altre.
func (s *Service) FillFromSheet(ctx context.Context, tx pgx.Tx, actor engine.Actor, in SheetInput) (*SheetPlan, error) {
	if !describes(actor) {
		return nil, engine.ErrForbidden
	}
	if len(in.Rows) == 0 || len(in.Rows) > maxSheetRows {
		return nil, engine.InvalidValue("rows", "da 1 a %d righe per foglio", maxSheetRows)
	}
	all, platforms, err := described(ctx, tx)
	if err != nil {
		return nil, err
	}
	out := planSheet(in.Rows, all, platforms)
	if !in.Confirm || len(out.Changes) == 0 {
		return out, nil
	}
	ids := map[string]string{}
	for _, p := range platforms {
		ids[fold(p.Name)] = p.ID
	}
	for _, name := range out.NewPlatforms {
		if ids[fold(name)], err = s.SavePlatform(ctx, tx, actor, "", PlatformInput{Name: name}); err != nil {
			return nil, err
		}
	}
	for _, c := range out.Changes {
		if err := s.DescribeInstallation(ctx, tx, actor, c.id, c.input(ids)); err != nil {
			return nil, err
		}
	}
	out.Saved = true
	return out, s.recompute(ctx, tx)
}

func (c SheetChange) input(platforms map[string]string) devboard.InstallationInput {
	var in devboard.InstallationInput
	if c.AddressTo != "" {
		in.URL = &c.AddressTo
	}
	switch {
	case c.ExposureTo == "":
	case c.ExposureFrom == "":
		// Fra più indirizzi può mancare solo a qualcuno: si completano quelli.
		in.FillExposure = c.ExposureTo
	default:
		in.Exposure = &c.ExposureTo
	}
	if c.PlatformTo != "" {
		id := platforms[fold(c.PlatformTo)]
		in.PlatformID = &id
	}
	return in
}

func described(ctx context.Context, tx pgx.Tx) ([]install, []hostingsql.PlatformsRow, error) {
	q := hostingsql.New(tx)
	all, err := q.InstallationsToDescribe(ctx)
	if err != nil {
		return nil, nil, err
	}
	platforms, err := q.Platforms(ctx)
	return all, platforms, err
}

func platformNames(platforms []hostingsql.PlatformsRow) map[string]string {
	names := map[string]string{}
	for _, p := range platforms {
		names[p.ID] = p.Name
	}
	return names
}

func fold(s string) string { return strings.ToLower(strings.Join(strings.Fields(s), " ")) }

// addressKey confronta gli indirizzi come li scrivono le persone: senza schema, maiuscole e barra finale.
func addressKey(s string) string {
	s = strings.TrimSpace(s)
	if u, err := url.Parse(s); err == nil && u.Host != "" {
		s = u.Host + u.Path
	}
	return strings.TrimRight(strings.ToLower(s), "/")
}

// known è un'installazione con i nomi già pronti per il confronto: un foglio ha migliaia di righe.
type known struct {
	install
	service, environment, address string
}

// sheetReader confronta le righe con ciò che Regia sa.
type sheetReader struct {
	byID, byAddress, byApplication map[string][]known
	platforms                      map[string]string // nome in minuscolo → nome scritto
	names                          map[string]string // id → nome
	seen                           map[string]bool
	out                            *SheetPlan
}

func newSheetReader(all []install, platforms []hostingsql.PlatformsRow) *sheetReader {
	r := &sheetReader{byID: map[string][]known{}, byAddress: map[string][]known{}, byApplication: map[string][]known{},
		platforms: map[string]string{}, names: platformNames(platforms), seen: map[string]bool{},
		out: &SheetPlan{Changes: []SheetChange{}, Problems: []SheetProblem{}, NewPlatforms: []string{}}}
	for _, p := range platforms {
		r.platforms[fold(p.Name)] = p.Name
	}
	for _, x := range all {
		k := known{install: x, service: fold(x.Service), environment: fold(x.Environment), address: addressKey(x.Url)}
		r.byID[x.ID] = append(r.byID[x.ID], k)
		if k.address != "" {
			r.byAddress[k.address] = append(r.byAddress[k.address], k)
		}
		title, key := fold(x.Application), fold(x.ApplicationKey)
		r.byApplication[title] = append(r.byApplication[title], k)
		if key != title {
			r.byApplication[key] = append(r.byApplication[key], k)
		}
	}
	return r
}

func planSheet(rows []SheetRow, all []install, platforms []hostingsql.PlatformsRow) *SheetPlan {
	r := newSheetReader(all, platforms)
	for _, row := range rows {
		if code, detail := r.read(row); code != "" {
			name := strings.TrimSpace(row.Application)
			if name == "" {
				name = strings.TrimSpace(row.Address)
			}
			r.out.Problems = append(r.out.Problems, SheetProblem{Row: row.Row, Code: code, Name: name, Detail: detail})
		}
	}
	return r.out
}

// read aggiunge ciò che la riga cambia; se la riga non si può usare restituisce il motivo e il valore che non va.
func (r *sheetReader) read(row SheetRow) (code, detail string) {
	exposure := strings.TrimSpace(row.Exposure)
	if exposure != "" && !slices.Contains(devboard.Exposures, exposure) {
		return "exposure", exposure
	}
	found := r.find(row)
	whole := len(found) > 1
	switch {
	case len(found) == 0:
		return "unknown", strings.TrimSpace(row.Environment)
	case whole && strings.TrimSpace(row.Service+row.Address) != "":
		return "ambiguous", strings.TrimSpace(row.Environment)
	}
	found = slices.DeleteFunc(found, func(x known) bool { return r.seen[x.ID] })
	if len(found) == 0 {
		return "repeated", ""
	}
	changed := false
	for _, x := range found {
		c, code, detail := r.change(row, x.install, whole)
		if code != "" {
			return code, detail
		}
		r.seen[x.ID] = true
		if c.ExposureTo+c.PlatformTo+c.AddressTo != "" {
			r.out.Changes, changed = append(r.out.Changes, c), true
		}
	}
	if !changed {
		r.out.Same++
	}
	return "", ""
}

// change dice che cosa la riga cambia di un'installazione. Se la riga parla di tutta l'applicazione (whole) riempie solo
// ciò che manca: chi ha descritto un singolo servizio ne sa di più.
func (r *sheetReader) change(row SheetRow, x install, whole bool) (c SheetChange, code, detail string) {
	exposure, platform := strings.TrimSpace(row.Exposure), core.Clip(row.Platform, 120)
	c = SheetChange{Row: row.Row, Application: x.Application, Service: x.Service, Environment: x.Environment, Address: x.Url, ExposureFrom: x.Exposure,
		PlatformFrom: r.names[x.PlatformID], id: x.ID}
	if exposure != x.Exposure && (!whole || x.Exposure == "") {
		// Con più indirizzi non si sa quale correggere: si fa dalla scheda dell'applicazione.
		if exposure != "" && x.Exposure != "" && x.Addresses > 1 {
			return c, "addresses", ""
		}
		c.ExposureTo = exposure
	}
	if a := strings.TrimSpace(row.Address); a != "" && x.Url == "" {
		clean, err := devboard.CleanURL(a)
		if err != nil {
			return c, "address", a
		}
		c.AddressTo = clean
	}
	if platform != "" && fold(platform) != fold(c.PlatformFrom) && (!whole || c.PlatformFrom == "") {
		c.PlatformTo = r.platform(platform)
	}
	return c, "", ""
}

// platform dà il nome della piattaforma come è già scritto, o la segna fra quelle da creare.
func (r *sheetReader) platform(name string) string {
	if written, ok := r.platforms[fold(name)]; ok {
		return written
	}
	r.platforms[fold(name)] = name
	r.out.NewPlatforms = append(r.out.NewPlatforms, name)
	return name
}

// find cerca le installazioni di cui parla la riga: dal codice, altrimenti dall'indirizzo, altrimenti da applicazione e
// ambiente. Un indirizzo che Regia non conosce non basta a scartare la riga: può essere proprio ciò che manca.
func (r *sheetReader) find(row SheetRow) []known {
	if id := strings.TrimSpace(row.ID); id != "" {
		return slices.Clone(r.byID[id])
	}
	application, environment, service, address := fold(row.Application), fold(row.Environment), fold(row.Service), addressKey(row.Address)
	named := func(x known) bool {
		return (environment == "" || environment == x.environment) && (service == "" || service == x.service)
	}
	if address != "" {
		found := where(r.byAddress[address], func(x known) bool {
			return named(x) && (application == "" || application == fold(x.Application) || application == fold(x.ApplicationKey))
		})
		if len(found) > 0 {
			return found
		}
	}
	if application == "" || environment == "" {
		return nil
	}
	// Un indirizzo diverso da quello che Regia conosce parla di un'altra installazione.
	return where(r.byApplication[application], func(x known) bool { return named(x) && (address == "" || x.address == "") })
}

func where(list []known, ok func(known) bool) []known {
	var out []known
	for _, x := range list {
		if ok(x) {
			out = append(out, x)
		}
	}
	return out
}

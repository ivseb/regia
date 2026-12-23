package deploy

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/contract"
	"regia/internal/modules/devsecops/core"
	"regia/internal/modules/devsecops/declared"
	"regia/internal/modules/devsecops/internal/deploysql"
	"regia/internal/modules/devsecops/vulns"
	"regia/internal/platform/sqlval"
)

// declareAudit è la traccia di ciò che un rilascio ha cambiato di dove gira un'applicazione.
type declareAudit struct {
	Exposure  string             `json:"exposure"`
	Before    string             `json:"exposure_before"`
	Addresses []declared.Address `json:"addresses"`
	Platform  string             `json:"platform,omitempty"`
}

// freshOpening: chi carica i rilasci di mesi fa non sta aprendo niente adesso.
const freshOpening = 7 * 24 * time.Hour

type platformAudit struct {
	Name     string `json:"name"`
	Kind     string `json:"kind"`
	Provider string `json:"provider"`
}

func (r *deployReceipt) checkExposures() error {
	said := []string{r.d.Exposure}
	for _, a := range r.d.Addresses {
		said = append(said, a.Exposure)
	}
	for _, e := range said {
		if e != "" && !slices.Contains(declared.Exposures, e) {
			return engine.InvalidValue("exposure", "esposizione non ammessa (internet, restricted, internal, isolated)")
		}
	}
	return nil
}

// said è ciò che il rilascio dice di dove gira, ripulito: un indirizzo scritto male non si usa.
func said(d contract.Deployment) declared.Declaration {
	out := declared.Declaration{Platform: core.Clip(d.Platform, 120)}
	list := d.Addresses
	if len(list) == 0 {
		list = []contract.Address{{URL: d.URL}}
	}
	for _, a := range list {
		exposure := a.Exposure
		if exposure == "" {
			exposure = d.Exposure
		}
		x := declared.Address{URL: vulns.CleanURL(a.URL), Exposure: exposure}
		known := slices.ContainsFunc(out.Addresses, func(y declared.Address) bool { return declared.AddressKey(y.URL) == declared.AddressKey(x.URL) })
		if (x.URL == "" && (len(list) > 1 || exposure == "")) || known || len(out.Addresses) == declared.MaxAddresses {
			continue
		}
		out.Addresses = append(out.Addresses, x)
	}
	return out
}

// declare aggiorna dove gira l'installazione e da dove si raggiunge con ciò che dice il rilascio. Quello che deve
// confermare una persona resta da parte, in declared: lo mostra «Da completare».
func (r *deployReceipt) declare(ctx context.Context) error {
	next := said(r.d)
	if next.Platform == "" && len(next.Addresses) == 0 {
		return nil
	}
	q := deploysql.New(r.tx)
	row, err := q.InstallationDeclared(ctx, deploysql.InstallationDeclaredParams{ServiceID: r.ref.ID, EnvironmentID: r.envID})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	// Un rilascio vecchio che arriva in ritardo non cancella ciò che ha detto uno più recente. Un orologio avanti non
	// deve far ignorare i prossimi.
	at := r.at
	if now := r.s.NowUTC(); at.After(now) {
		at = now
	}
	if row.DeclaredAt.Valid && at.Before(row.DeclaredAt.Time) {
		return nil
	}
	var before declared.Declaration
	var cur []declared.Address
	if err := errors.Join(decode(row.Declared, &before), decode(row.Addresses, &cur)); err != nil {
		return err
	}
	all, news := before.Update(next)
	now, _ := declared.Reconcile(cur, all.Addresses)
	platform, platformSaid, err := r.moveTo(ctx, all.Platform, row)
	if err != nil {
		return err
	}
	p := deploysql.InstallationDeclareParams{ID: row.ID, Exposure: declared.Openest(now), PlatformID: sqlval.OptionalString(platform), PlatformSaid: platformSaid,
		At: &at, Kept: row.DeclaredKept && !news}
	if declared.Opens(cur, before, all, row.First) && r.s.NowUTC().Sub(at) < freshOpening {
		p.OpenedAt = &at
	}
	if len(now) > 0 {
		p.Url = now[0].URL
	} else {
		now = []declared.Address{}
	}
	if p.Addresses, err = json.Marshal(now); err != nil {
		return err
	}
	if p.Declared, err = json.Marshal(all); err != nil {
		return err
	}
	if err := q.InstallationDeclare(ctx, p); err != nil {
		return err
	}
	if slices.Equal(now, cur) && platform == row.PlatformID {
		return nil
	}
	return core.AuditDeployPayload(ctx, r.tx, r.actor, "devsecops.installation.declare", "installation", row.ID,
		declareAudit{Exposure: p.Exposure, Before: row.Exposure, Addresses: now, Platform: all.Platform})
}

func decode(raw []byte, into any) error {
	if len(raw) == 0 {
		return nil
	}
	return json.Unmarshal(raw, into)
}

// moveTo dice su quale piattaforma risulta l'installazione dopo il rilascio, e chi l'ha detto. Se il passaggio va
// confermato resta dov'è.
func (r *deployReceipt) moveTo(ctx context.Context, name string, row deploysql.InstallationDeclaredRow) (id, by string, err error) {
	if name == "" {
		return row.PlatformID, row.PlatformSaid, nil
	}
	q := deploysql.New(r.tx)
	known, err := q.PlatformByName(ctx, declared.Fold(name))
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return "", "", err
	}
	if known.ID != "" && known.ID == row.PlatformID {
		return row.PlatformID, row.PlatformSaid, nil
	}
	guards, err := LoadGuards(ctx, r.tx)
	if err != nil {
		return "", "", err
	}
	if !guards.Move(row.PlatformID, known.ID, row.PlatformSaid != declared.Pipeline) {
		return row.PlatformID, row.PlatformSaid, nil
	}
	if known.ID == "" {
		if known.ID, err = AddPlatform(ctx, r.tx, r.actor, name); err != nil {
			return "", "", err
		}
	}
	return known.ID, declared.Pipeline, nil
}

// LoadGuards legge quali protezioni bloccano davanti a ogni piattaforma.
func LoadGuards(ctx context.Context, tx pgx.Tx) (declared.Guards, error) {
	rows, err := deploysql.New(tx).PlatformGuards(ctx)
	if err != nil {
		return nil, err
	}
	out := declared.Guards{}
	for _, r := range rows {
		out[r.PlatformID] = append(out[r.PlatformID], r.ProtectionID)
	}
	return out, nil
}

// AddPlatform aggiunge una piattaforma nominata da una pipeline. Di che tipo è si intuisce dal nome; il resto lo
// completa una persona.
func AddPlatform(ctx context.Context, tx pgx.Tx, actor engine.Actor, name string) (string, error) {
	// Due rilasci insieme sulla stessa piattaforma nuova ne farebbero nascere due.
	if err := core.Lock(ctx, tx, "dso/platform/"+declared.Fold(name)); err != nil {
		return "", err
	}
	q := deploysql.New(tx)
	known, err := q.PlatformByName(ctx, declared.Fold(name))
	if !errors.Is(err, pgx.ErrNoRows) {
		return known.ID, err
	}
	kind, provider := declared.Kind(name)
	id, err := q.PlatformFromPipeline(ctx, deploysql.PlatformFromPipelineParams{Name: name, Kind: kind, Provider: provider})
	if err != nil {
		return "", err
	}
	return id, core.AuditDeployPayload(ctx, tx, actor, "devsecops.platform.create", "platform", id, platformAudit{Name: name, Kind: kind, Provider: provider})
}

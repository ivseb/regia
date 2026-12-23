package devboard

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/core"
	"regia/internal/modules/devsecops/internal/devboardsql"
	"regia/internal/modules/devsecops/vulns"
	"regia/internal/platform/sqlval"
)

// Address è un indirizzo a cui risponde un'installazione, e da dove lo si raggiunge. L'indirizzo può mancare: si può
// sapere che è solo interna senza sapere come si chiama.
type Address struct {
	URL      string `json:"url"`
	Exposure string `json:"exposure"`
	Note     string `json:"note"`
}

// Exposures sono i gradini, dal più aperto al più chiuso; vuoto è «non lo sappiamo».
var Exposures = []string{"internet", "restricted", "internal", "isolated"}

const maxAddresses = 20

func checkExposure(e string) error {
	if e != "" && !slices.Contains(Exposures, e) {
		return engine.InvalidValue("exposure", "esposizione non ammessa (internet, restricted, internal, isolated o vuota)")
	}
	return nil
}

// CleanURL controlla un indirizzo scritto da una persona e lo rende pronto da salvare; vuoto resta vuoto.
func CleanURL(u string) (string, error) {
	if u = strings.TrimSpace(u); u != "" && vulns.CleanURL(u) == "" {
		return "", engine.InvalidValue("url", "l'indirizzo deve cominciare con http:// o https://")
	}
	return u, nil
}

func (in *InstallationInput) describes() bool {
	return in.URL != nil || in.Exposure != nil || in.Addresses != nil || in.PlatformID != nil || in.Note != nil || in.FillExposure != ""
}

func (in *InstallationInput) check() error {
	if in.URL != nil {
		u, err := CleanURL(*in.URL)
		if err != nil {
			return err
		}
		in.URL = &u
	}
	if in.Exposure != nil {
		if err := checkExposure(*in.Exposure); err != nil {
			return err
		}
	}
	if in.Note != nil {
		n := core.Clip(*in.Note, 2000)
		in.Note = &n
	}
	if in.Addresses == nil {
		return checkExposure(in.FillExposure)
	}
	if len(*in.Addresses) > maxAddresses {
		return engine.InvalidValue("addresses", "al massimo %d indirizzi per installazione", maxAddresses)
	}
	list := make([]Address, 0, len(*in.Addresses))
	for _, a := range *in.Addresses {
		u, err := CleanURL(a.URL)
		if err != nil {
			return err
		}
		if err := checkExposure(a.Exposure); err != nil {
			return err
		}
		if a = (Address{URL: u, Exposure: a.Exposure, Note: core.Clip(a.Note, 200)}); a != (Address{}) {
			list = append(list, a)
		}
	}
	in.Addresses = &list
	return nil
}

// merge applica le modifiche agli indirizzi di prima; changed falso: restano com'erano.
func (in *InstallationInput) merge(cur []Address) (list []Address, changed bool) {
	switch {
	case in.Addresses != nil:
		return *in.Addresses, true
	case in.URL == nil && in.Exposure == nil && in.FillExposure == "":
		return cur, false
	}
	if list = slices.Clone(cur); len(list) == 0 {
		list = []Address{{}}
	}
	if in.URL != nil {
		list[0].URL = *in.URL
	}
	if in.Exposure != nil {
		list[0].Exposure = *in.Exposure
	}
	for i := range list {
		if in.FillExposure != "" && list[i].Exposure == "" {
			list[i].Exposure = in.FillExposure
		}
	}
	if list[0] == (Address{}) {
		list = list[1:]
	}
	return list, true
}

// openest è il gradino dell'installazione: quello dell'indirizzo più aperto. Se di uno non si sa, e nessuno è su
// Internet, non si sa nemmeno dell'installazione.
func openest(list []Address) string {
	best := ""
	for _, e := range slices.Backward(Exposures) {
		if slices.ContainsFunc(list, func(a Address) bool { return a.Exposure == e }) {
			best = e
		}
	}
	if best != Exposures[0] && slices.ContainsFunc(list, func(a Address) bool { return a.Exposure == "" }) {
		return ""
	}
	return best
}

// describe scrive indirizzi, piattaforma e nota di un'installazione, e lo registra.
func describe(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, before []byte, in InstallationInput) error {
	if !in.describes() {
		return nil
	}
	q := devboardsql.New(tx)
	p := devboardsql.InstallationDetailsUpdateParams{ID: id, Note: in.Note, SetPlatform: in.PlatformID != nil}
	if in.PlatformID != nil && *in.PlatformID != "" {
		known, err := q.InstallationPlatformKnown(ctx, *in.PlatformID)
		if err != nil {
			return err
		}
		if !known {
			return engine.NotFound("platform_id", "platform", "piattaforma inesistente")
		}
		p.PlatformID = sqlval.OptionalString(*in.PlatformID)
	}
	var cur []Address
	if err := json.Unmarshal(before, &cur); err != nil {
		return err
	}
	list, changed := in.merge(cur)
	if changed {
		raw, err := json.Marshal(list)
		if err != nil {
			return err
		}
		p.Addresses, p.Exposure = raw, openest(list)
		if len(list) > 0 {
			p.Url = list[0].URL
		}
	}
	if err := q.InstallationDetailsUpdate(ctx, p); err != nil {
		return err
	}
	payload := map[string]any{"note": in.Note, "platform": in.PlatformID}
	if changed {
		payload["addresses"], payload["exposure"] = list, p.Exposure
	}
	return core.AuditEvent(ctx, tx, actor, "devsecops.installation.update", "installation", id, payload)
}

// DescribeInstallation cambia la descrizione di un'installazione senza ricalcolare le scadenze: chi ne descrive molte
// insieme le ricalcola una volta sola alla fine. I permessi li controlla chi la chiama.
func (s *Service) DescribeInstallation(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, in InstallationInput) error {
	if err := in.check(); err != nil {
		return err
	}
	lock, err := devboardsql.New(tx).InstallationLock(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return engine.ErrNotFound
	}
	if err != nil {
		return err
	}
	if err := core.ServiceReadable(ctx, tx, lock.ServiceID); err != nil {
		return err
	}
	return describe(ctx, tx, actor, id, lock.Addresses, in)
}

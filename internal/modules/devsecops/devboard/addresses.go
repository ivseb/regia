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
	"regia/internal/modules/devsecops/declared"
	"regia/internal/modules/devsecops/internal/devboardsql"
	"regia/internal/modules/devsecops/vulns"
	"regia/internal/platform/sqlval"
)

// Address è un indirizzo a cui risponde un'installazione, con chi lo raggiunge e chi l'ha detto.
type Address = declared.Address

func checkExposure(e string) error {
	if e != "" && !slices.Contains(declared.Exposures, e) {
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
	if len(*in.Addresses) > declared.MaxAddresses {
		return engine.InvalidValue("addresses", "al massimo %d indirizzi per installazione", declared.MaxAddresses)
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
		// Chi ha detto ogni dato non lo decide chi scrive: si ricava dal confronto con quello che c'era.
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

// keepSaid rimette accanto a ciò che la persona non ha toccato chi l'aveva detto: quello che resta uguale continua ad
// aggiornarsi dalla pipeline, quello che è cambiato è suo.
func keepSaid(before, after []Address) {
	for i := range after {
		after[i].From, after[i].Said = "", ""
		for _, b := range before {
			if b.URL != after[i].URL {
				continue
			}
			after[i].From = b.From
			if b.Exposure == after[i].Exposure {
				after[i].Said = b.Said
			}
			break
		}
	}
}

// moved: è cambiato un indirizzo o chi lo raggiunge. Una nota non è una scelta.
func moved(before, after []Address) bool {
	return !slices.EqualFunc(before, after, func(a, b Address) bool { return a.URL == b.URL && a.Exposure == b.Exposure })
}

// describe scrive indirizzi, piattaforma e nota di un'installazione, e lo registra.
func describe(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, before devboardsql.InstallationLockRow, in InstallationInput) error {
	if !in.describes() {
		return nil
	}
	q := devboardsql.New(tx)
	p := devboardsql.InstallationDetailsUpdateParams{ID: id, Note: in.Note}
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
	p.SetPlatform = in.PlatformID != nil && *in.PlatformID != before.PlatformID
	var cur []Address
	if err := json.Unmarshal(before.Addresses, &cur); err != nil {
		return err
	}
	list, changed := in.merge(cur)
	if changed {
		keepSaid(cur, list)
		raw, err := json.Marshal(list)
		if err != nil {
			return err
		}
		p.Addresses, p.Exposure = raw, declared.Openest(list)
		if len(list) > 0 {
			p.Url = list[0].URL
		}
	}
	// Chi cambia qualcosa a mano ha davanti ciò che dice la pipeline: finché quella non dice altro, non glielo si richiede.
	// Riempire un vuoto non è una scelta su ciò che non torna.
	p.Kept = p.SetPlatform || (changed && in.FillExposure == "" && moved(cur, list))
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
	return describe(ctx, tx, actor, id, lock, in)
}

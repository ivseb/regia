package deploy

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/deadlines"
	"regia/internal/modules/devsecops/core"
	"regia/internal/modules/devsecops/internal/deploysql"
	"regia/internal/modules/devsecops/vulns"
)

// Fatti per le condizioni dei processi (es. "production_critical_cves: 0" in un gate, o una
// regola che apre un rischio se "runtime_out_of_support: sì").

// AppFacts calcola i fatti dell'applicazione (DORA, tappe di rimedio in ritardo, runtime fuori
// supporto, ratifiche negate) che le condizioni dei processi leggono. Solo lettura.
func (s *Service) AppFacts(ctx context.Context, tx pgx.Tx, el *engine.Element, f engine.Facts) error {
	// Metriche DORA dell'applicazione (dora_store.go).
	if err := s.DoraFacts(ctx, tx, el.ID, f); err != nil {
		return err
	}
	// Tappe dei piani di rimedio in vigore scadute e non fatte (vulnplan.go).
	late, err := deploysql.New(tx).LateRemediationSteps(ctx, deploysql.LateRemediationStepsParams{ApplicationID: el.ID, Today: s.Today()})
	if err != nil {
		return err
	}
	f.Set("late_steps", int(late))
	denied, err := deadlines.RatificationDenied(ctx, tx, el.ID)
	if err != nil {
		return err
	}
	f.Set("ratification_denied", denied)
	pipeline, err := deploysql.New(tx).ApplicationPipelineServices(ctx, &el.ID)
	if err != nil {
		return err
	}
	var ids []string
	off := 0
	for _, sv := range pipeline {
		ids = append(ids, sv.ID)
		if !sv.OnPipeline {
			off++
		}
	}
	f.Set("services", len(ids))
	f.Set("services_outside_pipeline", off)
	if len(ids) == 0 {
		return nil
	}
	return s.productionFacts(ctx, tx, ids, f)
}

// productionFacts calcola i fatti sulla produzione dei servizi dell'applicazione: CVE aperte,
// giorni dall'ultimo rilascio e runtime fuori supporto.
func (s *Service) productionFacts(ctx context.Context, tx pgx.Tx, ids []string, f engine.Facts) error {
	now := s.NowUTC()
	states, err := vulns.StatesAt(ctx, tx, ids, now.Add(time.Minute), true)
	if err != nil {
		return err
	}
	crit, high := 0, 0
	var last *time.Time
	var verSvc, verVer []string
	for sid, st := range states {
		if st.CVE != nil {
			crit += st.CVE.Critical
			high += st.CVE.High
		}
		if st.LastProdRelease != nil && (last == nil || st.LastProdRelease.After(*last)) {
			last = st.LastProdRelease
		}
		if st.ProdVersion != "" {
			verSvc, verVer = append(verSvc, sid), append(verVer, st.ProdVersion)
		}
	}
	f.Set("production_critical_cves", crit)
	f.Set("production_high_cves", high)
	if last != nil {
		f.Set("last_release_days", int(now.Sub(*last).Hours()/24))
	}
	settings, err := core.LoadSettings(ctx, tx)
	if err != nil {
		return err
	}
	rts, err := vulns.Runtimes(ctx, tx, verSvc, verVer, settings, now)
	if err != nil {
		return err
	}
	if len(rts) > 0 {
		unsupported := false
		for _, list := range rts {
			for _, r := range list {
				unsupported = unsupported || r.Unsupported
			}
		}
		f.Set("runtime_out_of_support", unsupported)
	}
	return nil
}

// RequestFacts calcola i fatti di rilascio di una richiesta: quanti rilasci e quanti in
// produzione, l'ultimo, i change e i servizi rilasciati. Solo lettura.
func (s *Service) RequestFacts(ctx context.Context, tx pgx.Tx, el *engine.Element, f engine.Facts) error {
	rel, err := deploysql.New(tx).RequestReleaseFacts(ctx, &el.ID)
	if err != nil {
		return err
	}
	f.Set("releases", int(rel.Total))
	f.Set("production_releases", int(rel.Production))
	f.Set("released", rel.Production > 0)
	f.Set("last_release", rel.LastRelease)
	f.Set("change", ToAny(rel.Changes)...)
	f.Set("released_services", ToAny(rel.Services)...)
	return nil
}

// ToAny converte un elenco di stringhe nel formato variadico che accettano i fatti.
func ToAny(ss []string) []any {
	out := make([]any, len(ss))
	for i, s := range ss {
		out[i] = s
	}
	return out
}

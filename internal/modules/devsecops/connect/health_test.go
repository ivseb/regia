package connect

import (
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"regia/internal/modules/devsecops/internal/connectsql"
)

var now = time.Date(2026, 12, 23, 9, 0, 0, 0, time.UTC)

func ago(days int) pgtype.Timestamptz {
	return pgtype.Timestamptz{Time: now.AddDate(0, 0, -days), Valid: true}
}

func TestSilence(t *testing.T) {
	for _, c := range []struct{ days, gap, want int }{
		{0, 0, 180}, {2, 1, 180}, {200, 1, 14}, {40, 7, 14}, {12, 30, 60}, {3, 180, 360}, {3, 300, 365},
	} {
		if got := silence(c.days, c.gap); got != c.want {
			t.Errorf("silence(%d, %d) = %d, atteso %d", c.days, c.gap, got, c.want)
		}
	}
}

func TestJudge(t *testing.T) {
	daily := connectsql.ArrivalsRow{Name: "api", ScanAt: ago(1), DeployAt: ago(1), AnyDays: 200, AnyGap: 1, ScanDays: 200, ScanGap: 1, Installed: true, Located: true}
	for name, c := range map[string]struct {
		change      func(*connectsql.ArrivalsRow)
		state, code string
	}{
		"tutto":                  {func(*connectsql.ArrivalsRow) {}, StateAll, ""},
		"ferie":                  {func(r *connectsql.ArrivalsRow) { r.ScanAt, r.DeployAt = ago(13), ago(13) }, StateAll, ""},
		"fermo":                  {func(r *connectsql.ArrivalsRow) { r.ScanAt, r.DeployAt = ago(20), ago(16) }, StateStopped, "stopped"},
		"raro ma regolare":       {func(r *connectsql.ArrivalsRow) { r.ScanAt, r.DeployAt, r.AnyGap, r.ScanGap = ago(80), ago(80), 90, 90 }, StateAll, ""},
		"scansioni ferme":        {func(r *connectsql.ArrivalsRow) { r.ScanAt = ago(40) }, StatePart, "scans_stopped"},
		"mai una scansione":      {func(r *connectsql.ArrivalsRow) { r.ScanAt = pgtype.Timestamptz{} }, StatePart, "scans_never"},
		"mai un rilascio":        {func(r *connectsql.ArrivalsRow) { r.DeployAt, r.Installed = pgtype.Timestamptz{}, false }, StatePart, "deploys_never"},
		"rilascio detto altrove": {func(r *connectsql.ArrivalsRow) { r.DeployAt = pgtype.Timestamptz{} }, StateAll, ""},
		"non si sa dove gira":    {func(r *connectsql.ArrivalsRow) { r.Located = false }, StatePart, "where_unknown"},
		"mai in produzione":      {func(r *connectsql.ArrivalsRow) { r.Installed = false }, StatePart, "where_unknown"},
		"niente di niente":       {func(r *connectsql.ArrivalsRow) { *r = connectsql.ArrivalsRow{Name: "api"} }, StateNever, "never"},
		"appena cominciato":      {func(r *connectsql.ArrivalsRow) { r.AnyDays, r.ScanDays, r.ScanAt, r.DeployAt = 1, 1, ago(30), ago(30) }, StateAll, ""},
		"solo commit, poi niente": {func(r *connectsql.ArrivalsRow) {
			at := ago(200).Time
			*r = connectsql.ArrivalsRow{Name: "api", LastSeenAt: &at}
		}, StateStopped, "stopped"},
	} {
		r := daily
		c.change(&r)
		got := judge(r, now)
		code := ""
		if len(got.Why) > 0 {
			code = got.Why[0].Code
		}
		if got.State != c.state || code != c.code {
			t.Errorf("%s: %s %q, atteso %s %q", name, got.State, code, c.state, c.code)
		}
	}
}

func TestOverall(t *testing.T) {
	at := now
	sends, stopped, never := ServiceHealth{State: StateAll, LastAt: &at}, ServiceHealth{State: StateStopped, LastAt: &at}, ServiceHealth{State: StateNever}
	for _, c := range []struct {
		origin   string
		services []ServiceHealth
		want     string
	}{
		{"internal", nil, StateNever},
		{"third_party", nil, StateSupplier},
		{"third_party", []ServiceHealth{stopped}, StateStopped},
		{"internal", []ServiceHealth{never}, StateNever},
		{"internal", []ServiceHealth{sends, never}, StatePart},
		{"internal", []ServiceHealth{sends, stopped, never}, StateStopped},
		{"internal", []ServiceHealth{sends}, StateAll},
	} {
		if got := overall(c.origin, c.services); got != c.want {
			t.Errorf("%s %v: %s, atteso %s", c.origin, c.services, got, c.want)
		}
	}
}

func TestSummary(t *testing.T) {
	app := func(state string, services int) ApplicationHealth {
		return ApplicationHealth{State: state, Services: make([]ServiceHealth, services)}
	}
	var got Summary
	for _, a := range []ApplicationHealth{app(StateAll, 1), app(StatePart, 2), app(StateStopped, 1), app(StateNever, 1), app(StateNever, 0), app(StateSupplier, 0)} {
		got.add(a)
	}
	if want := (Summary{Applications: 5, Receiving: 1, Part: 1, Stopped: 1, Never: 2, Silent: 1}); got != want {
		t.Errorf("%+v, atteso %+v", got, want)
	}
}

func TestNewlyStopped(t *testing.T) {
	last := now.AddDate(0, 0, -16)
	before := last.AddDate(0, 0, -30)
	svc := func(told *time.Time, late time.Duration) ServiceHealth {
		return ServiceHealth{ID: "s", State: StateStopped, LastAt: &last, told: told, late: late}
	}
	for name, c := range map[string]struct {
		s          ServiceHealth
		mark, tell bool
	}{
		"appena fermo":             {svc(nil, 48*time.Hour), true, true},
		"già detto":                {svc(&last, 48*time.Hour), false, false},
		"ripreso e fermo ancora":   {svc(&before, 48*time.Hour), true, true},
		"fermo da molto, si segna": {svc(nil, 90*24*time.Hour), true, false},
	} {
		a := ApplicationHealth{Services: []ServiceHealth{c.s}}
		ids, since := a.newlyStopped()
		if (len(ids) == 1) != c.mark || (since != nil) != c.tell {
			t.Errorf("%s: %v %v", name, ids, since)
		}
	}
}

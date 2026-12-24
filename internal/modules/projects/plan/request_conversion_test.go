package plan

import (
	"errors"
	"testing"

	"regia/internal/engine"
	"regia/internal/modules/projects/internal/changesql"
)

func TestReusableProject(t *testing.T) {
	const key = "fe731f24-876a-486f-a2ec-b44c02eaaf3f"
	first := changesql.RequestProjectsRow{ProjectID: "first", CarriesRequestScope: true}
	cancelled := changesql.RequestProjectsRow{ProjectID: "first", CarriesRequestScope: true, Cancelled: true}
	extra := changesql.RequestProjectsRow{ProjectID: "extra", CreationKey: key}
	discarded := changesql.RequestProjectsRow{ProjectID: "extra", CreationKey: key, Cancelled: true}
	type rows = []changesql.RequestProjectsRow
	for name, c := range map[string]struct {
		links       rows
		target, key string
		want        string
		conflict    bool
	}{
		"no project yet":                                 {},
		"plain creation returns the live one":            {links: rows{first, extra}, want: "first"},
		"plain creation after a cancelled one":           {links: rows{cancelled}},
		"plain creation finds the additional one":        {links: rows{cancelled, extra}, want: "extra"},
		"linking stops at the scope holder":              {links: rows{first, extra}, target: "other", want: "first"},
		"linking ignores additional projects":            {links: rows{extra}, target: "other"},
		"linking after the scope holder is cancelled":    {links: rows{cancelled, extra}, target: "other"},
		"additional one is new":                          {links: rows{first}, key: key},
		"a repeated attempt finds its project":           {links: rows{first, extra}, key: key, want: "extra"},
		"a repeated attempt finds it even if cancelled":  {links: rows{first, discarded}, key: key, want: "extra"},
		"additional without any project":                 {key: key, conflict: true},
		"additional when the only project was cancelled": {links: rows{cancelled}, key: key, conflict: true},
	} {
		got, err := reusableProject(c.links, c.target, c.key)
		if got != c.want || errors.Is(err, engine.ErrConflict) != c.conflict {
			t.Errorf("%s: %q %v", name, got, err)
		}
	}
}

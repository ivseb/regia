package hosting

import (
	"slices"
	"testing"
)

func TestRetestRecipients(t *testing.T) {
	security := []string{"anna", "bruno"}
	cases := []struct {
		name     string
		people   []string
		verified string
		ended    bool
		want     []string
	}{
		{"soon: who tested it", security, "anna", false, []string{"anna"}},
		{"soon: the tester left security", security, "carla", false, security},
		{"ended: everyone in security", security, "anna", true, security},
		{"nobody in security: who tested it", nil, "carla", true, []string{"carla"}},
	}
	for _, c := range cases {
		if got := retestRecipients(c.people, c.verified, c.ended); !slices.Equal(got, c.want) {
			t.Errorf("%s: %v, atteso %v", c.name, got, c.want)
		}
	}
}

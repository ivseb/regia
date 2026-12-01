package api

import (
	"slices"
	"testing"
)

func TestProfilesOf(t *testing.T) {
	cases := []struct {
		name              string
		memberType        string
		roles, obj, teams []string
		want              []string
	}{
		{"solo editor: nessun profilo", "standard", []string{"editor"}, nil, nil, []string{}},
		{"demand manager dal gruppo e richiedente", "standard", []string{"editor"}, []string{"demand_manager", "requester"}, nil, []string{profDemand, profRequester}},
		{"sponsor decide", "standard", []string{"viewer"}, []string{"sponsor"}, nil, []string{profDecider}},
		{"PMO e portafoglio", "standard", []string{"portfolio_manager"}, []string{"pmo"}, nil, []string{profPM}},
		{"membro di un team", "standard", []string{"editor"}, nil, []string{"Web"}, []string{profTeam}},
		{"referente del team sull'impatto", "standard", nil, []string{"team_lead"}, nil, []string{profTeam}},
		{"finanza", "standard", []string{"editor", "finance"}, nil, nil, []string{profFinance}},
		{"l'analista tecnico non fa il team", "standard", nil, []string{"demand_manager", "technical_analyst"}, nil, []string{profDemand}},
		{"valutatore della sicurezza", "standard", []string{"assessor"}, nil, nil, []string{profAssurance}},
		{"richiedente del portale", "requester", []string{"requester"}, nil, nil, []string{profRequester}},
		{"amministratore prima di tutto", "standard", []string{"tenant_admin", "compliance_officer"}, nil, []string{"Web"}, []string{profAdmin, profTeam, profAssurance}},
	}
	for _, c := range cases {
		got := profilesOf(c.memberType, c.roles, c.obj, c.teams)
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: %v, atteso %v", c.name, got, c.want)
		}
	}
}

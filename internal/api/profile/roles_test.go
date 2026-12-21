package profile

import (
	"slices"
	"testing"
)

func TestProfilesOf(t *testing.T) {
	cases := []struct {
		name              string
		memberType        string
		roles, obj, teams []string
		inBody            bool
		want              []string
	}{
		{"solo editor: nessun profilo", "standard", []string{"editor"}, nil, nil, false, []string{}},
		{"demand manager dal gruppo e richiedente", "standard", []string{"editor"}, []string{"demand_manager", "requester"}, nil, false, []string{profDemand, profRequester}},
		{"sponsor decide", "standard", []string{"viewer"}, []string{"sponsor"}, nil, false, []string{profDecider}},
		{"PMO e portafoglio, segretario del comitato", "standard", []string{"portfolio_manager"}, []string{"pmo"}, nil, true, []string{profPM, profCommittee}},
		{"membro di un team", "standard", []string{"editor"}, nil, []string{"Web"}, false, []string{profTeam}},
		{"referente del team sull'impatto", "standard", nil, []string{"team_lead"}, nil, false, []string{profTeam}},
		{"finanza", "standard", []string{"editor", "finance"}, nil, nil, false, []string{profFinance}},
		{"l'analista tecnico non fa il team", "standard", nil, []string{"demand_manager", "technical_analyst"}, nil, false, []string{profDemand}},
		{"valutatore della sicurezza", "standard", []string{"assessor", "security_ops"}, nil, nil, false, []string{profSecurity, profAssurance}},
		{"richiedente del portale", "requester", []string{"requester"}, nil, nil, false, []string{profRequester}},
		{"amministratore prima di tutto", "standard", []string{"tenant_admin", "compliance_officer"}, nil, []string{"Web"}, false, []string{profAdmin, profTeam, profCompliance}},
		{"risk manager, non valutatore", "standard", []string{"risk_manager"}, []string{"risk_committee"}, nil, false, []string{profRisk}},
		{"titolare di un rischio", "standard", []string{"editor"}, []string{"risk_owner"}, nil, false, []string{profRisk}},
		{"DPO che compila le valutazioni privacy", "standard", []string{"assessor", "dpo"}, nil, nil, false, []string{profDPO, profAssurance}},
		{"auditor", "auditor", []string{"auditor"}, nil, nil, false, []string{profAuditor}},
		{"architetto", "standard", []string{"architect"}, nil, nil, false, []string{profArchitect}},
		{"tester", "standard", []string{"tester"}, nil, nil, false, []string{profTester}},
		{"continuità", "standard", []string{"continuity_manager"}, nil, nil, false, []string{profContinuity}},
		{"release manager", "standard", []string{"release_manager"}, nil, nil, false, []string{profRelease}},
		{"incidenti", "standard", []string{"incident_manager"}, nil, nil, false, []string{profIncident}},
		{"revisore di documenti", "standard", []string{"editor"}, []string{"doc_reviewer"}, nil, false, []string{profKnowledge}},
	}
	for _, c := range cases {
		got := ProfilesOf(c.memberType, c.roles, c.obj, c.teams, c.inBody)
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: %v, atteso %v", c.name, got, c.want)
		}
	}
}

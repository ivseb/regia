package core

import "testing"

func TestRenamePhasesInConditions(t *testing.T) {
	phases := map[string]string{"approvazione": "Decisione", "in esecuzione": "Lavori, in corso"}
	for in, want := range map[string]string{
		`state: Approvazione driver: normativo`:         `state: "Decisione" driver: normativo`,
		`driver: Approvazione`:                          `driver: Approvazione`,
		`-stato: "In esecuzione", Sospesa oppure x: sì`: `-stato: "Lavori, in corso", Sospesa oppure x: sì`,
		`mandatory: sì`:                                 `mandatory: sì`,
	} {
		if got := RenamePhases(in, phases); got != want {
			t.Errorf("%s\n ottenuto %s\n atteso   %s", in, got, want)
		}
	}
}

package plan

import (
	"testing"

	"regia/internal/modules/planning"
	"regia/internal/modules/projects/core"
)

func TestScenarioCapacityAndDeadline(t *testing.T) {
	mode := core.ModeWaterfall
	from, until := "2027-02-01", "2027-02-05"
	p := core.Plan{CanEdit: true, Project: core.Head{Target: &until}, Items: []core.Item{{ID: "wp", Kind: core.TypeWorkPackage, Mode: &mode, Capacity: 2.5, Start: &from, End: &until}}}
	in := core.ScenarioInput{Parent: "wp", From: "2027-01-30", Steps: []core.DraftStep{
		{Title: "Analisi", Effort: 2},
		{Title: "Prove", Effort: 1, After: 1},
		{Title: "Verifica", Milestone: true, After: 2},
		{Title: "Documentazione", Effort: 1},
	}}
	preview, err := p.Preview(in)
	if err != nil {
		t.Fatal(err)
	}
	rows := preview.Lines
	if rows[0].Start != from || rows[0].End != "2027-02-04" || rows[0].Kind != core.TypeActivity || rows[1].Start != until || rows[1].End != "2027-02-08" || rows[2].Start != rows[2].End || rows[2].Kind != core.TypeMilestone {
		t.Fatalf("date inattese: %+v", rows)
	}
	if !rows[0].Overlap || !rows[3].Overlap || rows[1].Overlap || !preview.Outside || preview.Late != 1 || preview.Finish != "2027-02-08" {
		t.Fatalf("vincoli inattesi: %+v", preview)
	}
	again, err := p.Preview(in)
	if err != nil || preview.Fingerprint == "" || preview.Fingerprint != again.Fingerprint {
		t.Fatal("anteprima instabile")
	}
	p.Items[0].Capacity = 5
	changed, err := p.Preview(in)
	if err != nil || preview.Fingerprint == changed.Fingerprint || changed.Late != 0 || changed.Outside {
		t.Fatal("la capacità non ha cambiato l’anteprima")
	}
}
func TestScenarioGuardrails(t *testing.T) {
	p := core.Plan{CanEdit: true, Items: []core.Item{{Title: "Analisi risultati", Kind: core.TypeWorkPackage}}, Phases: []core.Phase{{ID: "locked", GateStatus: "approved"}, {ID: "pending", GateStatus: "pending"}, {ID: "frozen", Frozen: true}}}
	base := core.ScenarioInput{From: "2027-01-10", Steps: []core.DraftStep{{Title: "Nuova attività", Effort: 1}}}
	for _, phase := range []string{"locked", "pending", "frozen", "missing"} {
		in := base
		in.Phase = phase
		if _, err := p.Preview(in); err == nil {
			t.Error(phase)
		}
	}
	for _, s := range []core.DraftStep{{Title: "   ANALISI    risultati", Effort: 1}, {Title: "Prove", Effort: 0}, {Title: "Esecuzione", Effort: 1, After: 1}, {Title: "Ciclo", Effort: 121}, {Title: "", Milestone: true}} {
		in := base
		in.Steps = []core.DraftStep{s}
		if _, err := p.Preview(in); err == nil {
			t.Errorf("accettato %+v", s)
		}
	}
	for _, state := range []string{"done", "cancelled"} {
		p.Project.StateCategory = state
		if _, err := p.Preview(base); err == nil {
			t.Error(state)
		}
	}
	p.Project.StateCategory = "todo"
	p.CanEdit = false
	if _, err := p.Preview(base); err == nil {
		t.Fatal("senza mandato")
	}
}
func TestScenarioCascade(t *testing.T) {
	fri, mon := "2027-02-05", "2027-02-08"
	p := core.Plan{CanEdit: true, Items: []core.Item{
		{ID: "b", Kind: core.TypeMilestone, Start: &fri, End: &fri, Deps: []planning.Dep{{ID: "a", Kind: "fs"}}},
		{ID: "a", Start: &fri, End: &fri, Kind: core.TypeWorkPackage},
	}}
	in := core.ScenarioInput{Move: "a", Days: 1}
	out, err := p.Preview(in)
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Lines) != 2 || out.Lines[0].ID != "a" || out.Lines[0].End != mon || out.Lines[1].Start != mon || *p.Items[0].Start != fri || *p.Items[1].End != "2027-02-05" {
		t.Fatalf("cascata: %+v", out)
	}
	p.Items[0].Restricted = true
	if _, err = p.Preview(in); err == nil {
		t.Fatal("cascata su attività riservata")
	}
	p.Items[0].Restricted = false
	p.Items[0].StateCategory = "done"
	if _, err = p.Preview(in); err == nil {
		t.Fatal("cascata su attività completata")
	}
}

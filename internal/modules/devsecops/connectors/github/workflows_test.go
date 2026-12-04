package github

import (
	"reflect"
	"testing"
)

func TestParseWorkflowYAML(t *testing.T) {
	cases := []struct {
		name, yaml string
		triggers   []string
		jobs       []string
		wantErr    bool
	}{
		{"mappa di eventi e job con nome", `name: CI
on:
  push:
    branches: [main]
  pull_request:
  schedule:
    - cron: "0 3 * * 1"
jobs:
  build:
    runs-on: ubuntu-latest
    steps: []
  test:
    name: Prove unitarie
    runs-on: ubuntu-latest
`, []string{"push", "pull_request", "schedule"}, []string{"build", "Prove unitarie"}, false},
		{"evento singolo", "on: push\njobs:\n  a:\n    runs-on: x\n", []string{"push"}, []string{"a"}, false},
		{"elenco di eventi", "on: [push, workflow_dispatch]\njobs: {}\n", []string{"push", "workflow_dispatch"}, nil, false},
		{"senza job", "name: x\non: release\n", []string{"release"}, nil, false},
		{"non è un workflow", "- uno\n- due\n", nil, nil, true},
		{"yaml rotto", "on: [push\n", nil, nil, true},
	}
	for _, c := range cases {
		tr, jobs, err := parseWorkflowYAML([]byte(c.yaml))
		if (err != nil) != c.wantErr {
			t.Errorf("%s: errore %v", c.name, err)
			continue
		}
		if !reflect.DeepEqual(tr, c.triggers) || !reflect.DeepEqual(jobs, c.jobs) {
			t.Errorf("%s: eventi %v job %v", c.name, tr, jobs)
		}
	}
}

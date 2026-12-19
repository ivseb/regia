package github

import (
	"bytes"
	"regexp"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"
)

var workflowPath = regexp.MustCompile(`^\.github/workflows/[a-zA-Z0-9_-][a-zA-Z0-9_.-]*\.ya?ml$`)
var workflowID = regexp.MustCompile(`^[a-zA-Z_][a-zA-Z0-9_-]{0,99}$`)
var workflowUse = regexp.MustCompile(`^(?:[a-zA-Z0-9_.-]+/[a-zA-Z0-9_./-]+@[a-zA-Z0-9_./-]+|\./[a-zA-Z0-9_./-]+)$`)

// Discovery non legge comandi, valori degli input o variabili dei workflow.
// Numeriamo le sole voci incluse per poter risalire al commit senza inviare righe vuote.
func workflowOutline(raw []byte) []byte {
	if len(raw) > 256*1024 || bytes.Count(raw, []byte("\n")) > 10000 {
		return nil
	}
	triggers, _, err := parseWorkflowYAML(raw)
	if err != nil {
		return nil
	}
	var workflow struct {
		Jobs map[string]struct {
			Uses  yaml.Node `yaml:"uses"`
			Steps []struct {
				Uses yaml.Node `yaml:"uses"`
			} `yaml:"steps"`
		} `yaml:"jobs"`
	}
	var doc yaml.Node
	if yaml.Unmarshal(raw, &doc) != nil || doc.Decode(&workflow) != nil || len(doc.Content) != 1 || len(workflow.Jobs) == 0 {
		return nil
	}
	lines := make([]string, bytes.Count(raw, []byte("\n"))+1)
	add := func(line int, key, token string, allowed *regexp.Regexp) {
		if line > 0 && line <= len(lines) && allowed.MatchString(token) && len(token) <= 240 {
			lines[line-1] += key + token + " "
		}
	}
	root := doc.Content[0].Content
	for i := 0; i+1 < len(root); i += 2 {
		switch root[i].Value {
		case "on", "true":
			for _, event := range triggers {
				add(root[i].Line, "on: ", event, workflowID)
			}
		case "jobs":
			jobs := root[i+1].Content
			for j := 0; j+1 < len(jobs); j += 2 {
				add(jobs[j].Line, "job: ", jobs[j].Value, workflowID)
				job := workflow.Jobs[jobs[j].Value]
				add(job.Uses.Line, "uses: ", job.Uses.Value, workflowUse)
				for _, step := range job.Steps {
					add(step.Uses.Line, "uses: ", step.Uses.Value, workflowUse)
				}
			}
		}
	}
	compact := lines[:0]
	for i, line := range lines {
		if line != "" {
			compact = append(compact, "L"+strconv.Itoa(i+1)+"  "+strings.TrimSpace(line))
		}
	}
	return []byte(strings.Join(compact, "\n"))
}

// La selezione del passaggio usa la posizione nella proiezione, il link GitHub usa la riga del file.
func workflowLine(text string) int {
	marker, _, _ := strings.Cut(text, " ")
	n, _ := strconv.Atoi(strings.TrimPrefix(marker, "L"))
	return max(n, 1)
}

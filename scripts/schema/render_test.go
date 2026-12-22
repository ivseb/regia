package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDescriptor(t *testing.T) {
	files, err := render([]table{{"demand_campaigns", []column{
		{"tenant_id", "uuid", false},
		{"amount", "numeric(12,2)", true},
		{"tags", "text[]", true},
	}}})
	if err != nil {
		t.Fatal(err)
	}
	source := string(files["tables_d01_gen.go"])
	for _, part := range []string{
		`var DemandCampaigns = struct`,
		`TableName: "demand_campaigns"`,
		`TenantID:  Column{"tenant_id", "uuid", false}`,
		`Column{"amount", "numeric(12,2)", true}`,
		`Column{"tags", "text[]", true}`,
	} {
		if !strings.Contains(source, part) {
			t.Errorf("missing %q in %s", part, source)
		}
	}
}

func TestRejectAmbiguousNames(t *testing.T) {
	for _, tables := range [][]table{
		nil,
		{{name: "column"}},
		{{name: "a_b"}, {name: "a__b"}},
		{{name: "items", columns: []column{{name: "table_name"}}}},
		{{name: "items", columns: []column{{name: "org_id"}, {name: "org__id"}}}},
	} {
		if _, err := render(tables); err == nil {
			t.Errorf("expected error for %v", tables)
		}
	}
}

func TestSplitFiles(t *testing.T) {
	var tables []table
	for i := range 100 {
		tables = append(tables, table{name: fmt.Sprintf("items_%03d", i)})
	}
	files, err := render(tables)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 2 {
		t.Fatalf("got %d files", len(files))
	}
	var total int
	for name, data := range files {
		total += bytes.Count(data, []byte("var Items"))
		if bytes.Count(data, []byte("\n")) > 600 {
			t.Errorf("too many lines in %s", name)
		}
	}
	if total != len(tables) {
		t.Errorf("got %d tables", total)
	}
}

func TestCheckDetectsDriftWithoutWriting(t *testing.T) {
	dir := t.TempDir()
	files := map[string][]byte{"tables_a01_gen.go": []byte("new"), "tables_b01_gen.go": []byte("added")}
	old := map[string]string{"tables_a01_gen.go": "old", "tables_c01_gen.go": ""}
	for name, data := range old {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	err := syncFiles(dir, files, true)
	if err == nil || !strings.Contains(err.Error(), "tables_a01_gen.go, tables_b01_gen.go, tables_c01_gen.go") {
		t.Fatalf("unexpected drift report: %v", err)
	}
	for name, data := range old {
		if actual, err := os.ReadFile(filepath.Join(dir, name)); err != nil || string(actual) != data {
			t.Fatalf("check changed %s", name)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "tables_b01_gen.go")); !os.IsNotExist(err) {
		t.Fatal("check wrote a missing file")
	}
	if err := syncFiles(dir, files, false); err != nil {
		t.Fatal(err)
	}
	if err := syncFiles(dir, files, true); err != nil {
		t.Fatal(err)
	}
}

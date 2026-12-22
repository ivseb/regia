package main

import (
	"archive/tar"
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func inspectSources(t *testing.T, files map[string]string) *report {
	t.Helper()
	r := &report{Packages: map[string]size{}, Limits: limits{}}
	for name, src := range files {
		if err := r.inspect(name, []byte(src)); err != nil {
			t.Fatal(err)
		}
	}
	return r
}

func TestTransferSplitFile(t *testing.T) {
	const original = "internal/api/mixed.go"
	const shared = "internal/api/shared/mixed.go"
	const area = "internal/api/demand/requests.go"
	padding := strings.Repeat("\n", 600)
	body := "{\nvar m map[string]any\n" + strings.Repeat("read(m)\n", 81) + "}\n"
	src := "package api\n" + padding + "func (s *Server) helper()" + body + "func (s *Server) create()" + body + "type Item map[string]any\n"
	old := inspectSources(t, map[string]string{original: src})
	next := inspectSources(t, map[string]string{
		shared: "package shared\n" + padding + "// Helper legge i dati.\nfunc (s *State) Helper()" + body,
		area:   "package demand\n// Create apre la richiesta.\nfunc Create()" + body + "type Item map[string]any\n",
	})
	if len(next.Limits["longFunctions"]) != 2 || len(next.Limits["longFiles"]) != 1 || next.Limits.count("maps") != 3 || next.Limits.count("undocumented") != 1 {
		t.Fatal(next.Limits)
	}
	moves := old.api.transfers(next.api)
	if err := checkTransfers(old.Limits, old.Limits, next.Limits, moves); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "limits.json")
	if verify(next.Limits, old.Limits, false, file, moves...) == nil {
		t.Fatal("manca l'aggiornamento del registro")
	}
	if err := verify(next.Limits, old.Limits, true, file, moves...); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	var saved limits
	if err := json.Unmarshal(raw, &saved); err != nil {
		t.Fatal(err)
	}
	if err := checkTransfers(old.Limits, saved, next.Limits, moves); err != nil {
		t.Fatal(err)
	}
	if err := verify(next.Limits, saved, false, file, moves...); err != nil {
		t.Fatal(err)
	}
	if old.Limits["maps"][apiRoot] != 3 {
		t.Fatal("registro di partenza modificato")
	}
}

func TestTransferRejectsUnrelatedDebt(t *testing.T) {
	const file = "internal/api/routes.go"
	const area = "internal/api/demand/routes.go"
	const other = "internal/api/shared/routes.go"
	const handler = "func (s *Server) write(){ var data map[string]any }\n"
	const helper = "func helper(){ var data map[string]any }\n"
	const header = "package api\n"
	old := inspectSources(t, map[string]string{file: header + handler + helper})
	cases := map[string]map[string]string{
		"copy":            {file: header + handler, area: header + handler},
		"unrelated":       {area: header + "func unrelated(){var data map[string]any}"},
		"wrongReceiver":   {area: header + strings.Replace(handler, "Server", "Store", 1)},
		"wrongLayer":      {"internal/modules/demand/routes.go": header + handler},
		"duplicate":       {area: header + handler, other: header + handler},
		"shiftedMap":      {area: header + handler + "var extra map[string]any", other: header + "func helper(){}"},
		"extraMap":        {area: header + handler + "var extra map[string]any"},
		"differentArea":   {area: header + handler, other: header + "var extra map[string]any"},
		"sourceIncreased": {area: header + handler, file: header + helper + "var extra map[string]any"},
		"undocumented":    {area: header + strings.Replace(handler, "write", "Write", 1)},
		"newSQL":          {area: header + handler + "func query(){tx.Exec(ctx,q)}"},
		"newSuppression":  {area: header + handler + "//nolint:errcheck\n"},
	}
	for name, files := range cases {
		t.Run(name, func(t *testing.T) {
			next := inspectSources(t, files)
			moves := old.api.transfers(next.api)
			if checkTransfers(old.Limits, old.Limits, next.Limits, moves) == nil {
				t.Fatal("aumento consentito")
			}
			if verify(next.Limits, old.Limits, true, filepath.Join(t.TempDir(), "limits.json"), moves...) == nil {
				t.Fatal("aumento scritto nel registro")
			}
		})
	}
}

func TestTransferLimitsFollowOriginal(t *testing.T) {
	const root = "internal/api/routes.go"
	const dest = "internal/api/demand/routes.go"
	const file = "package api\nfunc run(){var data map[string]any}\n"
	old := inspectSources(t, map[string]string{root: file})
	next := inspectSources(t, map[string]string{dest: file})
	moves := old.api.transfers(next.api)
	for _, tampered := range []limits{
		{"maps": {apiRoot: 1, apiRoot + "/demand": 1}},
		{"maps": {apiRoot: -1, apiRoot + "/demand": 1}},
		{"maps": {apiRoot + "/demand": 2}},
		{"maps": {apiRoot + "/shared": 1}},
		{"longFunctions": {dest + ":run": 81}},
	} {
		if checkTransfers(old.Limits, tampered, next.Limits, moves) == nil {
			t.Fatal("aumento manuale consentito")
		}
	}
	between := inspectSources(t, map[string]string{apiRoot + "/shared/routes.go": file})
	if checkTransfers(next.Limits, next.Limits, between.Limits, next.api.transfers(between.api)) == nil {
		t.Fatal("compensazione tra sottopacchetti")
	}
}

func TestTransferRequiresUniqueFileAndSameFunction(t *testing.T) {
	const root = "internal/api/mixed.go"
	const dest = "internal/api/demand/mixed.go"
	const header = "package api\n"
	src := header + strings.Repeat("\n", 600) + "func run(){\n" + strings.Repeat("read()\n", 81) + "}\n"
	old := inspectSources(t, map[string]string{root: src})
	for _, files := range []map[string]string{
		{dest: src, apiRoot + "/shared/mixed.go": header},
		{dest: strings.Replace(src, "run", "other", 1)},
		{dest: src + "\n"},
		{dest: strings.Replace(strings.Replace(src, "\n\n", "\n", 1), "read()", "read()\nread()", 1)},
	} {
		next := inspectSources(t, files)
		if checkTransfers(old.Limits, old.Limits, next.Limits, old.api.transfers(next.api)) == nil {
			t.Fatal("trasferimento ambiguo o limite aumentato")
		}
	}
}

func TestReadAPIArchive(t *testing.T) {
	var buf bytes.Buffer
	writer := tar.NewWriter(&buf)
	for _, name := range []string{"routes.go", "routes_test.go", "testdata/routes.tsv"} {
		src := []byte("package api\nfunc run(){var data map[string]any}")
		if err := writer.WriteHeader(&tar.Header{Name: apiRoot + "/" + name, Size: int64(len(src)), Mode: 0644}); err != nil {
			t.Fatal(err)
		}
		if _, err := writer.Write(src); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	old, err := readSourceArchive(&buf)
	if err != nil {
		t.Fatal(err)
	}
	if len(old.api.files) != 1 || old.api.unique("func:.Run").maps != 1 {
		t.Fatalf("inventario inatteso: %+v", old)
	}
}

func TestTransferBehindFacade(t *testing.T) {
	const original = "internal/api/original.go"
	const facade = "internal/api/facade.go"
	const setup = "internal/api/setup/models.go"
	const shared = "internal/api/shared/problem.go"
	const problem = "// Problem contiene i dettagli.\ntype Problem struct{ Params map[string]any }\n"
	const model = "// ApplyModelFull applica il modello.\nfunc ApplyModelFull(ctx, build any) any { return map[string]any{} }\n"
	const proxies = `package api
import (
  "regia/internal/api/shared"
  setuphttp "regia/internal/api/setup"
)
// Problem contiene i dettagli.
type Problem = shared.Problem

// ApplyModelFull applica il modello.
func ApplyModelFull(ctx any) any { return setuphttp.ApplyModelFull(ctx, cliServer) }
`
	old := inspectSources(t, map[string]string{original: "package api\n" + problem + model})
	for _, first := range []bool{false, true} {
		next := inspectSources(t, nil)
		add := func(file, contents string) {
			t.Helper()
			if err := next.inspect(file, []byte(contents)); err != nil {
				t.Fatal(err)
			}
		}
		if first {
			add(facade, proxies)
		}
		add(shared, "package shared\n"+problem)
		add(setup, "package setup\n"+model)
		if !first {
			add(facade, proxies)
		}
		moves := old.api.transfers(next.api)
		if err := checkTransfers(old.Limits, old.Limits, next.Limits, moves); err != nil {
			t.Fatal(err)
		}
		if next.Limits["maps"][apiRoot+"/shared"] != 1 || next.Limits["maps"][apiRoot+"/setup"] != 1 {
			t.Fatal(next.Limits)
		}
		add("internal/api/other/model.go", "package other\n"+model+problem)
		if next.api.unique("func:.ApplyModelFull").file != "" || next.api.unique("type:.Problem").file != "" {
			t.Fatal("terza dichiarazione ignorata")
		}
	}
}

func TestTransferRejectsIndirectFacade(t *testing.T) {
	const header = "package api\nimport area \"regia/internal/api/setup\"\n"
	const direct = "func Run() any { return area.Run() }"
	const alias = "type Run = area.Run"
	for name, code := range map[string]string{
		"wrongImport":      strings.Replace(header, "/setup", "/shared", 1) + direct,
		"externalImport":   strings.Replace(header, "regia/", "external/", 1) + direct,
		"noImport":         "package api\n" + direct,
		"otherName":        header + "func Run() any { return area.Other() }",
		"otherArgument":    header + "func Run() any { return area.Run(other()) }",
		"extraStatement":   header + "func Run() any { log(); return area.Run() }",
		"extraMap":         header + "func Run(v map[string]any) any { return area.Run(v) }",
		"shadow":           header + "func Run(area any) any { return area.Run() }",
		"newType":          header + "type Run area.Run",
		"wrongAlias":       header + "type Run = area.Other",
		"aliasToOtherArea": strings.Replace(header, "/setup", "/shared", 1) + alias,
	} {
		t.Run(name, func(t *testing.T) {
			decl, key := "func Run() any { return map[string]any{} }", "func:.Run"
			if strings.Contains(code, "type Run") {
				decl, key = "type Run map[string]any", "type:.Run"
			}
			next := inspectSources(t, map[string]string{
				"internal/api/facade.go":     code,
				"internal/api/setup/impl.go": "package setup\n" + decl,
			})
			if next.api.unique(key).file != "" {
				t.Fatal("delega ambigua accettata")
			}
		})
	}
}

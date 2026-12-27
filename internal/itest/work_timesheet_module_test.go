//go:build devtools

package itest

import (
	"net/http"
	"testing"
	"time"

	"regia/internal/platform/tenant"
)

// Il timesheet si spegne da solo: le ore non si registrano e nessuno riceve settimane da approvare, ma board,
// team e capacità continuano. Riacceso, ritrova le ore e le settimane di prima.
func TestTimesheetModuleOff(t *testing.T) {
	e := newOndata3bEnv(t, map[string]tenant.MemberInput{"lead": {Roles: []string{"viewer"}}, "dev": {Roles: []string{"editor"}}})
	admin, lead, dev := e.users["admin"], e.users["lead"], e.users["dev"]
	admin.do("POST", "/api/v1/teams", map[string]any{"name": "Web", "lead_id": lead.member}, http.StatusCreated)
	teamID := admin.do("GET", "/api/v1/work/teams", nil, http.StatusOK)["items"].([]any)[0].(map[string]any)["id"].(string)
	admin.do("PUT", "/api/v1/work/teams/"+teamID+"/members", map[string]any{"member_id": dev.member}, http.StatusOK)
	admin.do("PUT", "/api/v1/work/time/settings", map[string]any{"require_approval": true, "approver_mode": "team_lead"}, http.StatusOK)
	key := dev.do("POST", "/api/v1/work/spaces/WEB/items", map[string]any{"type": "story", "title": "Login"}, http.StatusCreated)["key"].(string)
	week := time.Now().AddDate(0, 0, -((int(time.Now().Weekday())+6)%7)-7).Format(time.DateOnly)
	dev.do("PUT", "/api/v1/work/timesheet/cells", map[string]any{"week": week, "cells": []any{map[string]any{"element": key, "date": week, "duration": "4"}}}, http.StatusOK)
	dev.do("POST", "/api/v1/work/timesheet/submit", map[string]any{"week": week}, http.StatusOK)

	set := func(module string, on bool) {
		admin.do("PUT", "/api/v1/tenant/modules", map[string]any{"modules": map[string]bool{module: on}}, http.StatusOK)
	}
	waiting := func(want int) {
		t.Helper()
		if n := len(lead.do("GET", "/api/v1/todo", nil, http.StatusOK)["time"].([]any)); n != want {
			t.Fatalf("settimane in «Da fare»: %d, attese %d", n, want)
		}
		if n := len(lead.do("GET", "/api/v1/approvals/inbox", nil, http.StatusOK)["items"].([]any)); n != want {
			t.Fatalf("settimane fra le approvazioni: %d, attese %d", n, want)
		}
		if n := len(admin.do("GET", "/api/v1/approvals/open", nil, http.StatusOK)["items"].([]any)); n != want {
			t.Fatalf("settimane fra le approvazioni aperte: %d, attese %d", n, want)
		}
	}
	waiting(1)

	set("timesheet", false)
	for _, path := range []string{"/work/timesheet", "/work/time/report?from=2026-01-01&to=2026-12-31&group=person", "/work/elements/" + key + "/time", "/charts/data?source=hours"} {
		if p := dev.do("GET", "/api/v1"+path, nil, http.StatusNotFound); p["code"] != "module.disabled" {
			t.Fatalf("%s: %v", path, p)
		}
	}
	for _, path := range []string{"/finance/work-logs", "/finance/rates"} {
		if p := admin.do("GET", "/api/v1"+path, nil, http.StatusNotFound); p["code"] != "module.disabled" {
			t.Fatalf("%s: %v", path, p)
		}
	}
	admin.do("GET", "/api/v1/finance/overview", nil, http.StatusOK)
	dev.do("POST", "/api/v1/work/elements/"+key+"/time", map[string]any{"duration": "1h"}, http.StatusNotFound)
	dev.do("GET", "/api/v1/work/spaces/WEB/board", nil, http.StatusOK)
	dev.do("GET", "/api/v1/work/teams", nil, http.StatusOK)
	dev.do("GET", "/api/v1/work/absences", nil, http.StatusOK)
	waiting(0)

	set("timesheet", true)
	waiting(1)
	if min := dev.do("GET", "/api/v1/work/elements/"+key+"/time", nil, http.StatusOK)["minutes"]; min != float64(240) {
		t.Fatalf("ore dopo la riaccensione: %v", min)
	}

	// Senza delivery non c'è lavoro su cui segnare ore: il timesheet si spegne con lui.
	set("work", false)
	on := modulesOn(t, dev.do("GET", "/api/v1/me", nil, http.StatusOK)["active_tenant"].(map[string]any)["modules"])
	if on["timesheet"] {
		t.Fatalf("a delivery spento il timesheet resta acceso: %v", on)
	}
}

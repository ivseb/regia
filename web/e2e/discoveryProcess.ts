import { expect, type APIRequestContext } from "@playwright/test";
import { call } from "./fixtures";

// Solo nell'organizzazione temporanea di questa prova. Il primo Demand segue la firma
// congiunta col budget, il secondo passa da una decisione separata e viene sospeso.
export async function decideDiscovery(api: APIRequestContext, member: string, approved: string, deferred: string) {
  const area = await call(api, "POST", "/api/v1/org/units", { name: "Sviluppo", kind: "division" });
  const overview = await call(api, "GET", "/api/v1/finance/overview");
  let fy = overview.fiscal_years.find((x: { status: string }) => x.status === "open")?.id;
  if (!fy)
    fy = (
      await call(api, "POST", "/api/v1/finance/fiscal-years", {
        name: "2027",
        start_date: "2027-01-01",
        end_date: "2027-12-31",
      })
    ).id;
  for (const [key, decision] of [
    [approved, "approved"],
    [deferred, "deferred"],
  ]) {
    if (decision === "deferred") {
      const { period_granularity, end_policy, transfer_body_kind, free_allocation, warn_days } = await call(
        api,
        "GET",
        "/api/v1/budget/settings",
      );
      await call(api, "PUT", "/api/v1/budget/settings", {
        period_granularity,
        end_policy,
        transfer_body_kind,
        free_allocation,
        warn_days,
        approval_mode: "separate",
        clear_threshold: true,
      });
    }
    const read = () => call(api, "GET", "/api/v1/elements/" + key);
    // Chi amministra apre una richiesta riservata di altri solo dicendo perché, la prima volta.
    const opened = await api.get("/api/v1/elements/" + key, {
      headers: { "X-Regia-Reason": "Decisione del comitato di prova" },
    });
    expect(opened.ok()).toBeTruthy();
    const id = (await read()).element.id;
    await call(api, "PUT", "/api/v1/elements/" + id + "/stakeholders/sponsor", {
      member_id: member,
      reason: "Referente del pilota",
    });
    await call(api, "PATCH", "/api/v1/demand/requests/" + id, {
      requesting_unit_id: area.id,
      estimate_low_cents: 500000,
      estimate_high_cents: 1000000,
    });
    const budget = await call(api, "POST", "/api/v1/finance/budgets", {
      element: key,
      fiscal_year_id: fy,
      note: "Prova di processo",
      lines: [{ cost_category_id: overview.categories[0].id, amount_cents: 1000000 }],
    });
    const decide = async (subject: string, v: string) => {
      const data = await read();
      const step = data.approvals
        .find(
          (a: { subject: string; status: string }) => (a.subject || "stage_gate") === subject && a.status === "pending",
        )
        ?.steps.find((s: { can_decide: boolean }) => s.can_decide);
      expect(step, subject).toBeTruthy();
      await call(api, "POST", "/api/v1/approvals/steps/" + step.id + "/decision", {
        decision: v,
        comment: "Verifica del flusso di approvazione nel laboratorio",
      });
    };
    const sent = await call(api, "POST", "/api/v1/finance/budgets/" + budget.id + "/submit");
    if (sent.status !== "approved") await decide("budget", "approved");
    for (const to of ["Inviata", "Triage", "Valutazione", "Prioritizzazione", "Approvazione"])
      await call(api, "POST", "/api/v1/elements/" + id + "/transitions", { to });
    if (decision === "deferred") await decide("stage_gate", decision);
    else expect((await read()).element.state).toBe("Pianificazione");
  }
}

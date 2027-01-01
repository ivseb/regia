// Una richiesta con il budget approvato e il suo progetto, preparati via API: il punto di partenza di ciò che succede dopo il via.
import { expect, type APIRequestContext } from "@playwright/test";
import { advance, apiAs, call, newRequest } from "./fixtures";
import { budgetApprovato } from "./budget";

type Step = { id: string; can_decide: boolean };
export type Detail = { element: { state: string; version: number }; approvals: { status: string; steps: Step[] }[] };

/** La apre «richiedente»; la finanza prepara 10.000 € e lo sponsor li approva. admin serve per le chiamate che seguono. */
export async function projectFromRequest(
  playwright: Parameters<typeof apiAs>[0],
  baseURL: string,
  title: string,
): Promise<{ admin: APIRequestContext; key: string; project: string; state: string }> {
  const rq = await apiAs(playwright, baseURL, "richiedente");
  const { id, key } = await newRequest(rq.req, title);
  const dm = await apiAs(playwright, baseURL, "dm");
  await advance(dm.req, id, "Triage", "Valutazione");
  await call(dm.req, "PATCH", `/api/v1/demand/requests/${id}`, {
    estimate_low_cents: 2_000_000,
    estimate_high_cents: 3_000_000,
  });
  await advance(dm.req, id, "Prioritizzazione");
  await budgetApprovato(playwright, baseURL, key);
  const el = await call<Detail>(dm.req, "GET", `/api/v1/elements/${id}`);
  await call(dm.req, "PATCH", `/api/v1/elements/${id}`, {
    version: el.element.version,
    fields: { piano_rilascio: "https://intranet.example.com/releases/piano" },
  });
  await advance(dm.req, id, "Approvazione");
  const deciders: APIRequestContext[] = [];
  for (const who of ["sponsor", "pmo", "admin"]) deciders.push((await apiAs(playwright, baseURL, who)).req);
  for (let round = 0; round < 4; round++) {
    for (const u of deciders) {
      const d = await call<Detail>(u, "GET", `/api/v1/elements/${id}`);
      for (const s of d.approvals[0]?.steps ?? [])
        if (s.can_decide) await call(u, "POST", `/api/v1/approvals/steps/${s.id}/decision`, { decision: "approved" });
    }
  }
  const admin = deciders[2];
  const find = async () =>
    (await call<{ items: { key: string; title: string }[] }>(admin, "GET", "/api/v1/projects")).items.find(
      (p) => p.title === title,
    );
  let project = await find();
  if (!project) {
    await call(admin, "POST", `/api/v1/demand/requests/${key}/project`, {});
    project = await find();
  }
  expect(project, "progetto della richiesta").toBeTruthy();
  const state = (await call<Detail>(admin, "GET", `/api/v1/elements/${key}`)).element.state;
  return { admin, key, project: project!.key, state };
}

// Dossier (ondata 2): una domanda legata a un dato del progetto arriva precompilata con la fonte; se il dato cambia
// dopo la conclusione, la valutazione diventa «da rivedere» e chi la segue la conferma con una nota.
// Screenshot a 1440 e 375 px da guardare a occhio.
import { test, expect, type Page } from "@playwright/test";
import { apiAs, call, expectNoHorizontalScroll, login, uniq } from "../fixtures";

async function foto(page: Page, nome: string) {
  for (const [w, h, tag] of [
    [1440, 1000, "1440"],
    [375, 900, "375"],
  ] as const) {
    await page.setViewportSize({ width: w, height: h });
    await expectNoHorizontalScroll(page);
    await page.screenshot({ path: test.info().outputPath(`${nome}-${tag}.png`), fullPage: true });
  }
  await page.setViewportSize({ width: 1440, height: 1000 });
}

test("dossier: risposta precompilata con la fonte, da rivedere quando il dato cambia", async ({
  page,
  playwright,
  baseURL,
}) => {
  const { req: admin } = await apiAs(playwright, baseURL!, "admin");
  const sfx = Math.random().toString(36).slice(2, 7);
  const campo = `cloud_${sfx}`;
  await call(admin, "POST", "/api/v1/fields", { key: campo, name: `Usa il cloud ${sfx}`, data_type: "boolean" });
  await call(admin, "PUT", `/api/v1/fields/${campo}/types/project`, {});

  const cfg = await call(admin, "GET", "/api/v1/review-config");
  const team = cfg.types.find((x: { key: string }) => x.key === "parere_compliance").team as string;
  const tpl = `dossier_${sfx}`;
  await call(admin, "PUT", `/api/v1/review-config/templates/${tpl}/draft`, {
    definition: {
      name: `Cloud ${sfx}`,
      sections: [
        {
          key: "g",
          title: "Infrastruttura",
          questions: [
            { key: "cloud", label: "Il progetto usa il cloud?", type: "yes_no", required: true, dossier: campo },
          ],
        },
      ],
    },
  });
  await call(admin, "POST", `/api/v1/review-config/templates/${tpl}/publish`, {});
  await call(admin, "POST", "/api/v1/review-config/types", {
    key: tpl,
    name: `Valutazione cloud ${sfx}`,
    team,
    scope: "project",
    template_key: tpl,
    outcomes: [{ key: "ok", label: "Favorevole", polarity: "positive" }],
  });

  const p = await call<{ key: string; id: string }>(admin, "POST", "/api/v1/projects", {
    title: uniq("Archivio in cloud"),
    template: "agile",
    no_phases: true,
  });
  const patch = async (value: boolean) => {
    const el = await call<{ element: { id: string; version: number } }>(admin, "GET", `/api/v1/elements/${p.key}`);
    await call(admin, "PATCH", `/api/v1/elements/${el.element.id}`, {
      version: el.element.version,
      fields: { [campo]: value },
    });
  };
  await patch(true);
  const opened = await call(admin, "POST", `/api/v1/elements/${p.key}/reviews`, { type: tpl });
  const rk = opened.review.key as string;

  // La domanda arriva precompilata dal dato del progetto, con la fonte.
  await login(page, "admin");
  await page.goto(`/valutazioni/${rk}`);
  const nota = page.getByTestId("dossier-nota");
  await expect(nota).toContainText(`Dato «Usa il cloud ${sfx}» di ${p.key}`);
  await expect(page.getByText("«»")).toHaveCount(0);
  await expect(page.getByTestId("dossier-differenza")).toHaveCount(0);
  const confronto = page.getByTestId("dossier-confronto");
  await expect(confronto).toContainText("1 risposte allineate");
  await confronto.getByRole("button").click();
  await expect(nota).toHaveCount(0);
  await confronto.getByRole("button").click();
  await foto(page, "dossier-precompilata");

  // Si conclude; poi il dato cambia e la valutazione diventa «da rivedere».
  const v = await call(admin, "GET", `/api/v1/reviews/${rk}`);
  expect(v.answers.cloud.value).toBe(true);
  await call(admin, "PUT", `/api/v1/reviews/${rk}/answers`, { answers: { cloud: true } });
  await call(admin, "POST", `/api/v1/elements/${opened.element.id}/transitions`, { to: "Inviata al team" });
  await call(admin, "POST", `/api/v1/elements/${opened.element.id}/transitions`, { to: "In esame" });
  await call(admin, "POST", `/api/v1/reviews/${rk}/decision`, {
    outcome: "ok",
    note: "Cloud UE con accordo di trattamento.",
  });
  await patch(false);

  await page.reload();
  const banner = page.getByTestId("valutazione-da-rivedere");
  await expect(banner).toContainText("Da rivedere");
  await expect(banner).toContainText(`Usa il cloud ${sfx}`);
  await expect(confronto).toContainText("1 da verificare");
  await confronto.getByRole("button").click();
  await expect(nota).toBeVisible();
  await foto(page, "dossier-da-rivedere");

  await banner.getByTestId("revisit-nota").fill("Il cloud resta per l'archivio storico: la valutazione vale ancora.");
  await banner.getByTestId("revisit-conferma").click();
  await expect(banner).toHaveCount(0);
  await admin.dispose();
});

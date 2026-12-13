import { expect, test } from "@playwright/test";
import { call, expectNoHorizontalScroll, login, uniq } from "./fixtures";

test("dal rilascio al collaudo, varianti e copertura esplicita", async ({page}) => {
  await login(page,"admin");
  const apps = await call(page.request,"GET","/api/v1/architecture/applications");
  const app = apps.items[0];
  const version = "9.81.0";
  const change = "CHG-4811";
  await page.goto(`/test/cicli?stato=all&app=` + app.id + `&versione=` + version + `&change=` + change + "&tipo=accettazione");
  await expect(page.getByTestId("release-test-scope")).toContainText(change);
  await page.getByRole("button", {name:"Nuovo ciclo", exact:true}).click();
  const dialog = page.getByRole("dialog");
  await expect(dialog.getByLabel("Versione",{exact:true})).toHaveValue(version);
  await expect(dialog.getByLabel("Numero di change",{exact:true})).toHaveValue(change);
  await expect(dialog.getByText(app.name,{exact:true}).first()).toBeVisible();

  const c = await call(page.request,"POST","/api/v1/testing/cases", {
    space:"WEB", title:uniq("Profilo"), steps:[{action:"Apri {{canale}}",expected:"Profilo {{ruolo}}"}],
  });
  const cy = await call(page.request,"POST","/api/v1/testing/cycles",{name:uniq("Varianti"),application:app.id,version,change_number:change,kind:"accettazione"});
  await call(page.request,"POST",`/api/v1/testing/cycles/` + cy.id + "/items",{cases:[c.key],variants:["ruolo=cliente, canale=app","ruolo=agente, canale=app","ruolo=cliente, canale=web","ruolo=agente, canale=web"]});
  await page.setViewportSize({width:375,height:824});
  await page.goto(`/test/cicli/`+cy.id);
  const items = page.getByRole("region",{name:"Casi pianificati"});
  await expect(items.getByText(/canale=(app|web), ruolo=/)).toHaveCount(4);
  await expect(page.getByText(/Perimetro da definire/).first()).toBeVisible();
  await expectNoHorizontalScroll(page);
  await items.getByRole("button",{name:"Esegui"}).first().click();
  await expect(page.getByText("Apri app",{exact:true}).first()).toBeVisible();
  await expect(page.getByText("Profilo cliente",{exact:true}).first()).toBeVisible();
  await expectNoHorizontalScroll(page);
});

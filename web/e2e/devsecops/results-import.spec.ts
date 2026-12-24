// Importare i fogli Excel di un altro strumento: si vede che cosa c'è dentro, si sceglie l'applicazione delle parti che
// Regia non conosce, e da lì i problemi stanno nell'elenco con gli altri.
import { crc32 } from "node:zlib";
import { test, expect } from "@playwright/test";
import { apiAs, call, expectNoHorizontalScroll, login, uniq } from "../fixtures";

/** Un archivio zip senza compressione: basta a fare un foglio Excel. */
function zip(files: Record<string, string>): Buffer {
  const parts: Buffer[] = [];
  const index: Buffer[] = [];
  let at = 0;
  for (const [name, text] of Object.entries(files)) {
    const data = Buffer.from(text);
    const path = Buffer.from(name);
    const common = Buffer.alloc(26);
    common.writeUInt16LE(20, 0);
    common.writeUInt32LE(crc32(data), 10);
    common.writeUInt32LE(data.length, 14);
    common.writeUInt32LE(data.length, 18);
    common.writeUInt16LE(path.length, 22);
    const local = Buffer.concat([Buffer.from("PK\x03\x04"), common, path, data]);
    const tail = Buffer.alloc(14);
    tail.writeUInt32LE(at, 10);
    index.push(Buffer.concat([Buffer.from("PK\x01\x02"), Buffer.from([20, 0]), common, tail, path]));
    parts.push(local);
    at += local.length;
  }
  const list = Buffer.concat(index);
  const end = Buffer.alloc(18);
  end.writeUInt16LE(index.length, 4);
  end.writeUInt16LE(index.length, 6);
  end.writeUInt32LE(list.length, 8);
  end.writeUInt32LE(at, 12);
  return Buffer.concat([...parts, list, Buffer.from("PK\x05\x06"), end]);
}

function sheet(rows: string[][]): Buffer {
  const cells = rows
    .map(
      (r) =>
        `<row>${r.map((c, i) => `<c r="${String.fromCharCode(65 + i)}1" t="inlineStr"><is><t>${c}</t></is></c>`).join("")}</row>`,
    )
    .join("");
  return zip({
    "xl/workbook.xml": `<workbook xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><sheets><sheet name="Risultati" r:id="r1"/></sheets></workbook>`,
    "xl/_rels/workbook.xml.rels": `<Relationships><Relationship Id="r1" Target="worksheets/sheet1.xml"/></Relationships>`,
    "xl/worksheets/sheet1.xml": `<worksheet><sheetData>${cells}</sheetData></worksheet>`,
  });
}

test("i risultati di un foglio Excel entrano nell'elenco dopo una conferma", async ({ page, playwright, baseURL }) => {
  test.setTimeout(120_000);
  const tag = Date.now().toString(36).toLowerCase().slice(-5) + Math.floor(Math.random() * 100);
  const title = uniq("Importata da un foglio");
  const { req } = await apiAs(playwright, baseURL!, "admin");
  await call(req, "POST", "/api/v1/architecture/applications", { name: title, criticality: "high" });
  const day = new Date(Date.now() - 86_400_000).toISOString().slice(0, 10);
  const common = ["Progetto", "Branch", "Data scansione", "Severity"];
  const files = [
    {
      name: "librerie.xlsx",
      mimeType: "application/zip",
      buffer: sheet([
        [...common, "Pacchetto", "CVE", "Versione consigliata"],
        [`shop/web-${tag}`, "main", day, "CRITICAL", "Npm-libreria-inventata-1.0.0", "CVE-2026-90001", "1.0.1"],
        [`shop/web-${tag}`, "develop", "2026-01-02", "HIGH", "Npm-libreria-inventata-0.9.0", "CVE-2026-90002", ""],
      ]),
    },
    {
      name: "segreti.xlsx",
      mimeType: "application/zip",
      buffer: sheet([
        [...common, "Regola", "File", "Riga", "Validità", "Descrizione regola"],
        [`shop/web-${tag}`, "main", day, "HIGH", "cloud-key", "/src/mappa.ts", "4", "Valid", "Chiave di un servizio"],
      ]),
    },
  ];

  await login(page, "admin");
  await page.goto("/devsecops/vulnerabilities?view=list");
  await page.getByTestId("importa-risultati").click();
  const dialog = page.getByRole("dialog");
  await dialog.getByTestId("importa-file").setInputFiles(files);
  const parts = dialog.getByTestId("importa-parte");
  await expect(parts).toHaveCount(2);
  // Dei due rami è già scelto quello analizzato per ultimo.
  await expect(parts.nth(0).getByRole("checkbox")).toBeChecked();
  await expect(parts.nth(1).getByRole("checkbox")).not.toBeChecked();
  await expect(parts.nth(0)).toContainText("Librerie: 1 · Segreti nel codice: 1");
  await expect(parts.nth(0)).toContainText("1 critico");
  const save = dialog.getByRole("button", { name: "Importa 1 progetto" });
  await expect(save).toBeDisabled();
  await dialog.getByRole("combobox", { name: "Applicazione delle parti nuove" }).click();
  await page.keyboard.type(title);
  await page.getByRole("option", { name: title }).first().click();
  await expectNoHorizontalScroll(page);
  await save.click();
  await expect(page.getByText("Importati 2 problemi")).toBeVisible();

  await page.goto(`/devsecops/vulnerabilities?view=list&q=${encodeURIComponent("CVE-2026-90001")}`);
  await expect(page.getByText(title).first()).toBeVisible();

  // La seconda volta Regia sa dove va, e dice che non è cambiato niente.
  await page.getByTestId("importa-risultati").click();
  await dialog.getByTestId("importa-file").setInputFiles(files);
  await expect(parts.nth(0)).toContainText(`Va in ${title}, parte web-${tag}`);
  await save.click();
  await expect(page.getByText("Questi fogli erano già stati importati")).toBeVisible();
});

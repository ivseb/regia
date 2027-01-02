import { chromium } from "@playwright/test";
import { pathToFileURL } from "node:url";
import path from "node:path";

// La guida autonoma ha già le immagini incorporate. Chromium usa lo stesso
// foglio di stampa del sito e conserva indice, collegamenti e segnalibri.
export async function books(dist) {
  const browser = await chromium.launch();
  try {
    for (const dir of ["manual/print", "en/manual/print"]) {
      const page = await browser.newPage();
      const folder = path.join(dist, dir);
      await page.goto(pathToFileURL(path.join(folder, "manual.html")).href);
      await page.evaluate(async () => {
        for (const img of document.images) img.loading = "eager";
        await Promise.all([...document.images].map((img) => img.decode()));
        await document.fonts.ready;
        for (const link of document.links)
          if (
            link.hash &&
            link.protocol === "file:" &&
            !document.getElementById(decodeURIComponent(link.hash.slice(1)))
          )
            throw new Error(link.hash);
      });
      const footer =
        '<div style="font:10px sans-serif;color:#364266;width:100%;margin:0 16mm;display:flex;justify-content:space-between"><span class="title"></span><span><span class="pageNumber"></span> / <span class="totalPages"></span></span></div>';
      await page.pdf({
        path: path.join(folder, "manual.pdf"),
        format: "A4",
        outline: true,
        tagged: true,
        printBackground: true,
        displayHeaderFooter: true,
        headerTemplate: "<div></div>",
        footerTemplate: footer,
        margin: { top: "16mm", right: "16mm", bottom: "18mm", left: "16mm" },
      });
      await page.close();
    }
  } finally {
    await browser.close();
  }
}

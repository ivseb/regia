import fs from "node:fs";
import path from "node:path";
import { execFileSync } from "node:child_process";

export function copyMedia(src, dest) {
  // Con lo smudge disattivato Git può lasciare il puntatore anche dopo il download.
  if (fs.statSync(src).size < 200 && fs.readFileSync(src, "utf8").startsWith("version https://git-lfs.github.com/")) {
    const pointer = fs.readFileSync(src, "utf8");
    const id = pointer.match(/oid sha256:([a-f0-9]{64})/)[1];
    const dir = execFileSync("git", ["rev-parse", "--path-format=absolute", "--git-common-dir"], {
      encoding: "utf8",
    }).trim();
    const cached = path.join(dir, "lfs/objects", id.slice(0, 2), id.slice(2, 4), id);
    if (!fs.existsSync(cached) || fs.statSync(cached).size !== Number(pointer.match(/size (\d+)/)[1]))
      throw new Error("Esegui git lfs pull per " + src);
    src = cached;
  }
  fs.copyFileSync(src, dest);
}

export function offlineManual({ DIST, BASE, ORIGIN }) {
  return (html, lang, dir, title) => {
    const dest = path.join(DIST, dir, "manual.html");
    const styles = ["site.css", "portal.css"]
      .map((f) => fs.readFileSync(path.join(DIST, f), "utf8"))
      .join("\n")
      .replace(
        /url\("(fonts\/[\w.-]+)"\)/g,
        (_, font) => 'url("data:font/woff2;base64,' + fs.readFileSync(path.join(DIST, font), "base64") + '")',
      );
    const text = html
      .replace(/src="([^"]+)"/g, (_, src) => {
        if (!src.startsWith(BASE)) return _;
        const file = path.join(DIST, src.slice(BASE.length));
        const type = file.endsWith(".webp") ? "webp" : "jpeg";
        return 'src="data:image/' + type + ";base64," + fs.readFileSync(file, "base64") + '"';
      })
      .replace(/href="([^"]+)"/g, (_, to) => {
        if (!to.startsWith(BASE)) return _;
        const chapter = to.match(/\/(?:guide|guides)\/(\d\d-[\w-]+)\/(?:#(.+))?$/);
        return chapter ? `href="#${chapter[1]}${chapter[2] ? "-" + chapter[2] : ""}"` : `href="${ORIGIN + to}"`;
      });
    fs.mkdirSync(path.dirname(dest), { recursive: true });
    fs.writeFileSync(
      dest,
      `<!doctype html><html lang="${lang}"><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>Regia · ${title}</title><style>${styles}</style><body class="portal printable">${text}<script>document.querySelector('[data-print]').onclick=()=>print()</script></body></html>`,
    );
  };
}

const plain = (s) =>
  s
    .replace(/<[^>]*>/g, " ")
    .replace(/&amp;/g, "&")
    .replace(/&quot;/g, '"')
    .replace(/&#39;/g, "'")
    .replace(/&lt;/g, "<")
    .replace(/&gt;/g, ">")
    .replace(/\s+/g, " ")
    .trim();
export function publish({ PAGES, DIST, ORIGIN, url }) {
  const search = { it: [], en: [] };
  const locations = [];
  const symbols = [];
  const goRoot = path.join(DIST, "reference/go");
  for (const file of fs.readdirSync(goRoot, { recursive: true }).sort()) {
    if (!file.endsWith("/index.html")) continue;
    const rel = file.slice(0, -10);
    const page = fs.readFileSync(path.join(goRoot, file), "utf8");
    const names = [...page.matchAll(/<article id="([^"]+)"/g)].map((m) => m[1]);
    symbols.push([url("reference/go/" + rel), rel.slice(0, -1), names]);
  }
  fs.writeFileSync(path.join(DIST, "go-symbols.json"), JSON.stringify(symbols));
  for (const { file, html } of PAGES) {
    if (file === "404.html" || file.includes("/print/")) continue;
    const href = url(file.replace(/index.html$/, ""));
    locations.push(`<url><loc>${ORIGIN + href}</loc></url>`);
    const main = html.split('<main id="contenuto" tabindex="-1">')[1].split("</main>")[0];
    const lang = file.startsWith("en/") ? "en" : "it";
    const title = plain(html.match(/<title>(.+?)<\/title>/)[1]);
    const add = (target, name, body) => search[lang].push([target, name, body]);
    const article = main.match(/<article [^>]*class="article">([\s\S]*?)<\/article>/)?.[1];
    const content = article?.replace(/<details class="toc">[\s\S]*?<\/details>/, "") ?? main;
    add(href, title, article ? plain(content.split(/<h[234] /)[0]) : plain(main).slice(0, 330));
    if (file.endsWith("developers/database/index.html")) {
      for (const [, name] of main.matchAll(/class="row" id="(\w+)"/g)) add(href + "#" + name, name, "PostgreSQL");
    }
    if (file.endsWith("developers/typescript/index.html")) {
      for (const [, id, summary, body] of main.matchAll(
        /<details data-filter-item class="row" id="([^"]+)"><summary>(.*?)<\/summary>([\s\S]*?)<\/details>/g,
      )) {
        add(
          href + "#" + id,
          plain(summary),
          [...body.matchAll(/<a [^>]+>(.*?) ↗<\/a>/g)].map((m) => plain(m[1])).join(" "),
        );
      }
    }
    for (const [, id, heading, body] of content.matchAll(
      /<h[234] id="([^"]+)">(.+?)<\/h[234]>([\s\S]*?)(?=<h[234] |$)/g,
    )) {
      add(href + "#" + id, plain(heading).replace(/ #$/, "") + " · " + title, plain(body));
    }
    for (const [, id, summary] of main.matchAll(
      /class="row op" id="([^"]+)" data-filter-item><summary>(.*?)<\/summary>/g,
    )) {
      add(href + "#" + id, plain(summary), id);
    }
  }
  for (const [lang, data] of Object.entries(search))
    fs.writeFileSync(path.join(DIST, "search-" + lang + ".json"), JSON.stringify(data));
  fs.writeFileSync(
    path.join(DIST, "sitemap.xml"),
    `<?xml version="1.0" encoding="UTF-8"?><urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">${locations.join("")}</urlset>`,
  );
}

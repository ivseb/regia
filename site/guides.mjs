import it from "../web/src/i18n/it/help.ts";
import en from "../web/src/i18n/en/help.ts";
import { manualSections } from "../web/src/lib/manual.ts";
import { topics } from "./catalog.mjs";

export function glossary({ lang, t, esc }) {
  const translations = lang === "it" ? it : en;
  const terms = Object.keys(translations)
    .filter((k) => k.startsWith("help.name."))
    .sort((a, b) => translations[a].localeCompare(translations[b], lang));
  return `<section id="glossary"><h2>${t.glossary}</h2><dl class="terms">${terms
    .map(
      (key) =>
        `<div><dt>${esc(translations[key])}</dt><dd>${esc(translations[key.replace(".name.", ".term.")])}</dd></div>`,
    )
    .join("")}</dl></section>`;
}
export function simulation({ lang, t }) {
  const x = t.extra;
  const money = new Intl.NumberFormat(lang, { style: "currency", currency: "EUR", maximumFractionDigits: 0 });
  return `<section class="simulator" id="simulation" data-left="${x.remaining}" data-over="${x.over}" data-budget="100000">
    <h2>${x.scenario}</h2><p>${x.simulation}</p>
    ${[50000, 40000, 45000].map((n, i) => `<label><input type="checkbox" value="${n}" ${i < 2 ? "checked" : ""}>${x.items[i]}<strong>${money.format(n)}</strong></label>`).join("")}
    <output aria-live="polite">${x.remaining} · ${money.format(10000)}</output></section>`;
}

// I passaggi restano nei capitoli, inclusi quelli condivisi da più aree.
export function instructions({ renderDoc, docUrl, chapter, lang, t, docs }, k) {
  const specialized = { ai: "ai", change: "change", continuity: "continuity" };
  const doc = specialized[k] ? docs.get(specialized[k]) : chapter(topics[k][0]);
  const html = renderDoc(doc);
  const links = [];
  const h3 = html.includes("<h3 ") && !specialized[k] && k !== "discovery";
  for (const [, level, id, title] of html.matchAll(/<h([23]) id="([^"]+)">(.*?) <a class="anchor"/g)) {
    if (h3 && level !== "3") continue;
    links.push(`<a href="${docUrl(doc.key)}#${id}">${title.replace(/<[^>]+>/g, "")} <span>↗</span></a>`);
  }
  const spans = { portfolio: [0, 2], finance: [2], risk: [0, 2], grc: [2, 3] };
  return `<section><h2>${t.extra.guide}${specialized[k] && lang === "en" ? " · IT" : ""}</h2><div class="rows">${links.slice(...(spans[k] ?? [0])).join("")}</div></section>`;
}
export function tasks({ lang, docUrl, HANDS, renderDoc, esc }) {
  return HANDS[lang]
    .map((d) => {
      const html = renderDoc(d);
      const entries = [...html.matchAll(/<p id="(step-\d+)"><strong>([^<]+)<\/strong>/g)];
      const heads = [...html.matchAll(/<h([234]) id="([^"]+)">(.*?) <a class="anchor"/g)];
      const link = (level, id, text) =>
        `<a data-filter-item class="task depth-${level}" href="${docUrl(d.key)}#${id}">${text.replace(/<[^>]+>/g, "")}</a>`;
      return `<section><h3><a href="${docUrl(d.key)}">${esc(d.title)}</a></h3>${heads
        .filter((m) => m[1] !== "2" || !entries.length)
        .map(([, level, id, text]) => link(level, id, text))
        .join("")}${entries.map(([, id, text]) => link(4, id, text)).join("")}</section>`;
    })
    .join("");
}
export function screens({ A, href }) {
  return Object.keys(A)
    .map(
      (k) =>
        `<a class="task" data-filter-item href="${href("manual/" + k)}">${A[k].name} <small>${manualSections[k].join(" · ")}</small></a>`,
    )
    .join("");
}
export function revisionLinks({ versions, REPO, t, button, links }) {
  return `<h2>${t.extra.versions}</h2><p>${t.extra.archive}</p>${links(...versions.slice(0, 10).map((tag) => button(REPO + "/tree/" + tag + "/docs", tag)), button(REPO + "/releases", t.news))}`;
}

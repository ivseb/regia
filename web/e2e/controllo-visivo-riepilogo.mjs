// Riepilogo del controllo visivo: legge test-results/controllo-visivo/dati/*.jsonl e scrive
// riepilogo.json e riepilogo.md raggruppati per componente (tipo + selettore sintetico: lo stesso
// componente che sbaglia in 30 pagine è UN difetto). Uso: node e2e/controllo-visivo-riepilogo.mjs
import { readdirSync, readFileSync, writeFileSync } from "node:fs";
import { join, resolve } from "node:path";

const cartella = resolve(import.meta.dirname, "..", "test-results", "controllo-visivo");
const dati = join(cartella, "dati");
const righe = readdirSync(dati)
  .filter((f) => f.endsWith(".jsonl"))
  .flatMap((f) =>
    readFileSync(join(dati, f), "utf8")
      .split("\n")
      .filter(Boolean)
      .map((l) => JSON.parse(l)),
  );
const pagine = righe.filter((r) => r._pagina);
const difetti = righe.filter((r) => !r._pagina);

const NOMI = {
  a: "testo schiacciato",
  b: "fuori schermo",
  c: "scorrimento orizzontale",
  d: "testo tagliato",
  e: "sovrapposizione",
  f: "bersaglio piccolo",
  g: "elenco stretto/opzione alta",
};
const gruppi = new Map();
for (const d of difetti) {
  const k = `${d.tipo}|${d.sel}`;
  if (!gruppi.has(k))
    gruppi.set(k, {
      tipo: d.tipo,
      nome: NOMI[d.tipo],
      selettore: d.sel,
      pagine: new Set(),
      larghezze: new Set(),
      utenti: new Set(),
      esempi: [],
      conteggio: 0,
      schermate: [],
    });
  const g = gruppi.get(k);
  g.conteggio++;
  g.pagine.add(d.pagina);
  g.larghezze.add(d.larghezza);
  g.utenti.add(d.utente);
  if (g.esempi.length < 4)
    g.esempi.push({
      pagina: d.pagina,
      larghezza: d.larghezza,
      utente: d.utente,
      testo: d.testo,
      dettaglio: d.dettaglio,
      aperto: d.aperto,
    });
  if (d.schermata && g.schermate.length < 3) g.schermate.push(d.schermata);
}
const elenco = [...gruppi.values()]
  .map((g) => ({ ...g, pagine: [...g.pagine], larghezze: [...g.larghezze], utenti: [...g.utenti] }))
  .sort((x, y) => x.tipo.localeCompare(y.tipo) || y.pagine.length - x.pagine.length);
const aperture = pagine.reduce((s, p) => s + p.aperture, 0);
const uniche = new Set(pagine.map((p) => p.pagina));
const riep = {
  pagineControllate: pagine.length,
  pagineDistinte: uniche.size,
  aperture,
  difettiGrezzi: difetti.length,
  componenti: elenco,
  esitiAnomali: pagine.filter((p) => p.esito !== "ok"),
};
writeFileSync(join(cartella, "riepilogo.json"), JSON.stringify(riep, null, 1));

let md = `# Controllo visivo\n\nPagine controllate (pagina × utente × larghezza): ${pagine.length} (${uniche.size} distinte). Aperture di controlli: ${aperture}. Segnalazioni grezze: ${difetti.length}, raggruppate in ${elenco.length} componenti.\n\n`;
for (const t of Object.keys(NOMI)) {
  const del = elenco.filter((g) => g.tipo === t);
  md += `## ${t}) ${NOMI[t]}: ${del.length} componenti\n\n`;
  for (const g of del) {
    md += `- \`${g.selettore}\` — ${g.conteggio} segnalazioni in ${g.pagine.length} pagine (larghezze ${g.larghezze.join("/")}; utenti ${g.utenti.join("/")})\n`;
    for (const e of g.esempi)
      md += `  - ${e.pagina} @${e.larghezza} ${e.utente}${e.aperto ? ` [aperto: ${e.aperto}]` : ""}: «${e.testo}» — ${e.dettaglio}\n`;
    if (g.schermate.length) md += `  - schermate: ${g.schermate.join(", ")}\n`;
  }
  md += "\n";
}
if (riep.esitiAnomali.length)
  md += `## Pagine con esito anomalo\n\n${riep.esitiAnomali.map((p) => `- ${p.pagina} @${p.larghezza} ${p.utente}: ${p.esito}`).join("\n")}\n`;
writeFileSync(join(cartella, "riepilogo.md"), md);
console.log(md.split("\n").slice(0, 3).join("\n"));

import { readFileSync } from "node:fs";
import { resolve } from "node:path";

// Percorsi statici del router, compresi quelli registrati con eaPage.
// I rimandi portano a pagine già incluse. Il consenso OAuth richiede parametri specifici.
const router = readFileSync(resolve(import.meta.dirname, "..", "src", "router.tsx"), "utf8");
const esclusi = new Set(["/", "/continuita", "/graduatoria", "/configurazione/percorso", "/autorizza"]);
const percorsi = router.matchAll(/(?:\bpath\s*:\s*|\beaPage\(\s*)["'](\/[^"'$]*)["']/g);
export const pagineStatiche = [...new Set(Array.from(percorsi, (m) => m[1]))].filter((p) => !esclusi.has(p)).sort();

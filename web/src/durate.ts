// Durate scritte a mano nel foglio ore (tempoApi.ts, Timesheet.tsx). Funzioni pure, senza import:
// si provano con node:test (web/test/durate.test.ts).
const HM = /^(\d+)\s*[h:]\s*(\d{1,2})\s*m?$/;
// Unità scritte a parole (difetti di interazione, seconda ondata): «2 ore», «1 ora e mezza», «45 min».
const ORE = "(?:h|hr|hrs|ora|ore|hour|hours)";
const MIN = "(?:m|min|mins|minuto|minuti|minute|minutes)";
const GIORNI = "(?:g|gg|giorno|giorni|d|day|days)";
const NUM = "(\\d+(?:[.,]\\d+)?)";
const ORE_E_MIN = new RegExp(
  `^${NUM}\\s*${ORE}\\.?(?:\\s*(?:e|and|,)?\\s*(\\d{1,2}|mezza|mezzo|half)\\s*(?:${MIN}\\.?)?)?$`,
);
const SOLO_MIN = new RegExp(`^(\\d+)\\s*${MIN}\\.?$`);
const SOLO_GIORNI = new RegExp(`^${NUM}\\s*${GIORNI}\\.?$`);
const num = (s: string) => parseFloat(s.replace(",", "."));

/**
 * Legge una durata: "1,5", "1h30", "1:30", "45m", "2h", "1g" come il server, e anche a parole:
 * "2 ore", "1 ora e mezza", "1 ora e 30", "mezz'ora", "45 min", "3 giorni". null = non valida.
 */
export function parseMinutes(s: string): number | null {
  const t = s
    .trim()
    .toLowerCase()
    .replace(/\s+/g, " ")
    .replace(/^un['’ ]\s*ora|^una ora/, "1 ora");
  if (t === "" || t === "0" || t === "-") return 0;
  if (/^\d+([.,]\d+)?$/.test(t)) return Math.round(num(t) * 60);
  if (/^mezz['’ ]?\s*ora$/.test(t)) return 30;
  let m = HM.exec(t);
  if (m) return Number(m[2]) < 60 ? Number(m[1]) * 60 + Number(m[2]) : null;
  m = ORE_E_MIN.exec(t);
  if (m) {
    const extra = m[2] === undefined ? 0 : /^(mezza|mezzo|half)$/.test(m[2]) ? 30 : Number(m[2]);
    if (extra >= 60) return null;
    return Math.round(num(m[1]) * 60) + extra;
  }
  m = SOLO_MIN.exec(t);
  if (m) return Number(m[1]);
  m = SOLO_GIORNI.exec(t);
  if (m) return Math.round(num(m[1]) * 8 * 60);
  return null;
}

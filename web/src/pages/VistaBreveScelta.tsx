// Vista breve della richiesta e del progetto (verifica di usabilità, G15): la preferenza e l'interruttore in
// testata. È il predefinito per chi non può modificare gli elementi; ognuno passa dall'una all'altra e la scelta
// resta salvata nel browser. Un link a una scheda precisa (?scheda=...) apre sempre la vista completa.
// Le viste stanno in VistaBreve.tsx, caricate solo quando servono.
import { useState } from "react";
import { useT } from "../i18n/react";

/** I tipi che hanno la vista breve. */
export const BRIEF_TYPES = ["business_request", "project"];

const STORE = "regia.scheda.vista";
type Pref = "breve" | "completa";

function readPref(): Pref | null {
  try {
    const v = localStorage.getItem(STORE);
    return v === "breve" || v === "completa" ? v : null;
  } catch {
    return null;
  }
}

/**
 * Chi pianifica: chi può modificare gli elementi (o ha tutti i permessi). Gli altri (sponsor, richiedente,
 * valutatori, lettori, auditor) si trovano davanti la vista breve finché non scelgono altrimenti.
 */
export function plans(perms: string[]): boolean {
  return perms.includes("*") || perms.includes("element.write");
}

/** La preferenza della persona: salvata nel browser, altrimenti decisa da cosa può fare. */
export function useBriefPref(perms: string[]): [boolean, (brief: boolean) => void] {
  const [pref, setPref] = useState<Pref | null>(readPref);
  const brief = pref ? pref === "breve" : !plans(perms);
  const set = (b: boolean) => {
    const v: Pref = b ? "breve" : "completa";
    try {
      localStorage.setItem(STORE, v);
    } catch {
      // senza archivio locale la scelta vale finché la pagina resta aperta
    }
    setPref(v);
  };
  return [brief, set];
}

/** I due pulsanti in testata: «Vista breve» e «Mostra tutto». */
export function BriefSwitch({ brief, onChange }: { brief: boolean; onChange: (brief: boolean) => void }) {
  const t = useT();
  const cls = (on: boolean) => `px-2.5 py-1 text-[12.5px] ${on ? "bg-fg text-bg" : "text-muted hover:text-fg"}`;
  return (
    <span role="group" aria-label={t("vistaBreve.switch")} className="flex border border-hair">
      <button type="button" aria-pressed={brief} className={cls(brief)} onClick={() => onChange(true)}>
        {t("vistaBreve.brief")}
      </button>
      <button type="button" aria-pressed={!brief} className={cls(!brief)} onClick={() => onChange(false)}>
        {t("vistaBreve.full")}
      </button>
    </span>
  );
}


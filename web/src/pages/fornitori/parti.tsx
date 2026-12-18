// Pezzi comuni di gestione, scheda dell'applicazione e portale del fornitore: lo stato di un
// affidamento in parole e le date «AAAA-MM-GG» nel giorno locale.
import type { Assignment } from "../../fornitoriApi";
import { giorno } from "../../fornitoriModel";
import { fmtDate } from "../../i18n/format";
import { useT } from "../../i18n/react";

/** «30/06/2027» (o «6/30/2027») da «2027-06-30», senza lo slittamento della mezzanotte UTC. */
export function giornoTesto(ymd: string | null | undefined): string {
  return fmtDate(ymd ? giorno(ymd) : null);
}

/** Lo stato dell'affidamento in parole: in corso fino al…, programmato, scaduto, revocato. */
export function statoTesto(t: ReturnType<typeof useT>, a: Assignment): string {
  switch (a.state) {
    case "active":
      return t("fornitori.state.active", { end: giornoTesto(a.ends_on) });
    case "scheduled":
      return t("fornitori.state.scheduled", { start: giornoTesto(a.starts_on), end: giornoTesto(a.ends_on) });
    case "expired":
      return t("fornitori.state.expired", { end: giornoTesto(a.ends_on) });
    case "revoked":
      return t("fornitori.state.revoked", { date: fmtDate(a.revoked_at), by: a.revoked_by ?? "—" });
  }
}

const TONE: Record<Assignment["state"], string> = {
  active: "text-ok",
  scheduled: "text-accent",
  expired: "text-muted",
  revoked: "text-muted",
};

export function StatoAffidamento({ a }: { a: Assignment }) {
  const t = useT();
  return <span className={`text-[12.5px] font-semibold ${TONE[a.state]}`}>{statoTesto(t, a)}</span>;
}

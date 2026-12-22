// Pezzi comuni della campagna di demand: stato, barra del plafond e testi delle date.
import { useT } from "../../i18n/react";
import type { Key } from "../../i18n/core";
import { moneyShort } from "../../lib/money";
import { date } from "../../components/ui";
import type { CampaignStage, CampaignStatus, Scadenza } from "../../api/campagnaApi";

const STATI: Record<CampaignStatus, Key> = {
  draft: "campaign.stato.draft",
  open: "campaign.stato.open",
  closed: "campaign.stato.closed",
};

/** Lo stato della campagna come etichetta (il colore non è l'unico segno: c'è sempre il testo). */
export function StatusChip({ status }: { status: CampaignStatus }) {
  const t = useT();
  const tone =
    status === "open"
      ? "border-accent text-accent"
      : status === "closed"
        ? "border-hair text-muted"
        : "border-hair text-fg";
  return (
    <span className={`inline-block border px-1.5 text-[11.5px] font-semibold ${tone}`} data-testid="stato-campagna">
      {t(STATI[status])}
    </span>
  );
}

/** Quanto del plafond è impegnato: la barra e le due cifre. Oltre il plafond la barra diventa rossa e lo dice il testo. */
export function CeilingBar({ envelope, used }: { envelope: number | null; used: number }) {
  const t = useT();
  if (envelope == null) {
    return (
      <p className="m-0 text-[12.5px] text-muted">
        {t("campaign.plafond.nessuno")} · {t("campaign.plafond.impegnato", { used: moneyShort(used) })}
      </p>
    );
  }
  const over = used > envelope;
  const w = envelope > 0 ? Math.min(100, Math.round((used / envelope) * 100)) : 100;
  const label = t("campaign.plafond.di", { used: moneyShort(used), envelope: moneyShort(envelope) });
  return (
    <div className="flex min-w-0 flex-col gap-1" data-testid="barra-plafond">
      <div className="h-1.5 w-full bg-hair" role="img" aria-label={label}>
        <div className={`h-full ${over ? "bg-danger" : "bg-accent"}`} style={{ width: `${w}%` }} />
      </div>
      <p className={`m-0 text-[12.5px] tabular ${over ? "font-semibold text-danger" : "text-muted"}`}>
        {label}
        {over ? ` · ${t("campaign.plafond.beyond", { over: moneyShort(used - envelope) })}` : ""}
      </p>
    </div>
  );
}

/** «dal 1 ott al 31 ott», o solo la data che c'è. */
export function intervallo(t: ReturnType<typeof useT>, f: Pick<CampaignStage, "starts_on" | "ends_on">): string {
  if (f.starts_on && f.ends_on) return t("campaign.fase.dal", { from: date(f.starts_on), to: date(f.ends_on) });
  if (f.starts_on) return t("campaign.fase.daSolo", { from: date(f.starts_on) });
  if (f.ends_on) return t("campaign.fase.fino", { to: date(f.ends_on) });
  return t("campaign.fase.noDates");
}

/** Lo stato di una scadenza, in parole: «Superata da 3 giorni, 2 richieste incomplete». */
export function deadlineStatus(t: ReturnType<typeof useT>, s: Scadenza): string {
  if (s.status === "late") return t("campaign.scad.late", { days: s.days_late, count: s.incomplete });
  if (s.status === "met") return t("campaign.scad.met");
  return s.incomplete > 0
    ? t("campaign.scad.upcomingIncomplete", { count: s.incomplete })
    : t("campaign.scad.upcoming");
}

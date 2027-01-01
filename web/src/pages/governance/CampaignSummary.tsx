import { Link } from "@tanstack/react-router";
import type { RankCampaign, RankItem } from "../../api";
import { Numero } from "../../components/tidy";
import { euro } from "../../components/ui";
import { useT } from "../../i18n/react";
import { moneyExact } from "../../lib/money";

// Con una campagna aperta o chiusa chi entra lo decide la gara: il Portafoglio ne riporta l'esito e non ha una linea di
// taglio sua, che sommerebbe le stime su un altro importo e direbbe il contrario.

/** Il riquadro in testa: quale campagna decide, quanto c'è da dividere e quanto resta. */
export function CampaignSummary({ c }: { c: RankCampaign }) {
  const t = useT();
  const open = c.status === "open";
  return (
    <section
      aria-label={c.title}
      data-testid="portafoglio-campagna"
      className="flex min-w-0 flex-1 basis-[34rem] flex-col gap-2 max-sm:basis-full"
    >
      <p className="m-0">
        <span className="font-semibold">
          {t(open ? "work.cabina.race.decides" : "work.cabina.race.decided", { campaign: c.title })}
        </span>{" "}
        {open && <span className="text-muted">{t("work.cabina.race.provisional")}</span>}
      </p>
      <dl className="m-0 flex flex-wrap items-end gap-x-6 gap-y-2">
        {c.envelope_cents != null && (
          <Numero
            label={c.fund ? t("work.cabina.race.fund", { fund: c.fund }) : t("work.cabina.race.envelope")}
            value={<span title={moneyExact(c.envelope_cents)}>{euro(c.envelope_cents)}</span>}
          />
        )}
        <Numero
          label={t("work.cabina.race.inside", { count: c.inside_count })}
          value={<span title={moneyExact(c.inside_cents)}>{euro(c.inside_cents)}</span>}
        />
        {c.remaining_cents != null && (
          <Numero
            label={t("work.cabina.race.left")}
            value={<span title={moneyExact(c.remaining_cents)}>{euro(c.remaining_cents)}</span>}
            tone={c.remaining_cents < 0 ? "danger" : undefined}
          />
        )}
        {c.over_count > 0 && <Numero label={t("work.cabina.race.overCount")} value={c.over_count} tone="flag" />}
        {c.not_now_count > 0 && <Numero label={t("work.cabina.race.notNow")} value={c.not_now_count} />}
      </dl>
      <Link to="/campaigns/$id" params={{ id: c.id }} className="self-start text-accent underline max-md:py-2.5">
        {t("work.cabina.race.open")}
      </Link>
    </section>
  );
}

/** La richiesta ottiene qualcosa dalla campagna. */
export const raceInside = (it: RankItem) => it.race?.outcome === "inside";

/** L'esito di una richiesta, breve: l'importo che ottiene, o perché non lo ottiene qui. */
export function RaceCell({ it }: { it: RankItem }) {
  const t = useT();
  const r = it.race;
  if (!r) return <span className="text-muted">{t("work.cabina.race.out")}</span>;
  if (r.outcome === "paid")
    return <span className="text-muted">{t("work.cabina.race.paid", { who: r.paid_by ?? "" })}</span>;
  if (r.outcome === "not_now")
    return (
      <span className="font-semibold" title={r.note}>
        {t("work.cabina.race.notNow")}
      </span>
    );
  const less = r.amount_cents < r.asked_cents;
  return (
    <span title={r.note}>
      <span className={`font-semibold tabular ${r.outcome === "over" ? "text-flag" : ""}`}>
        {moneyExact(r.amount_cents)}
      </span>
      {less && (
        <span className="text-muted tabular"> {t("work.cabina.race.of", { asked: moneyExact(r.asked_cents) })}</span>
      )}
      {r.outcome === "over" && <span className="text-flag"> · {t("work.cabina.race.over")}</span>}
    </span>
  );
}

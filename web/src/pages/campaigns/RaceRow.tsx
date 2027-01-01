import { useState } from "react";
import { Link } from "@tanstack/react-router";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { campagnaApi, type InventoryEntry } from "../../api/campagnaApi";
import { BelowMinimum, EstimateLine } from "../../components/EstimateLine";
import { MoneyInput } from "../../components/MoneyInput";
import { ErrorNote } from "../../components/ui";
import type { Key } from "../../i18n/core";
import { useT } from "../../i18n/react";
import { amountText, moneyExact, parseAmount } from "../../lib/money";
import { useStateName } from "../../lib/stateLabels";

export const CENSUS_GRID = "md:grid md:grid-cols-[2rem_minmax(0,1fr)_8rem_9.5rem_5.5rem] md:items-center md:gap-x-4";

const SOURCE: Record<InventoryEntry["amount_source"], Key> = {
  approved_budget: "campaign.census.budgetSource",
  written_budget: "campaign.census.writtenSource",
  estimate_high: "campaign.census.estimateSource",
  none: "campaign.census.sourceNone",
};

/** Una richiesta in gara: quanto chiede, quanto si propone di darle e, se è meno, che cosa resta fuori. */
export function RaceRow({ it, campaign, editable }: { it: InventoryEntry; campaign: string; editable: boolean }) {
  const t = useT();
  const stateName = useStateName();
  const qc = useQueryClient();
  const [amount, setAmount] = useState(amountText(it.amount_cents));
  const [later, setLater] = useState(amountText(it.later_cents));
  const [note, setNote] = useState(it.note);
  const save = useMutation({
    mutationFn: (p: { amount_cents: number; later_cents: number; note: string }) =>
      campagnaApi.propose(campaign, it.id, p),
    onSuccess: (census) => {
      const now = census.items.find((x) => x.id === it.id);
      if (now) {
        setAmount(amountText(now.amount_cents));
        setLater(amountText(now.later_cents));
      }
      qc.setQueryData(["campagne", campaign, "censimento"], census);
      void qc.invalidateQueries({ queryKey: ["campagne", campaign], exact: true });
    },
  });
  // Si salva uscendo dal campo: la linea si sposta mentre si discute, senza un pulsante per riga.
  const commit = () => {
    const amount_cents = parseAmount(amount);
    const later_cents = it.later_asked_cents ? parseAmount(later) : 0;
    if (amount_cents == null || later_cents == null) return;
    if (amount_cents === it.amount_cents && later_cents === it.later_cents && note.trim() === it.note) return;
    // Portando a zero quest'anno cadono anche i successivi, a meno che non li si sia appena scritti.
    const dropped = amount_cents === 0 && it.amount_cents > 0 && later_cents === it.later_cents;
    save.mutate({ amount_cents, later_cents: dropped ? 0 : later_cents, note: note.trim() });
  };
  const canPropose = editable && !it.decided && it.amount_source !== "none";
  const less = it.amount_cents < it.asked_cents || it.later_cents < it.later_asked_cents;
  const outcome = it.not_now ? "notNow" : it.inside ? "insideTag" : "beyondTag";
  const group = [it.group_label, it.subgroup_label].filter(Boolean).join(" / ");
  return (
    <li
      data-testid="riga-censimento"
      data-inside={it.inside ? "si" : "no"}
      data-title={it.title}
      className={`flex flex-col gap-1.5 border-b border-hair py-2.5 ${CENSUS_GRID} ${it.inside ? "" : "bg-side"}`}
    >
      <span className="tabular text-[13px] text-muted">
        <span className="md:hidden">{t("campaign.census.posizione", { n: it.position })}</span>
        <span className="hidden md:inline">{it.position}</span>
      </span>
      <span className="flex min-w-0 flex-col">
        <Link to="/e/$key" params={{ key: it.key }} className="font-semibold break-words text-accent">
          {it.title}
        </Link>
        <span className="text-[12.5px] text-muted">
          {[it.key, it.mandatory ? t("campaign.census.obbligatoria") : "", stateName(it.state), group]
            .filter(Boolean)
            .join(" · ")}
        </span>
        <span className="text-[12.5px] text-muted">
          <EstimateLine e={it} />
        </span>
        {it.later_asked_cents > 0 &&
          (canPropose ? (
            <label className="mt-1 flex flex-wrap items-center gap-2 text-[13px]">
              {t("campaign.census.later")}
              <MoneyInput
                className="w-32"
                aria-label={t("campaign.census.laterOf", { title: it.title })}
                value={later}
                onValue={setLater}
                onBlur={commit}
              />
            </label>
          ) : (
            <span className="text-[13px]">
              {t("campaign.census.later")} {moneyExact(it.later_cents)}
            </span>
          ))}
      </span>
      <span className="flex flex-col md:items-end">
        <span className="tabular">
          <span className="text-[13px] text-muted md:hidden">{t("campaign.census.asked")} </span>
          {it.amount_source === "none" ? "—" : moneyExact(it.asked_cents)}
        </span>
        <span className={`text-[12px] ${it.amount_source === "none" ? "font-semibold text-flag" : "text-muted"}`}>
          {t(SOURCE[it.amount_source])}
        </span>
      </span>
      <span className="flex flex-wrap items-center gap-2 md:justify-end">
        <span className="text-[13px] text-muted md:hidden">{t("campaign.census.proposal")}</span>
        {canPropose ? (
          <MoneyInput
            className="w-32"
            aria-label={t("campaign.census.proposalOf", { title: it.title })}
            value={amount}
            onValue={setAmount}
            onBlur={commit}
          />
        ) : (
          <strong className="tabular">{it.amount_source === "none" ? "—" : moneyExact(it.amount_cents)}</strong>
        )}
      </span>
      <strong className={it.not_now ? "text-muted" : it.inside ? "text-ok" : "text-danger"}>
        {t(`campaign.census.${outcome}`)}
      </strong>
      {it.below_min && (
        <span className="text-[13px] md:col-span-4 md:col-start-2">
          <BelowMinimum e={it} />
        </span>
      )}
      {less &&
        (canPropose ? (
          <label className="flex flex-wrap items-center gap-2 text-[13.5px] md:col-span-4 md:col-start-2">
            <span className="text-muted">{t(it.not_now ? "campaign.census.whyNot" : "campaign.census.leftOut")}</span>
            <input
              className="field min-w-0 flex-1 basis-56"
              maxLength={500}
              value={note}
              onChange={(e) => setNote(e.target.value)}
              onBlur={commit}
            />
          </label>
        ) : (
          it.note && (
            <span className="text-[13.5px] md:col-span-4 md:col-start-2">
              <span className="text-muted">
                {t(it.not_now ? "campaign.census.whyNot" : "campaign.census.leftOut")}:
              </span>{" "}
              {it.note}
            </span>
          )
        ))}
      {save.error && (
        <span className="md:col-span-4 md:col-start-2">
          <ErrorNote error={save.error} />
        </span>
      )}
    </li>
  );
}

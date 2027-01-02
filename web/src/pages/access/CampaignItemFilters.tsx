import { useNavigate, useSearch } from "@tanstack/react-router";
import { OPEN_OUTCOMES, type Campaign } from "../../api/accessApi";
import { Select } from "../../components/select";
import { useT } from "../../i18n/react";
import { useAddressText } from "../../lib/useAddressText";
import type { CampaignSearch } from "../../routeSearch";
import { decisionParam, itemFilter } from "./campaignItems";

/** I filtri delle voci stanno nell'indirizzo: tornando da una persona l'elenco è come lo si era lasciato. */
export function useCampaignFilter(c: Campaign) {
  const search = useSearch({ strict: false }) as CampaignSearch;
  const navigate = useNavigate();
  const set = (p: Partial<CampaignSearch>) =>
    void navigate({
      to: "/settings/access-reviews/$number",
      params: { number: String(c.number) },
      search: (s: CampaignSearch) => ({ ...s, ...p }),
      replace: true,
      resetScroll: false,
    });
  return { filter: itemFilter(search, c.status === "open"), set };
}

export function CampaignItemFilters({ c }: { c: Campaign }) {
  const t = useT();
  const { filter: f, set } = useCampaignFilter(c);
  const [text, setText] = useAddressText(f.q ?? "", (q) => set({ q: q || undefined }));
  const unassigned = f.reviewer === "none";
  return (
    <div className="flex flex-wrap gap-2">
      <input
        className="field min-w-0 flex-1"
        type="search"
        aria-label={t("access.items.search")}
        placeholder={t("access.items.search")}
        value={text}
        onChange={(e) => setText(e.target.value)}
      />
      <Select
        className="field w-44"
        aria-label={t("access.items.decision")}
        value={f.decision ?? ""}
        onChange={(e) => set({ decision: decisionParam(e.target.value, c.status === "open") })}
      >
        <option value="">{t("access.items.allDecisions")}</option>
        <option value="pending">{t("access.decision.pending")}</option>
        <option value="keep">{t("access.decision.keep")}</option>
        <option value="revoke">{t("access.decision.revoke")}</option>
      </Select>
      <Select
        className="field w-48"
        aria-label={t("access.items.outcome")}
        value={f.outcome ?? ""}
        onChange={(e) => set({ applied: e.target.value || undefined })}
      >
        <option value="">{t("access.items.allOutcomes")}</option>
        <option value="open">{t("access.items.openOutcomes")}</option>
        {OPEN_OUTCOMES.map((o) => (
          <option key={o} value={o}>
            {t(`access.outcome.${o}`)}
          </option>
        ))}
      </Select>
      {/* Acceso resta in vista anche quando tutte le voci hanno un revisore: altrimenti non si potrebbe togliere. */}
      {c.can_manage && (c.counts.unassigned > 0 || unassigned) && (
        <button
          type="button"
          className="btn py-1 aria-pressed:border-accent aria-pressed:bg-sel"
          aria-pressed={unassigned}
          onClick={() => set({ reviewer: unassigned ? undefined : "none" })}
        >
          {t("access.items.unassigned", { count: c.counts.unassigned })}
        </button>
      )}
    </div>
  );
}

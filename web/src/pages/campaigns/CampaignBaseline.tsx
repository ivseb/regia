import { useState } from "react";
import { Link } from "@tanstack/react-router";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useT } from "../../i18n/react";
import { fmtDateTime } from "../../i18n/format";
import { moneyExact, moneyShort } from "../../lib/money";
import { ErrorNote, Loading, SectionTitle, useSingleSubmission } from "../../components/ui";
import { campagnaApi, type Baseline, type CampagnaPagina } from "../../api/campagnaApi";

// Baseline: le fotografie del censimento con data e autore. Sono immutabili: se ne scrive una nuova, la vecchia resta.

export function CampaignBaseline({ c }: { c: CampagnaPagina }) {
  const t = useT();
  const qc = useQueryClient();
  const q = useQuery({ queryKey: ["campagne", c.id, "baseline"], queryFn: () => campagnaApi.baselines(c.id) });
  const [open, setOpen] = useState<string | null>(null);
  const [note, setNote] = useState("");
  const take = useSingleSubmission({
    mutationFn: () => campagnaApi.takeBaseline(c.id, note),
    onSuccess: async (b) => {
      setNote("");
      setOpen(b.id);
      await qc.invalidateQueries({ queryKey: ["campagne", c.id] });
    },
  });
  // In bozza non se ne può scrivere nessuna: la sezione arriva con la campagna aperta.
  if (c.status === "draft" && !q.data?.items.length) return null;
  return (
    <section className="flex flex-col gap-3" aria-label={t("campaign.base.titolo")}>
      <SectionTitle>{t("campaign.base.titolo")}</SectionTitle>
      <p className="m-0 max-w-3xl text-[13px] text-muted">{t("campaign.base.aiuto")}</p>
      {q.isLoading && <Loading />}
      {q.error && <ErrorNote error={q.error} />}
      {q.data && q.data.items.length === 0 && (
        <p className="m-0 text-[13.5px] text-muted">
          {t(
            c.status === "closed"
              ? "campaign.base.nessuna"
              : c.can_manage
                ? "campaign.base.noneOpen"
                : "campaign.base.noneWait",
          )}
        </p>
      )}
      {q.data && q.data.items.length > 0 && (
        <ul className="m-0 flex list-none flex-col gap-2 p-0" data-testid="elenco-baseline">
          {q.data.items.map((b) => (
            <li key={b.id} className="flex flex-col gap-2 border border-hair p-3">
              <div className="flex flex-wrap items-baseline gap-x-4 gap-y-1">
                <span className="font-semibold">{fmtDateTime(b.taken_at)}</span>
                <span className="text-[12.5px] text-muted">
                  {b.taken_by ? t("campaign.base.da", { name: b.taken_by }) : ""}
                </span>
                <span className="tabular text-[13px]">
                  {t("campaign.base.sintesi", {
                    items: b.items,
                    inside: b.inside_items,
                    total: moneyShort(b.total_cents),
                  })}
                </span>
                <button
                  className="btn ml-auto px-2 py-0.5"
                  aria-expanded={open === b.id}
                  onClick={() => setOpen(open === b.id ? null : b.id)}
                >
                  {open === b.id ? t("campaign.base.hide") : t("campaign.base.dettaglio")}
                </button>
              </div>
              {b.note && <p className="m-0 text-[13px] break-words text-muted">{b.note}</p>}
              {open === b.id && <Dettaglio campaign={c.id} b={b} />}
            </li>
          ))}
        </ul>
      )}
      {c.can_manage && c.status !== "draft" && (
        <form
          className="flex flex-col gap-3 border border-hair p-3"
          aria-label={t("campaign.base.nuova")}
          onSubmit={(e) => {
            e.preventDefault();
            take.mutate();
          }}
          data-testid="form-baseline"
        >
          <label className="flex max-w-xl flex-col gap-1">
            <span className="label text-muted">{t("campaign.base.nota")}</span>
            <input className="field" maxLength={2000} value={note} onChange={(e) => setNote(e.target.value)} />
          </label>
          <ErrorNote error={take.error} />
          <div>
            <button className="btn" disabled={take.isPending}>
              {t("campaign.base.scrivi")}
            </button>
          </div>
        </form>
      )}
    </section>
  );
}

/** Le righe di una fotografia, in sola lettura. */
function Dettaglio({ campaign, b }: { campaign: string; b: Baseline }) {
  const t = useT();
  const q = useQuery({
    queryKey: ["campagne", campaign, "baseline", b.id],
    queryFn: () => campagnaApi.baseline(campaign, b.id),
  });
  if (q.isLoading) return <Loading />;
  if (q.error) return <ErrorNote error={q.error} />;
  const rows = q.data?.rows ?? [];
  return (
    <ol
      className="m-0 flex list-none flex-col gap-1.5 p-0"
      data-testid="righe-baseline"
      aria-label={t("campaign.base.righe")}
    >
      {rows.map((r) => (
        <li
          key={r.element_id}
          className="flex flex-wrap items-baseline gap-x-3 gap-y-0.5 border border-hair p-2 text-[13px]"
        >
          <span className="tabular w-6 text-muted">{r.rank}</span>
          {!r.restricted && (
            <Link to="/e/$key" params={{ key: r.key }} className="font-mono text-[12px]">
              {r.key}
            </Link>
          )}
          <span className={`min-w-0 flex-1 break-words ${r.restricted ? "text-muted" : ""}`}>
            {r.restricted ? t("projects.restricted") : r.title}
            {r.note && <span className="block text-muted">{r.note}</span>}
          </span>
          <span className="text-[12px] text-muted">
            {[r.group_label, r.subgroup_label].filter(Boolean).join(" / ")}
          </span>
          <span className="tabular" title={moneyExact(r.amount_cents)}>
            {r.amount_source === "none" ? "—" : moneyShort(r.amount_cents)}
            {r.amount_cents < r.asked_cents && ` ${t("campaign.base.ofAsked", { asked: moneyShort(r.asked_cents) })}`}
          </span>
          <span
            className={`border px-1.5 text-[11.5px] font-semibold ${r.inside ? "border-accent text-accent" : r.asked_cents > 0 && !r.amount_cents ? "border-hair text-muted" : "border-danger text-danger"}`}
          >
            {t(
              r.inside
                ? "campaign.census.insideTag"
                : r.asked_cents > 0 && !r.amount_cents
                  ? "campaign.census.notNow"
                  : "campaign.census.beyondTag",
            )}
          </span>
        </li>
      ))}
    </ol>
  );
}

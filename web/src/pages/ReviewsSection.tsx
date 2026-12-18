import { Select } from "../select";
import { useState } from "react";
import { Link, useNavigate } from "@tanstack/react-router";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { reviewsApi } from "../reviewsApi";
import type { ReviewScope } from "../api";
import { ErrorNote, SectionTitle, useInvioUnico } from "../ui";
import { Due, Outcome } from "./Reviews";
import { useT } from "../i18n/react";
import { ModuleChip } from "../moduleIcon";
import { PrenotaProssima } from "./agenda/AgendaElemento";

// Sezione «Valutazioni» nel dettaglio della richiesta e dell'impatto (piano, passo 4), del progetto e
// del work package (docs/sviluppo/valutazioni-progetto.md): valutazioni aperte dalle regole o a mano,
// con team, ambito, fase, scadenza ed esito.

/** Elemento su cui sta la sezione: richiesta o impatto, progetto o work package. */
export type ReviewsOn = "request" | "impact" | "project" | "work_package";

export default function ReviewsSection({ refKey, on }: { refKey: string; on: ReviewsOn }) {
  const isImpact = on === "impact";
  const isProject = on === "project";
  const t = useT();
  const qc = useQueryClient();
  const navigate = useNavigate();
  const list = useQuery({ queryKey: ["reviews", "element", refKey], queryFn: () => reviewsApi.forElement(refKey) });
  const [opening, setOpening] = useState(false);
  const [type, setType] = useState("");
  const [impact, setImpact] = useState("");
  const open = useInvioUnico({
    mutationFn: () => reviewsApi.open(refKey, type, impact || undefined),
    onSuccess: (v) => {
      qc.invalidateQueries({ queryKey: ["reviews"] });
      qc.invalidateQueries({ queryKey: ["element", refKey] });
      navigate({ to: "/valutazioni/$key", params: { key: v.review.key } });
    },
  });
  const data = list.data;
  const [openOnly, setOpenOnly] = useState(false);
  const items = (data?.items ?? []).filter((r) => !r.superseded);
  const pending = items.filter((r) => r.dispute_open || (r.stage !== "concluded" && r.stage !== "cancelled"));
  const filterable = pending.length > 0 && pending.length < items.length;
  const shown = openOnly && filterable ? pending : items;
  const f = data?.facts ?? {};
  const chosen = data?.types.find((x) => x.key === type);
  const n = (k: string) => Number(f[k] ?? 0);
  return (
    <section className="flex flex-col gap-2" aria-label={t("lavoro.reviewssection.title")}>
      <SectionTitle
        aside={
          data && data.types.length > 0 && !opening ? (
            <button className="text-[12px] text-accent underline" onClick={() => setOpening(true)}>
              {t("lavoro.reviewssection.openOne")}
            </button>
          ) : undefined
        }
      >
        <ModuleChip module="grc" size="sm" className="mr-1.5 align-middle" />
        {t("lavoro.reviewssection.title")}
      </SectionTitle>
      <ErrorNote error={list.error} />
      {data && (
        <p className="m-0 flex flex-wrap gap-x-3 text-[12.5px] text-muted tabular">
          <span>{t("lavoro.reviewssection.total", { n: n("valutazioni") })}</span>
          <span>{t("lavoro.reviewssection.open", { n: n("valutazioni_aperte") })}</span>
          {n("valutazioni_obbligatorie_aperte") > 0 && (
            <span className="text-fg">
              {t("lavoro.reviewssection.mandatoryOpen", { n: n("valutazioni_obbligatorie_aperte") })}
            </span>
          )}
          {n("valutazioni_in_ritardo") > 0 && (
            <span className="font-semibold text-danger">
              {t("lavoro.reviewssection.late", { n: n("valutazioni_in_ritardo") })}
            </span>
          )}
          {n("valutazioni_non_favorevoli") > 0 && (
            <span className="font-semibold text-danger">
              {t("lavoro.reviewssection.unfavorable", { n: n("valutazioni_non_favorevoli") })}
            </span>
          )}
          {n("prescrizioni") > 0 && <span>{t("lavoro.reviewssection.prescriptions", { n: n("prescrizioni") })}</span>}
          {isProject && n("valutazioni_progetto_obbligatorie_aperte") > 0 && (
            <span>
              {t("valutazioni.progetto.section.projectOpen", { n: n("valutazioni_progetto_obbligatorie_aperte") })}
            </span>
          )}
          {isProject && n("valutazioni_work_package_obbligatorie_aperte") > 0 && (
            <span>
              {t("valutazioni.progetto.section.wpOpen", { n: n("valutazioni_work_package_obbligatorie_aperte") })}
            </span>
          )}
        </p>
      )}
      {data && items.length === 0 && <p className="m-0 text-[12.5px] text-muted">{t(NONE[on])}</p>}
      {filterable && (
        <label className="flex items-center gap-2 text-[13px]">
          <input type="checkbox" checked={openOnly} onChange={(e) => setOpenOnly(e.target.checked)} />
          {t("lavoro.disaccordo.aperte", { n: pending.length })}
        </label>
      )}
      {items.length > 0 && (
        <ul className="m-0 list-none p-0">
          {shown.map((r) => (
            <li key={r.id} className="border-b border-hair">
              <Link
                to="/valutazioni/$key"
                params={{ key: r.key }}
                className="flex flex-col gap-0.5 py-2 text-fg no-underline hover:bg-sel/50"
              >
                <span className="flex flex-wrap items-baseline justify-between gap-x-3 gap-y-1">
                  <span className="min-w-0 break-words">
                    <span className="font-mono text-[12px] text-accent">{r.key}</span>{" "}
                    <span className="font-semibold">{r.type_name}</span>
                    {r.mandatory && <span className="text-muted"> {t("lavoro.reviewssection.mandatory")}</span>}
                  </span>
                  <span className="shrink-0 text-[12.5px]">
                    {r.outcome_label ? (
                      <Outcome label={r.outcome_label} polarity={r.outcome_polarity} />
                    ) : (
                      <Due due={r.due_on} late={r.late_days} paused={r.paused} stage={r.stage} />
                    )}
                  </span>
                </span>
                <span className="flex flex-wrap justify-between gap-x-3 gap-y-1 text-[12.5px] text-muted">
                  <span className="min-w-0 break-words">
                    {r.scope === "impact" || r.scope === "work_package"
                      ? (r.application ?? r.impact_key)
                      : t(
                          r.scope === "project"
                            ? "valutazioni.progetto.section.wholeProject"
                            : "lavoro.reviewssection.wholeRequest",
                        )}{" "}
                    · {r.team}
                  </span>
                  {r.dispute_open ? (
                    <strong className="text-flag" data-testid="esito-contestato">
                      {t("lavoro.disaccordo.inAttesa")}
                    </strong>
                  ) : (
                    <span className="shrink-0">{r.state}</span>
                  )}
                </span>
              </Link>
            </li>
          ))}
        </ul>
      )}
      {/* Una valutazione aperta il cui team è un organo: la sua prossima finestra si prenota qui (P14). */}
      {[...new Set(items.filter((r) => r.stage !== "concluded" && r.stage !== "cancelled").map((r) => r.team))].map(
        (n) => (
          <PrenotaProssima key={n} refKey={refKey} organo={n} />
        ),
      )}
      {opening && data && (
        <form
          className="flex flex-col gap-2 border-l-2 border-accent pl-3"
          onSubmit={(e) => {
            e.preventDefault();
            open.mutate();
          }}
        >
          <label className="flex flex-col gap-1">
            <span className="label">{t("lavoro.reviewssection.reviewType")}</span>
            <Select className="field" value={type} onChange={(e) => setType(e.target.value)} required>
              <option value="">{t("lavoro.reviewssection.choose")}</option>
              {data.types.map((x) => (
                <option key={x.key} value={x.key}>
                  {x.name} · {x.team} ({t(PER[x.scope])})
                </option>
              ))}
            </Select>
          </label>
          {((chosen?.scope === "impact" && !isImpact) || (chosen?.scope === "work_package" && isProject)) && (
            <label className="flex flex-col gap-1">
              <span className="label">
                {t(isProject ? "valutazioni.progetto.section.workPackage" : "lavoro.reviewssection.application")}
              </span>
              <Select className="field" value={impact} onChange={(e) => setImpact(e.target.value)} required>
                <option value="">
                  {t(isProject ? "valutazioni.progetto.section.chooseWp" : "lavoro.reviewssection.chooseImpact")}
                </option>
                {data.impacts.map((i) => (
                  <option key={i.id} value={i.key}>
                    {i.application} ({i.key})
                  </option>
                ))}
              </Select>
            </label>
          )}
          <div className="flex gap-2">
            <button className="btn btn-primary" disabled={!type || open.isPending}>
              {t("lavoro.reviewssection.openAction")}
            </button>
            <button type="button" className="btn" onClick={() => setOpening(false)}>
              {t("lavoro.reviewssection.cancel")}
            </button>
          </div>
          <ErrorNote error={open.error} />
        </form>
      )}
    </section>
  );
}

const NONE = {
  request: "lavoro.reviewssection.none",
  impact: "lavoro.reviewssection.noneImpact",
  project: "valutazioni.progetto.section.noneProject",
  work_package: "valutazioni.progetto.section.noneWp",
} as const satisfies Record<ReviewsOn, string>;

const PER = {
  request: "lavoro.reviewssection.perRequest",
  impact: "lavoro.reviewssection.perApplication",
  project: "valutazioni.progetto.section.perProject",
  work_package: "valutazioni.progetto.section.perWp",
} as const satisfies Record<ReviewScope, string>;

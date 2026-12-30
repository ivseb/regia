import { Select } from "../../components/select";
import { useState } from "react";
import { Link, useNavigate } from "@tanstack/react-router";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { reviewsApi } from "../../api/reviewsApi";
import type { ReviewScope } from "../../api";
import { ErrorNote, SectionTitle, useSingleSubmission } from "../../components/ui";
import { Due, Outcome } from "./Reviews";
import { useT } from "../../i18n/react";
import { ModuleChip } from "../../components/moduleIcon";
import { BookNext } from "../agenda/ItemAgenda";

// Sezione «Valutazioni» nel dettaglio della richiesta e dell'impatto (piano, passo 4), del progetto e
// del work package (docs/development/project-assessments.md): valutazioni aperte dalle regole o a mano,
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
  const open = useSingleSubmission({
    mutationFn: () => reviewsApi.open(refKey, type, impact || undefined),
    onSuccess: (v) => {
      qc.invalidateQueries({ queryKey: ["reviews"] });
      qc.invalidateQueries({ queryKey: ["element", refKey] });
      navigate({ to: "/assessments/$key", params: { key: v.review.key } });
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
    <section className="flex flex-col gap-2" aria-label={t("work.reviewssection.title")}>
      <SectionTitle
        aside={
          data && data.types.length > 0 && !opening ? (
            <button className="text-[12px] text-accent underline" onClick={() => setOpening(true)}>
              {t("work.reviewssection.openOne")}
            </button>
          ) : undefined
        }
      >
        <ModuleChip module="grc" size="sm" className="mr-1.5 align-middle" />
        {t("work.reviewssection.title")}
      </SectionTitle>
      <ErrorNote error={list.error} />
      {items.length > 0 && (
        <p className="m-0 flex flex-wrap gap-x-3 text-[12.5px] text-muted tabular">
          <span>{t("work.reviewssection.total", { n: n("assessments") })}</span>
          <span>{t("work.reviewssection.open", { n: n("open_assessments") })}</span>
          {n("open_mandatory_assessments") > 0 && (
            <span className="text-fg">
              {t("work.reviewssection.mandatoryOpen", { n: n("open_mandatory_assessments") })}
            </span>
          )}
          {n("late_assessments") > 0 && (
            <span className="font-semibold text-danger">
              {t("work.reviewssection.late", { n: n("late_assessments") })}
            </span>
          )}
          {n("unfavorable_assessments") > 0 && (
            <span className="font-semibold text-danger">
              {t("work.reviewssection.unfavorable", { n: n("unfavorable_assessments") })}
            </span>
          )}
          {n("directives") > 0 && <span>{t("work.reviewssection.prescriptions", { n: n("directives") })}</span>}
          {isProject && n("open_mandatory_project_assessments") > 0 && (
            <span>{t("assessments.progetto.section.projectOpen", { n: n("open_mandatory_project_assessments") })}</span>
          )}
          {isProject && n("open_mandatory_work_package_assessments") > 0 && (
            <span>{t("assessments.progetto.section.wpOpen", { n: n("open_mandatory_work_package_assessments") })}</span>
          )}
        </p>
      )}
      {/* A chi può aprirne una basta il comando nel titolo. */}
      {data && items.length === 0 && data.types.length === 0 && (
        <p className="m-0 text-[12.5px] text-muted">{t(NONE[on])}</p>
      )}
      {filterable && (
        <label className="flex items-center gap-2 text-[13px]">
          <input type="checkbox" checked={openOnly} onChange={(e) => setOpenOnly(e.target.checked)} />
          {t("work.disaccordo.aperte", { n: pending.length })}
        </label>
      )}
      {items.length > 0 && (
        <ul className="m-0 list-none p-0">
          {shown.map((r) => (
            <li key={r.id} className="border-b border-hair">
              <Link
                to="/assessments/$key"
                params={{ key: r.key }}
                className="flex flex-col gap-0.5 py-2 text-fg no-underline hover:bg-sel/50"
              >
                <span className="flex flex-wrap items-baseline justify-between gap-x-3 gap-y-1">
                  <span className="min-w-0 break-words">
                    <span className="font-mono text-[12px] text-accent">{r.key}</span>{" "}
                    <span className="font-semibold">{r.type_name}</span>
                    {r.mandatory && <span className="text-muted"> {t("work.reviewssection.mandatory")}</span>}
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
                            ? "assessments.progetto.section.wholeProject"
                            : "work.reviewssection.wholeRequest",
                        )}{" "}
                    · {r.team}
                  </span>
                  {r.dispute_open ? (
                    <strong className="text-flag" data-testid="esito-contestato">
                      {t("work.disaccordo.pending")}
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
      {/* Una valutazione aperta il cui team è un organo: la sua prossima finestra si prenota qui. */}
      {[...new Set(items.filter((r) => r.stage !== "concluded" && r.stage !== "cancelled").map((r) => r.team))].map(
        (n) => (
          <BookNext key={n} refKey={refKey} organo={n} />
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
            <span className="label">{t("work.reviewssection.reviewType")}</span>
            <Select className="field" value={type} onChange={(e) => setType(e.target.value)} required>
              <option value="">{t("work.reviewssection.choose")}</option>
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
                {t(isProject ? "assessments.progetto.section.workPackage" : "work.reviewssection.application")}
              </span>
              <Select className="field" value={impact} onChange={(e) => setImpact(e.target.value)} required>
                <option value="">
                  {t(isProject ? "assessments.progetto.section.chooseWp" : "work.reviewssection.chooseImpact")}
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
              {t("work.reviewssection.openAction")}
            </button>
            <button type="button" className="btn" onClick={() => setOpening(false)}>
              {t("work.reviewssection.cancel")}
            </button>
          </div>
          <ErrorNote error={open.error} />
        </form>
      )}
    </section>
  );
}

const NONE = {
  request: "work.reviewssection.none",
  impact: "work.reviewssection.noneImpact",
  project: "assessments.progetto.section.noneProject",
  work_package: "assessments.progetto.section.noneWp",
} as const satisfies Record<ReviewsOn, string>;

const PER = {
  request: "work.reviewssection.perRequest",
  impact: "work.reviewssection.perApplication",
  project: "assessments.progetto.section.perProject",
  work_package: "assessments.progetto.section.perWp",
} as const satisfies Record<ReviewScope, string>;

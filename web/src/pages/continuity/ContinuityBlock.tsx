// Blocco «Continuità» nella sezione Architettura dell'applicazione e nella pagina della capability:
// dichiarato contro richiesto (con la BIA da cui viene), dipendenze più lente, piani, ultimo test
// e incoerenze dell'oggetto. Con il modulo spento (o non preparato) non compare.
import { useState, type ReactNode } from "react";
import { Link, useNavigate } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useMe } from "../../shell";
import { moduleOn } from "../../modules";
import { EntitySelect } from "../../components/select";
import { ErrorNote, SectionTitle, date, useSingleSubmission } from "../../components/ui";
import { useT } from "../../i18n/react";
import { WhoCanDoIt } from "../../components/WhoCanDoIt";
import { useStateName } from "../../lib/stateLabels";
import { canWriteEA } from "../../api/eaApi";
import {
  continuityApi,
  withinLimit,
  type ApplicationContinuity,
  type Can,
  type CapabilityContinuity,
  type Issue,
  type PlanRef,
  type TestBrief,
} from "../../api/continuityApi";
import { IssueRow, Minutes, OkMark } from "./ui";

export function ContinuityBlock({ kind, refKey }: { kind: "application" | "capability"; refKey: string }) {
  const me = useMe().data;
  const on = moduleOn(me, "continuity");
  const app = useQuery({
    queryKey: ["continuity", "application", refKey],
    queryFn: () => continuityApi.application(refKey),
    enabled: on && kind === "application",
    retry: false,
  });
  const cap = useQuery({
    queryKey: ["continuity", "capability", refKey],
    queryFn: () => continuityApi.capability(refKey),
    enabled: on && kind === "capability",
    retry: false,
  });
  if (!on) return null;
  // Errori (modulo non preparato, oggetto fuori dal grafo): il blocco semplicemente non c'è.
  if (kind === "application") return app.data ? <ApplicationBlock d={app.data} /> : null;
  return cap.data ? <CapabilityBlock d={cap.data} /> : null;
}

function Frame({ children }: { children: ReactNode }) {
  const t = useT();
  return (
    <section className="flex min-w-0 flex-col gap-3" aria-label={t("continuity.block.title")}>
      <SectionTitle
        aside={
          <Link to="/architecture/continuity" className="text-[12px] text-accent underline">
            {t("continuity.block.all")}
          </Link>
        }
      >
        {t("continuity.block.title")}
      </SectionTitle>
      {children}
    </section>
  );
}

function ApplicationBlock({ d }: { d: ApplicationContinuity }) {
  const t = useT();
  const deps = [...d.dependencies].sort((a, b) => Number(b.slower) - Number(a.slower));
  // Senza una BIA conta solo il primo passo (collegare la capability, avviarla): il resto compare quando ha un valore.
  const started = (d.capabilities ?? []).some((c) => c.bia);
  const values = (
    [
      [t("continuity.field.rto"), d.declared.rto, d.required.rto],
      [t("continuity.field.rpo"), d.declared.rpo, d.required.rpo],
    ] as const
  ).filter(([, declared, required]) => declared != null || required != null);
  return (
    <Frame>
      <ServedCapabilities d={d} />
      {values.length > 0 && (
        <table className="w-auto border-collapse text-[12.5px]">
          <thead>
            <tr className="text-left text-[11.5px] text-muted">
              <th scope="col" className="pr-4 font-normal">
                <span className="sr-only">{t("continuity.block.value")}</span>
              </th>
              <th scope="col" className="pr-4 font-normal">
                {t("continuity.block.declared")}
              </th>
              <th scope="col" className="pr-4 font-normal">
                {t("continuity.block.required")}
              </th>
              <th scope="col" className="font-normal">
                <span className="sr-only">{t("continuity.test.result")}</span>
              </th>
            </tr>
          </thead>
          <tbody>
            {values.map(([label, declared, required]) => (
              <tr key={label}>
                <th scope="row" className="pr-4 text-left font-normal text-muted">
                  {label}
                </th>
                <td className="pr-4">
                  <Minutes m={declared} />
                </td>
                <td className="pr-4">
                  <Minutes m={required} />
                </td>
                <td>
                  <OkMark ok={withinLimit(declared, required)} />
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      )}
      {(d.required.source || started) && (
        <p className="m-0 text-[12.5px]">
          {d.required.source ? (
            <>
              <span className="text-muted">{t("continuity.block.fromBia")} </span>
              <Link to="/e/$key" params={{ key: d.required.source.key }}>
                {d.required.source.title}
              </Link>
            </>
          ) : (
            <span className="text-muted">{t("continuity.block.noRequired")}</span>
          )}
        </p>
      )}
      {(d.critical_declared || d.critical_required || d.required.source) && (
        <p className="m-0 text-[12.5px]">
          <span className="text-muted">{t("continuity.block.criticalFunction")} </span>
          {t("continuity.block.criticalLine", {
            declared: d.critical_declared ? t("continuity.common.yes") : t("continuity.common.no"),
            required: d.critical_required ? t("continuity.common.yes") : t("continuity.common.no"),
          })}
          {d.critical_required && !d.critical_declared && (
            <span className="ml-2 font-semibold text-danger">{t("continuity.ok.no")}</span>
          )}
        </p>
      )}
      {deps.length > 0 && (
        <div className="flex flex-col gap-1">
          <span className="label">{t("continuity.block.dependencies")}</span>
          <ul className="m-0 flex list-none flex-col p-0">
            {deps.map((x) => (
              <li key={x.id} className="flex flex-wrap items-baseline gap-x-3 border-b border-hair py-1 text-[12.5px]">
                <Link
                  to="/e/$key"
                  params={{ key: x.key }}
                  className="min-w-0 flex-[1_1_180px] text-fg no-underline hover:underline"
                >
                  {x.title}
                </Link>
                <span className="text-[11.5px] text-muted">
                  {x.kind === "provider" ? t("continuity.kind.provider") : t("continuity.kind.application")}
                </span>
                <span>
                  <span className="text-muted">{t("continuity.abbr.rto")} </span>
                  <Minutes m={x.rto_minutes} />
                </span>
                {x.slower && <span className="font-semibold text-danger">{t("continuity.block.slower")}</span>}
                {x.rto_minutes == null && <span className="text-flag">{t("continuity.block.noRto")}</span>}
              </li>
            ))}
          </ul>
        </div>
      )}
      <Plans plans={d.plans} can={d.can} target={d.application.id} started={started} />
      <LastTest test={d.last_test} started={started} />
      <Issues items={d.issues} started={started} />
    </Frame>
  );
}

/**
 * Le capability che l'applicazione serve, con la loro BIA: stato, RTO e RPO, «Apri» e, dove manca,
 * «Avvia la BIA». La BIA è per capability: chi guarda la
 * scheda dell'applicazione deve vedere da qui dove sta e come farla.
 */
function ServedCapabilities({ d }: { d: ApplicationContinuity }) {
  const t = useT();
  const stateName = useStateName();
  const caps = d.capabilities ?? [];
  const canLink = canWriteEA(useMe().data?.active_tenant?.permissions ?? []);
  return (
    <div className="flex flex-col gap-1" data-testid="continuita-capability">
      <span className="label">{t("continuity.block.capability")}</span>
      {caps.length === 0 && (
        <>
          <p className="m-0 text-[12.5px]">
            <span className="text-muted">{t("continuity.block.noCapability")} </span>
            {canLink && <Link to="/architecture/capability">{t("continuity.block.collega")}</Link>}
          </p>
          {!canLink && <WhoCanDoIt perm="architecture.write" what={t("continuity.block.whoLinks")} />}
        </>
      )}
      <ul className="m-0 flex list-none flex-col p-0">
        {caps.map((c) => (
          <li
            key={c.id}
            className="flex flex-wrap items-baseline gap-x-3 gap-y-1 border-b border-hair py-1 text-[12.5px]"
          >
            <Link
              to="/e/$key"
              params={{ key: c.key }}
              className="min-w-0 flex-[1_1_180px] text-fg no-underline hover:underline"
            >
              {c.title}
            </Link>
            {c.bia ? (
              <>
                <span>
                  <span className="font-mono text-[11.5px] text-muted">{c.bia.key}</span> {stateName(c.bia.state)}
                </span>
                <span className="tabular">
                  <span className="text-muted">{t("continuity.abbr.rto")} </span>
                  <Minutes m={c.bia.rto_minutes} />
                  <span className="ml-2 text-muted">{t("continuity.abbr.rpo")} </span>
                  <Minutes m={c.bia.rpo_minutes} />
                </span>
                <Link to="/e/$key" params={{ key: c.bia.key }} className="text-accent">
                  {t("continuity.block.open")}
                </Link>
              </>
            ) : (
              <>
                <span className="text-flag">{t("continuity.block.senzaBia")}</span>
                {d.can.write ? (
                  <StartBia capability={c} />
                ) : (
                  <span className="text-muted">{t("continuity.block.whoStarts")}</span>
                )}
              </>
            )}
          </li>
        ))}
      </ul>
    </div>
  );
}

/** «Avvia la BIA» di una capability dalla scheda dell'applicazione: crea la BIA e la apre. */
function StartBia({ capability }: { capability: { id: string; key: string; title: string } }) {
  const t = useT();
  const qc = useQueryClient();
  const nav = useNavigate();
  const start = useSingleSubmission({
    mutationFn: () => continuityApi.startBia(capability.key || capability.id),
    onSuccess: (b) => {
      void qc.invalidateQueries({ queryKey: ["continuity"] });
      nav({ to: "/e/$key", params: { key: b.key } });
    },
  });
  return (
    <>
      <button
        type="button"
        className="btn py-0.5 text-[12.5px]"
        aria-label={t("continuity.block.startAria", { name: capability.title })}
        disabled={start.isPending}
        onClick={() => start.mutate()}
      >
        {t("continuity.block.start")}
      </button>
      <ErrorNote error={start.error} />
    </>
  );
}

function CapabilityBlock({ d }: { d: CapabilityContinuity }) {
  const t = useT();
  const stateName = useStateName();
  const b = d.bia;
  return (
    <Frame>
      {b ? (
        <div className="flex flex-col gap-1 text-[12.5px]">
          <p className="m-0 flex flex-wrap items-baseline gap-x-3">
            <Link to="/e/$key" params={{ key: b.key }} className="font-mono">
              {b.key}
            </Link>
            <span>{stateName(b.state)}</span>
            {b.critical && (
              <span className="border border-flag px-1 text-[10.5px] font-semibold text-flag">
                {t("continuity.bia.critical")}
              </span>
            )}
            {b.approved_version != null && (
              <span className="text-muted">
                {t("continuity.block.approvedOn", { v: b.approved_version, date: date(b.approved_at) })}
              </span>
            )}
          </p>
          <p className="m-0 flex flex-wrap gap-x-4 tabular">
            <span>
              <span className="text-muted">{t("continuity.abbr.mtpd")} </span>
              <Minutes m={b.mtpd_minutes} />
            </span>
            <span>
              <span className="text-muted">{t("continuity.abbr.rto")} </span>
              <Minutes m={b.rto_minutes} />
            </span>
            <span>
              <span className="text-muted">{t("continuity.abbr.rpo")} </span>
              <Minutes m={b.rpo_minutes} />
            </span>
          </p>
          {b.review_due && (
            <span className="text-muted">{t("continuity.bia.reviewDue", { date: date(b.review_due) })}</span>
          )}
        </div>
      ) : (
        <p className="m-0 text-[12.5px]">
          <span className="text-muted">{t("continuity.block.noBia")} </span>
          <Link to="/architecture/continuity/bia" search={{ capability: d.capability.key }}>
            {t("continuity.block.goBia")}
          </Link>
        </p>
      )}
      {d.applications.length > 0 && (
        <div className="flex flex-col gap-1">
          <span className="label">{t("continuity.block.applications")}</span>
          <ul className="m-0 flex list-none flex-col p-0">
            {d.applications.map((a) => (
              <li key={a.id} className="flex flex-wrap items-baseline gap-x-3 border-b border-hair py-1 text-[12.5px]">
                <Link
                  to="/e/$key"
                  params={{ key: a.key }}
                  className="min-w-0 flex-[1_1_180px] text-fg no-underline hover:underline"
                >
                  {a.title}
                </Link>
                <span>
                  <span className="text-muted">{t("continuity.abbr.rto")} </span>
                  <Minutes m={a.rto_minutes} />
                  {b && (
                    <span className="ml-1.5">
                      <OkMark ok={withinLimit(a.rto_minutes, b.rto_minutes)} />
                    </span>
                  )}
                </span>
                <span>
                  <span className="text-muted">{t("continuity.abbr.rpo")} </span>
                  <Minutes m={a.rpo_minutes} />
                  {b && (
                    <span className="ml-1.5">
                      <OkMark ok={withinLimit(a.rpo_minutes, b.rpo_minutes)} />
                    </span>
                  )}
                </span>
              </li>
            ))}
          </ul>
        </div>
      )}
      <Plans plans={d.plans} can={d.can} target={d.capability.id} started={!!b} />
      <LastTest test={d.last_test} started={!!b} />
      <Issues items={d.issues} started={!!b} />
    </Frame>
  );
}

function Plans({ plans, can, target, started }: { plans: PlanRef[]; can: Can; target: string; started: boolean }) {
  const t = useT();
  const qc = useQueryClient();
  const [page, setPage] = useState("");
  const done = () => {
    setPage("");
    void qc.invalidateQueries({ queryKey: ["continuity"] });
  };
  const add = useSingleSubmission({ mutationFn: () => continuityApi.addPlan(page, target), onSuccess: done });
  const remove = useMutation({
    mutationFn: (p: PlanRef) => continuityApi.removePlan(p.page.id, p.target.id),
    onSuccess: done,
  });
  if (plans.length === 0 && !can.write && !started) return null;
  return (
    <div className="flex flex-col gap-1">
      <span className="label">{t("continuity.block.plans")}</span>
      {plans.length === 0 && !can.write && (
        <span className="text-[12.5px] text-muted">{t("continuity.block.noPlans")}</span>
      )}
      <ul className="m-0 flex list-none flex-col p-0">
        {plans.map((p) => (
          <li key={p.page.id} className="flex flex-wrap items-baseline gap-x-3 border-b border-hair py-1 text-[12.5px]">
            {p.page.key ? (
              <Link to="/documents/$key" params={{ key: p.page.key }} className="min-w-0 flex-[1_1_180px]">
                {p.page.title}
              </Link>
            ) : (
              <span className="min-w-0 flex-[1_1_180px] text-muted">{p.page.title}</span>
            )}
            {p.approved ? (
              <span className="text-ok">{t("continuity.block.planApproved", { v: p.approved_version ?? "—" })}</span>
            ) : (
              <span className="font-semibold text-flag">{t("continuity.block.planNotApproved")}</span>
            )}
            {can.write && p.page.key && (
              <button
                type="button"
                className="bg-transparent p-0 text-[12px] text-muted underline hover:text-danger"
                disabled={remove.isPending}
                onClick={() => remove.mutate(p)}
              >
                {t("continuity.block.unlinkPlan")}
              </button>
            )}
          </li>
        ))}
      </ul>
      {can.write && (
        <form
          className="flex flex-wrap gap-2"
          onSubmit={(e) => {
            e.preventDefault();
            if (page) add.mutate();
          }}
        >
          <EntitySelect
            kind="element"
            types={["page"]}
            className="field min-w-0 flex-[1_1_200px]"
            noneLabel={t("continuity.block.pickPage")}
            value={page}
            onChange={(v: string) => setPage(v)}
            aria-label={t("continuity.block.pickPage")}
          />
          <button className="btn" disabled={!page || add.isPending}>
            {t("continuity.block.linkPlan")}
          </button>
        </form>
      )}
      <ErrorNote error={add.error ?? remove.error} />
    </div>
  );
}

function LastTest({ test, started }: { test: TestBrief | null; started: boolean }) {
  const t = useT();
  if (!test && !started) return null;
  return (
    <p className="m-0 text-[12.5px]">
      <span className="text-muted">{t("continuity.block.lastTest")} </span>
      {test ? (
        <>
          <Link to="/e/$key" params={{ key: test.key }} className="font-mono">
            {test.key}
          </Link>{" "}
          <span>{date(test.executed_on ?? test.planned_on)}</span>
          {test.outcome && (
            <span className={`ml-2 ${test.outcome === "failed" ? "font-semibold text-danger" : ""}`}>
              {t(`continuity.outcome.${test.outcome}`)}
            </span>
          )}
        </>
      ) : (
        <span className="text-muted">{t("continuity.block.noTest")}</span>
      )}
    </p>
  );
}

function Issues({ items, started }: { items: Issue[]; started: boolean }) {
  const t = useT();
  // «Nessuna incoerenza» vale solo se una BIA c'è: senza, non è stato confrontato niente.
  if (items.length === 0 && !started) return null;
  if (items.length === 0) return <p className="m-0 text-[12.5px] text-ok">{t("continuity.block.noIssues")}</p>;
  return (
    <div className="flex flex-col gap-1">
      <span className="label">{t("continuity.block.issues", { count: items.length })}</span>
      <ul className="m-0 flex list-none flex-col p-0">
        {items.map((i) => (
          <IssueRow key={i.ref} issue={i} />
        ))}
      </ul>
    </div>
  );
}

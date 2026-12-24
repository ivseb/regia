// Configurazione → «Progetto» (principio «per oggetto»): come funziona un progetto
// in questa organizzazione, in un posto solo e in sola lettura. Riunisce ciò che oggi sta in sette pagine
// (modelli di piano, impostazioni, piano documentale, Chi approva, valutazioni, organi, status report); ogni
// blocco ha «Modifica» verso la pagina di oggi. Niente si cambia da qui.
import { Link } from "@tanstack/react-router";
import { useMemo, useState, type ReactNode } from "react";
import { useQuery } from "@tanstack/react-query";
import { projectConfigApi, type ProjectView } from "../../api/configProjectApi";
import { configEntries } from "../../configHub/configIndex";
import { phrase } from "../../configHub/groups";
import { factValueNames } from "../processEditor/model";
import { useTypeFacts } from "../../api/configHubApi";
import { type Approver, type PolicyDetail } from "../../api/whoApprovesApi";
import { lookup, type Key } from "../../i18n/core";
import { useT } from "../../i18n/react";
import { moneyExact } from "../../lib/money";
import { FREQUENCIES } from "../../api/reportApi";
import { PageHeader, useMe } from "../../shell";
import { ErrorNote, Loading } from "../../components/ui";
import {
  approverKey,
  hasMissing,
  mergeSameSteps,
  missingText,
  modeText,
  stepNames,
  thresholdLabel,
  type Fmt,
} from "../whoApproves/model";

const say = (k: string, p?: Record<string, string | number>) => lookup(k, p) ?? k;

/** Il nome di un modello d'avvio (stessi testi di «Inizia da qui»). */
const modelName = (key: string) =>
  lookup(
    key === "demand_project" ? "config.demandProjectModel.demand_project.nome" : `settings.avvio.modello.${key}.nome`,
  ) ?? key;

export function ConfigProject() {
  const t = useT();
  const me = useMe();
  const q = useQuery({ queryKey: ["config-progetto"], queryFn: projectConfigApi.progetto });
  const facts = useTypeFacts("project");
  const conditionText = useMemo(() => {
    const names = Object.fromEntries(facts.facts.map((f) => [f.key, f.name]));
    const values = factValueNames(facts.facts);
    return (src: string) => phrase(src, names, values);
  }, [facts.facts]);
  const entries = useMemo(() => configEntries(me.data), [me.data, t]);
  const v = q.data;
  const NAV: [string, Key][] = [
    ["fasi", "config.progetto.fasi.title"],
    ["approva", "config.progetto.approva.title"],
    ["documenti", "config.progetto.documenti.title"],
    ["valutazioni", "config.progetto.valutazioni.title"],
    ["organi", "config.progetto.organi.title"],
    ["report", "config.progetto.report.title"],
  ];
  return (
    <>
      <PageHeader path={t("config.progetto.path")} title={t("config.progetto.title")} />
      <div className="flex flex-col gap-8 px-4 pb-12 md:px-7" data-testid="config-progetto">
        <p className="m-0 max-w-3xl text-muted" data-testid="config-progetto-intro">
          {t("config.progetto.intro")}
        </p>
        {q.error && <ErrorNote error={q.error} />}
        {!v && !q.error && <Loading className="m-0 text-muted" />}
        {v && (
          <>
            <nav aria-label={t("config.progetto.indice")} className="flex flex-wrap gap-x-5 gap-y-1">
              {NAV.map(([id, k]) => (
                <a
                  key={id}
                  href={`#progetto-${id}`}
                  className="inline-flex min-h-11 items-center text-accent underline md:min-h-0"
                >
                  {t(k)}
                </a>
              ))}
            </nav>
            <Fasi v={v} entries={entries} />
            <Approva v={v} entries={entries} />
            <Documenti v={v} entries={entries} conditionText={conditionText} />
            <Valutazioni v={v} entries={entries} />
            <Bodies v={v} entries={entries} />
            <Report v={v} entries={entries} />
          </>
        )}
      </div>
    </>
  );
}

type Entries = ReturnType<typeof configEntries>;

/** Un blocco: titolo, «Modifica» (o a chi chiedere) e, se c'è, da quale modello d'avvio viene. */
function Block({
  id,
  title,
  entries,
  entryId,
  hash,
  fromModel,
  children,
}: {
  id: string;
  title: string;
  entries: Entries;
  entryId: string;
  hash?: string;
  fromModel?: string;
  children: ReactNode;
}) {
  const t = useT();
  const e = entries.find((x) => x.id === entryId);
  return (
    <section
      id={`progetto-${id}`}
      className="flex scroll-mt-4 flex-col gap-3 md:max-w-4xl"
      aria-labelledby={`progetto-${id}-t`}
      data-testid={`progetto-${id}`}
    >
      <div className="flex flex-wrap items-baseline gap-x-4 gap-y-1 border-b-2 border-rule pb-1.5">
        <h2 id={`progetto-${id}-t`} className="m-0 text-[20px] font-bold">
          {title}
        </h2>
        <span className="ml-auto text-[13px]">
          {e ? (
            <Link
              to={e.to}
              search={e.search as never}
              hash={hash}
              className="inline-flex min-h-11 items-center text-accent underline md:min-h-0"
              data-testid={`progetto-${id}-modifica`}
            >
              {e.readOnly ? t("config.progetto.open") : t("config.progetto.modifica")}
            </Link>
          ) : (
            <span className="text-muted" data-testid={`progetto-${id}-gestisce`}>
              {t("config.progetto.manages")}
            </span>
          )}
        </span>
      </div>
      {fromModel && (
        <p className="m-0 text-[12.5px] text-muted" data-testid={`progetto-${id}-modello`}>
          {t("config.progetto.fromModel", { model: modelName(fromModel) })}
        </p>
      )}
      {children}
    </section>
  );
}

const Vuoto = ({ children }: { children: ReactNode }) => <p className="m-0 text-muted">{children}</p>;

// ---------------------------------------------------------------------------------------------

function Fasi({ v, entries }: { v: ProjectView; entries: Entries }) {
  const t = useT();
  const def = v.templates.find((x) => x.key === v.default_template) ?? v.templates[0];
  const others = v.templates.filter((x) => x !== def);
  const settings = entries.find((x) => x.id === "projectsCfg");
  return (
    <Block
      id="fasi"
      title={t("config.progetto.fasi.title")}
      entries={entries}
      entryId="modelliPiano"
      fromModel={undefined}
    >
      {def ? (
        <>
          <p className="m-0" data-testid="progetto-modello-predefinito">
            {t("config.progetto.fasi.parte", { name: def.name, count: def.phases.length })}
          </p>
          <Modello tpl={def} />
          {others.length > 0 && (
            <details className="flex flex-col gap-2" data-testid="progetto-altri-modelli">
              <summary className="min-h-11 cursor-pointer py-2 text-accent md:min-h-0 md:py-0">
                {t("config.progetto.fasi.others_m", { count: others.length })}
              </summary>
              <div className="flex flex-col gap-3 pt-2">
                {others.map((x) => (
                  <Modello key={x.key} tpl={x} />
                ))}
              </div>
            </details>
          )}
        </>
      ) : (
        <Vuoto>{t("config.progetto.fasi.nessuno")}</Vuoto>
      )}
      <p className="m-0 text-[12.5px] text-muted">{t("config.progetto.fasi.legenda")}</p>
      <p className="m-0 text-[13px]" data-testid="progetto-impostazioni">
        {v.auto_from_request ? t("config.progetto.fasi.fromRequest.si") : t("config.progetto.fasi.fromRequest.no")}{" "}
        {t("config.progetto.fasi.tolerances", { days: v.tolerance_days, pct: v.tolerance_budget_pct })}{" "}
        {settings && (
          <Link to={settings.to} className="text-accent underline">
            {t("config.progetto.fasi.impostazioni")}
          </Link>
        )}
      </p>
    </Block>
  );
}

function Modello({ tpl }: { tpl: ProjectView["templates"][number] }) {
  const t = useT();
  return (
    <div className="flex flex-col gap-1" data-testid={`progetto-modello-${tpl.key}`}>
      <span className="font-semibold">
        {tpl.name}
        {tpl.system && (
          <span className="ml-2 text-[11.5px] font-normal text-muted">{t("config.progetto.fasi.sistema")}</span>
        )}
      </span>
      <ol className="m-0 flex list-none flex-wrap items-center gap-x-2 gap-y-1 p-0">
        {tpl.phases.map((p, i) => (
          <li key={`${i}-${p.name}`} className="flex items-center gap-2">
            {i > 0 && (
              <span aria-hidden="true" className="text-muted">
                →
              </span>
            )}
            <span>
              {p.name}
              {p.gate && (
                <span className="ml-1 text-[12px] font-semibold" title={t("config.progetto.fasi.withGate")}>
                  <span aria-hidden="true">◆</span>
                  <span className="sr-only"> {t("config.progetto.fasi.withGate")}</span>
                </span>
              )}
            </span>
          </li>
        ))}
      </ol>
    </div>
  );
}

// ---------------------------------------------------------------------------------------------

function Approva({ v, entries }: { v: ProjectView; entries: Entries }) {
  const t = useT();
  const gate = v.gate.find((p) => p.area === "project_gate");
  return (
    <Block
      id="approva"
      title={t("config.progetto.approva.title")}
      entries={entries}
      entryId="chiApprova"
      hash={gate ? `chi-approva-${gate.id}` : undefined}
    >
      {v.gate.length === 0 ? (
        <Vuoto>{t("config.progetto.approva.nessuna")}</Vuoto>
      ) : (
        <div className="flex flex-col gap-4">
          {v.gate.map((p) => (
            <Iter key={p.id} p={p} />
          ))}
        </div>
      )}
    </Block>
  );
}

function Iter({ p }: { p: PolicyDetail }) {
  const t = useT();
  const { facts } = useTypeFacts(p.fact_type || undefined);
  const names = Object.fromEntries(facts.map((f) => [f.key, f.name]));
  const values = factValueNames(facts);
  if (p.area === "project_gate") {
    names.plan_phase = t("projects.governance.phase");
    names.change_authorized = t("projects.governance.authorized");
  }
  // Come in «Chi approva»: le soglie con le stesse firme si leggono come un caso solo.
  const rules = mergeSameSteps(p.rules.rules, p.thresholds);
  const fmt: Fmt = {
    say,
    money: (c) => moneyExact(c),
    kind: p.thresholds,
    context: rules,
    ifText: (src) => phrase(src, names, values),
  };
  const nameOf = (a: Approver) => p.names[approverKey(a)] ?? missingText(a, say);
  return (
    <div className="flex flex-col gap-1.5" data-testid={`progetto-iter-${p.area}`}>
      <h3 className="m-0 text-[15px] font-bold">
        {t(`whoApproves.approva.area.${p.area}` as Key, { phase: "", process: "" })}
      </h3>
      {p.area === "project_gate" && (
        <span className="text-[12.5px] text-muted">{t("config.progetto.approva.gateNote")}</span>
      )}
      {p.rules.rules.length === 0 && <span className="text-muted">{t("whoApproves.approva.noApproval")}</span>}
      <ul className="m-0 flex list-none flex-col gap-1.5 p-0">
        {rules.map((r, i) => {
          const names = stepNames(r.steps, nameOf);
          return (
            <li key={i} className="flex flex-col gap-0.5 border-b border-hair pb-1.5">
              {rules.length > 1 && <span className="text-[12.5px] font-semibold">{thresholdLabel(rules, i, fmt)}</span>}
              {r.steps.length === 0 ? (
                <span>{t("whoApproves.approva.noApproval")}</span>
              ) : (
                <ol className="m-0 flex list-none flex-col gap-0.5 p-0">
                  {r.steps.map((s, j) => (
                    <li key={j} className="flex flex-wrap items-baseline gap-x-2">
                      <span className="text-muted">{t("config.progetto.approva.passo", { n: j + 1 })}</span>
                      <span className="font-semibold">{names[j].join(t("whoApproves.approva.e"))}</span>
                      {s.independent && (
                        <span className="text-[12.5px] font-semibold text-accent">
                          {t("projects.governance.review")}
                        </span>
                      )}
                      {modeText(s, names[j], say) && (
                        <span className="text-[12.5px] text-muted">{modeText(s, names[j], say)}</span>
                      )}
                    </li>
                  ))}
                </ol>
              )}
            </li>
          );
        })}
      </ul>
      {hasMissing(p.rules.rules, p.names) && (
        <span className="text-[12.5px] font-semibold text-flag">
          {t(p.can_edit ? "whoApproves.approva.missing.fix" : "whoApproves.approva.missing.ask")}
        </span>
      )}
      <span className="text-[12.5px] text-muted">
        {p.rules.due_days
          ? t("config.progetto.approva.within", { count: p.rules.due_days })
          : t("config.progetto.approva.noDeadline")}
        {p.open_requests > 0 && ` · ${t("config.progetto.approva.pending", { count: p.open_requests })}`}
        {p.managed_by.length > 0 &&
          ` · ${t("config.progetto.approva.managesIt", { names: p.managed_by.map((m) => m.name).join(", ") })}`}
      </span>
    </div>
  );
}

// ---------------------------------------------------------------------------------------------

function Documenti({
  v,
  entries,
  conditionText,
}: {
  v: ProjectView;
  entries: Entries;
  conditionText: (src: string) => string;
}) {
  const t = useT();
  const rows = v.documents.rows;
  const roleName = (k: string) => v.roles.find((r) => r.key === k)?.name ?? k;
  // Un gruppo per fase, nell'ordine in cui le fasi compaiono nel piano.
  const gruppi = rows.reduce<[string, typeof rows][]>((acc, r) => {
    const g = acc.find(([f]) => f === (r.phase || ""));
    if (g) g[1].push(r);
    else acc.push([r.phase || "", [r]]);
    return acc;
  }, []);
  return (
    <Block
      id="documenti"
      title={t("config.progetto.documenti.title")}
      entries={entries}
      entryId="pianoDocumentale"
      fromModel={v.documents.from_model || undefined}
    >
      {rows.length === 0 ? (
        <Vuoto>{t("config.progetto.documenti.nessuno")}</Vuoto>
      ) : (
        <>
          <p className="m-0 text-[13px]">
            {v.documents.gate_mode === "warn"
              ? t("config.progetto.documenti.avvisa")
              : t("config.progetto.documenti.blocca")}
          </p>
          <div className="flex flex-col" data-testid="progetto-documenti-gruppi">
            {gruppi.map(([fase, righe], gi) => (
              <StageGroup
                key={fase}
                fase={fase || t("config.progetto.documenti.noStage")}
                righe={righe}
                openedBy={gi < 2}
                roleName={roleName}
                conditionText={conditionText}
              />
            ))}
          </div>
        </>
      )}
    </Block>
  );
}

/** I documenti di una fase: a 1440 px sono aperti i primi due gruppi, a 375 tutti chiusi. Sotto i 768 px le righe diventano schede. */
function StageGroup({
  fase,
  righe,
  openedBy,
  roleName,
  conditionText,
}: {
  fase: string;
  righe: ProjectView["documents"]["rows"];
  openedBy: boolean;
  roleName: (k: string) => string;
  conditionText: (src: string) => string;
}) {
  const t = useT();
  const [open, setOpen] = useState(
    () => openedBy && typeof window !== "undefined" && window.matchMedia("(min-width: 768px)").matches,
  );
  const cella =
    "block py-0.5 before:block before:text-[11.5px] before:text-muted before:content-[attr(data-label)] md:table-cell md:py-1.5 md:pr-3 md:before:hidden";
  return (
    <details
      className="border-b border-hair"
      open={open}
      onToggle={(e) => setOpen((e.target as HTMLDetailsElement).open)}
      data-testid="progetto-documenti-fase"
    >
      <summary className="flex min-h-11 cursor-pointer flex-wrap items-baseline gap-x-3 py-2 md:min-h-0">
        <span className="font-semibold">{fase}</span>
        <span className="text-[12.5px] text-muted">
          {t("config.progetto.documenti.nDocuments", { count: righe.length })}
        </span>
      </summary>
      <table className="block w-full border-collapse text-left md:table" data-testid="progetto-documenti-tabella">
        <thead className="sr-only md:table-header-group md:not-sr-only">
          <tr className="border-b-2 border-rule text-[12px] text-muted">
            <th scope="col" className="py-1 pr-3 font-semibold">
              {t("config.progetto.documenti.fase")}
            </th>
            <th scope="col" className="py-1 pr-3 font-semibold">
              {t("config.progetto.documenti.documento")}
            </th>
            <th scope="col" className="py-1 pr-3 font-semibold">
              {t("config.progetto.documenti.autore")}
            </th>
            <th scope="col" className="py-1 pr-3 font-semibold">
              {t("config.progetto.documenti.approva")}
            </th>
          </tr>
        </thead>
        <tbody className="block md:table-row-group">
          {righe.map((r) => {
            const author = r.author_group || (r.author_role ? roleName(r.author_role) : "");
            const approver = r.approver_group || (r.approver_role ? roleName(r.approver_role) : "");
            return (
              <tr
                key={r.key}
                className="block border-t border-hair py-1.5 align-top first:border-t-0 md:table-row md:border-t md:py-0"
                data-testid={`progetto-documento-${r.key}`}
              >
                <td className={cella} data-label={t("config.progetto.documenti.fase")}>
                  {r.phase || <span className="text-muted">{t("config.progetto.documenti.noStage")}</span>}
                </td>
                <td className={cella} data-label={t("config.progetto.documenti.documento")}>
                  <span className="font-semibold">{r.name}</span>
                  {r.condition.trim() && (
                    <span className="block text-[12.5px] text-muted">
                      {t("config.progetto.documenti.quando", { condition: conditionText(r.condition) })}
                    </span>
                  )}
                </td>
                <td className={cella} data-label={t("config.progetto.documenti.autore")}>
                  {author || <span className="text-muted">{t("config.progetto.documenti.nessuno.autore")}</span>}
                </td>
                <td className={cella} data-label={t("config.progetto.documenti.approva")}>
                  {approver || <span className="text-muted">{t("config.progetto.documenti.nessuno.approver")}</span>}
                </td>
              </tr>
            );
          })}
        </tbody>
      </table>
    </details>
  );
}

// ---------------------------------------------------------------------------------------------

function Valutazioni({ v, entries }: { v: ProjectView; entries: Entries }) {
  const t = useT();
  return (
    <Block
      id="valutazioni"
      title={t("config.progetto.valutazioni.title")}
      entries={entries}
      entryId="reviews"
      fromModel={v.reviews_from_model || undefined}
    >
      {v.reviews.length === 0 ? (
        <Vuoto>{t("config.progetto.valutazioni.nessuna")}</Vuoto>
      ) : (
        <ul className="m-0 flex list-none flex-col p-0">
          {v.reviews.map((r) => (
            <li
              key={r.key}
              className="flex flex-wrap items-baseline gap-x-3 gap-y-0.5 border-b border-hair py-1.5"
              data-testid={`progetto-valutazione-${r.key}`}
            >
              <span className="font-semibold">{r.name}</span>
              <span>
                {r.scope === "project"
                  ? t("config.progetto.valutazioni.progetto")
                  : t("config.progetto.valutazioni.wp")}
              </span>
              <span className={r.mandatory ? "font-semibold" : "text-muted"}>
                {r.mandatory
                  ? t("config.progetto.valutazioni.obbligatoria")
                  : t("config.progetto.valutazioni.facoltativa")}
              </span>
              {r.team && (
                <span className="text-[12.5px] text-muted">
                  {t("config.progetto.valutazioni.team", { team: r.team })}
                </span>
              )}
            </li>
          ))}
        </ul>
      )}
    </Block>
  );
}

// ---------------------------------------------------------------------------------------------

function Bodies({ v, entries }: { v: ProjectView; entries: Entries }) {
  const t = useT();
  return (
    <Block id="organi" title={t("config.progetto.organi.title")} entries={entries} entryId="bodies">
      {v.bodies.length === 0 ? (
        <Vuoto>{t("config.progetto.organi.nessuno")}</Vuoto>
      ) : (
        <ul className="m-0 flex list-none flex-col p-0">
          {v.bodies.map((b) => (
            <li
              key={b.id}
              className="flex flex-col gap-0.5 border-b border-hair py-1.5"
              data-testid={`progetto-organo-${b.id}`}
            >
              <span className="flex flex-wrap items-baseline gap-x-3">
                <span className="font-semibold">{b.name}</span>
                {b.kind_name && <span className="text-[12.5px] text-muted">{b.kind_name}</span>}
              </span>
              <span className="text-[13px]">
                {t("config.progetto.organi.decide", {
                  where: b.where
                    .map((w) => t(`config.progetto.organi.dove.${w}` as Key))
                    .join(t("whoApproves.approva.e")),
                })}
                {b.by_kind && ` · ${t("config.progetto.organi.perType")}`}
                {b.bookable && ` · ${t("config.progetto.organi.bookable")}`}
              </span>
              {b.from_model && (
                <span className="text-[12.5px] text-muted">
                  {t("config.progetto.fromModel", { model: modelName(b.from_model) })}
                </span>
              )}
            </li>
          ))}
        </ul>
      )}
    </Block>
  );
}

// ---------------------------------------------------------------------------------------------

function Report({ v, entries }: { v: ProjectView; entries: Entries }) {
  const t = useT();
  const r = v.report;
  const off = r.frequency === "off";
  return (
    <Block id="report" title={t("config.progetto.report.title")} entries={entries} entryId="progress">
      <dl
        className="m-0 grid grid-cols-1 gap-x-6 gap-y-1.5 md:grid-cols-[14rem_1fr]"
        data-testid="progetto-report-dati"
      >
        <dt className="text-muted">{t("config.progetto.report.periodicity")}</dt>
        <dd className="m-0 font-semibold">{FREQUENCIES[r.frequency]}</dd>
        {!off && (
          <>
            <dt className="text-muted">{t("config.progetto.report.reminder")}</dt>
            <dd className="m-0">{t("config.progetto.report.daysBefore", { count: r.reminder_days })}</dd>
            <dt className="text-muted">{t("config.progetto.report.fasi")}</dt>
            <dd className="m-0">{t("config.progetto.report.whileRunning")}</dd>
          </>
        )}
        <dt className="text-muted">{t("config.progetto.report.visibility")}</dt>
        <dd className="m-0">{t("config.progetto.report.visibilityWho")}</dd>
        {r.regulatory.length > 0 && (
          <>
            <dt className="text-muted">{t("config.progetto.report.indicatori")}</dt>
            <dd className="m-0">{r.regulatory.map((x) => x.label).join(", ")}</dd>
          </>
        )}
      </dl>
    </Block>
  );
}

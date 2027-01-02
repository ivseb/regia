import { TabRail } from "../../components/TabRail";
import { EntitySelect, Select } from "../../components/select";
import { useEffect, useMemo, useState } from "react";
import { Link, useNavigate } from "@tanstack/react-router";
import { useQueries, useQuery, useQueryClient } from "@tanstack/react-query";
import { reviewsApi } from "../../api/reviewsApi";
import { fieldsApi } from "../../api/fieldsApi";
import { OwnerLine } from "../../components/OwnersUi";
import { ActionLink } from "../guided/ReadyActionsLink";
import { LatestChanges } from "../../configHub/LatestChanges";
import { keepInView } from "../../lib/keepInView";
import {
  api,
  type ReviewConfig as Config,
  type ReviewOutcome,
  type ReviewOutputField,
  type ReviewDeciders,
  type ReviewScope,
  type ReviewType,
} from "../../api";
import { useTypeFacts } from "../../api/configHubApi";
import { INVOLVE_PERMS, hasAnyPerm } from "../../configHub/configIndex";
import { pathVisible } from "../../modules";
import { managesAll, managesAny } from "../configuration/ownersModel";
import { describeCondition, factValueNames, keyFrom } from "../processEditor/model";
import { ruleSentence, type RuleRefs } from "../processEditor/RuleSentence";
import type { Names } from "../processEditor/rulePhrases";
import { PageHeader, useMe } from "../../shell";
import { ErrorNote, ROLE_NAMES, useSingleSubmission } from "../../components/ui";
import { QuestionnaireEditor } from "../questionnaireEditor/Editor";
import { ReviewOutputs, cleanOutputs } from "./ReviewOutputs";
import { useT } from "../../i18n/react";
import { Trans } from "../../i18n/Trans";
import { tr } from "../../i18n/core";

// Configurazione → Valutazioni (piano, passo 4): tipi di valutazione e modelli di questionario.
// Chi valuta è un'unità dell'albero (Organizzazione → Struttura): qui si sceglie quale per ogni tipo. Il modello si modifica con l'editor visuale (passo 7), con
// anteprima dal vivo, bozza e pubblicazione; il JSON resta come vista avanzata.

export type ReviewConfigTab = "types" | "models";

export function ReviewConfigPage({ tab, template }: { tab: ReviewConfigTab; template?: string }) {
  const t = useT();
  const cfg = useQuery({ queryKey: ["review-config"], queryFn: reviewsApi.config });
  const me = useMe().data;
  // La procedura cambia i processi: chi gestisce solo le valutazioni riceverebbe un rifiuto.
  const canInvolve = hasAnyPerm(me, INVOLVE_PERMS) && pathVisible(me, "/settings/involve");
  const tabs: [ReviewConfigTab, string][] = [
    ["types", t("settings.review.tabTypes")],
    ["models", t("settings.review.tabTemplates")],
  ];
  return (
    <>
      <PageHeader
        path={t("settings.path.assessments")}
        title={t("settings.review.valutazioni")}
        actions={
          <>
            {cfg.data?.templates.some((x) => x.can_edit) && (
              <ActionLink
                nome="question"
                oggetto={tab === "models" ? template : undefined}
                className="btn no-underline"
              />
            )}
            {canInvolve && (
              <Link to="/settings/involve" className="btn no-underline">
                {t("settings.coinvolgi.button")}
              </Link>
            )}
            <a className="btn no-underline" href={reviewsApi.exportUrl()} download="assessments.json">
              {t("settings.common.exportJson")}
            </a>
          </>
        }
      />
      <TabRail>
        <div
          role="tablist"
          aria-label={t("settings.common.sections")}
          className="flex gap-6 overflow-x-auto border-b border-hair px-4 md:px-7"
        >
          {tabs.map(([k, l]) => (
            <Link
              key={k}
              to="/settings/assessments"
              search={{ tab: k }}
              role="tab"
              aria-selected={tab === k}
              className={`shrink-0 pb-2.5 no-underline max-md:pt-3 ${tab === k ? "border-b-2 border-fg font-semibold text-fg" : "text-muted hover:text-fg"}`}
            >
              {l}
            </Link>
          ))}
        </div>
      </TabRail>
      <div className="px-4 py-5 md:px-7">
        <ErrorNote error={cfg.error} />
        {cfg.data && tab === "types" && <Types cfg={cfg.data} />}
        {cfg.data && tab === "models" && <Templates cfg={cfg.data} selected={template} />}
        {cfg.data && <ReviewRecent cfg={cfg.data} tab={tab} template={template} />}
      </div>
    </>
  );
}

/** Le azioni che cambiano la configurazione: «review» da solo porterebbe qui anche le risposte alle singole valutazioni. */
const REVIEW_CONFIG_ACTIONS = [
  "review_type",
  "review_config",
  "review_team",
  "questionnaire",
  "advice_area",
  "ready_action.question",
];

/** «Ultime modifiche qui»: del modello aperto nella scheda Modelli, di tutta l'area nelle altre. */
function ReviewRecent({ cfg, tab, template }: { cfg: Config; tab: ReviewConfigTab; template?: string }) {
  if (tab === "models") {
    const key = template ?? cfg.templates[0]?.key;
    const can = cfg.templates.find((x) => x.key === key)?.can_edit ?? cfg.can_edit;
    return (
      <LatestChanges
        className="mt-8"
        area="reviews"
        kind={key ? "review_template" : undefined}
        objectKey={key}
        enabled={can}
      />
    );
  }
  return <LatestChanges className="mt-8" area="reviews" azioni={REVIEW_CONFIG_ACTIONS} enabled={cfg.can_edit} />;
}

function useRefresh() {
  const qc = useQueryClient();
  return () => qc.invalidateQueries({ queryKey: ["review-config"] });
}

// ---------------------------------------------------------------------
// Tipi di valutazione
// ---------------------------------------------------------------------

/** I tipi su cui una valutazione può scrivere (gli stessi di ReviewOutputs). */
const OUTPUT_TYPES = ["business_request", "impact", "project", "work_package"];

function Types({ cfg }: { cfg: Config }) {
  const t = useT();
  const [editing, setEditing] = useState<string | null>(null);
  const [unlinkedOnly, setUnlinkedOnly] = useState(false);
  // Chi arriva da un processo ha già scelto la valutazione: l'elenco è lungo, lo si porta alla sua riga.
  useEffect(() => {
    const row = cfg.types.find((x) => window.location.hash === `#review-type-${x.key}`);
    const el = row && document.getElementById(`review-type-${row.key}`);
    return el ? keepInView(el) : undefined;
    // eslint-disable-next-line react-hooks/exhaustive-deps -- solo all'arrivo: dopo, chi legge si sposta da sé
  }, []);
  const linked = new Set((cfg.triggers ?? []).map((r) => r.review_type));
  const unlinked = cfg.types.filter((r) => !r.archived && !linked.has(r.key));
  // Nomi dei campi per il riepilogo di cosa scrive la valutazione (la chiave se il campo non c'è più).
  // Si leggono dai tipi, aperti a tutti: l'elenco completo dei campi è di chi li amministra.
  const writes = cfg.types.some((x) => x.output_fields.length > 0);
  const fieldsQ = useQueries({
    queries: OUTPUT_TYPES.map((type) => ({
      queryKey: ["type-fields", type],
      queryFn: () => fieldsApi.typeFields(type),
      enabled: writes,
      staleTime: 60_000,
    })),
  });
  const fieldName = (key: string) =>
    fieldsQ.flatMap((x) => x.data?.items ?? []).find((f) => f.key === key)?.name ?? key;
  return (
    <div className="flex flex-col gap-4">
      <p className="m-0 max-w-3xl text-[13px] text-muted">
        <Trans
          k="settings.regole.typesIntro"
          slots={{ link: <Link to="/processes">{t("settings.review.processes")}</Link> }}
        />
      </p>
      {(unlinked.length > 0 || unlinkedOnly) && (
        <label className="flex min-h-11 items-center gap-2 text-[13px]">
          <input
            type="checkbox"
            checked={unlinkedOnly}
            disabled={editing !== null}
            onChange={(e) => setUnlinkedOnly(e.target.checked)}
          />
          {t("settings.review.unlinkedOnly", { n: unlinked.length })}
        </label>
      )}
      <ul className="m-0 list-none p-0">
        {(unlinkedOnly ? unlinked : cfg.types).map((t) => (
          <li key={t.id} id={`review-type-${t.key}`} className="scroll-mt-20 border-b border-hair py-3">
            {editing === t.id ? (
              <TypeForm cfg={cfg} type={t} onDone={() => setEditing(null)} />
            ) : (
              <div className="flex flex-wrap items-start justify-between gap-3">
                <div className="flex min-w-0 flex-col gap-1">
                  <span>
                    <span className="text-[15px] font-semibold">{t.name}</span>{" "}
                    <span className="font-mono text-[12px] text-muted">{t.key}</span>
                    {t.archived && <span className="text-muted"> {tr("settings.review.archiviato")}</span>}
                  </span>
                  {t.description && <span className="text-[13px] text-muted">{t.description}</span>}
                  <OwnerLine
                    area="reviews"
                    kind="review_type"
                    objectKey={t.key}
                    readOnly={!(t.can_edit ?? cfg.can_edit)}
                  />
                  <span className="flex flex-wrap gap-x-4 gap-y-1 text-[12.5px]">
                    <span>
                      {tr("settings.review.evaluatedBy", { name: t.unit })}
                      {t.unit_lead ? ` · ${tr("settings.review.unitLead", { name: t.unit_lead })}` : ""}{" "}
                      <Link to="/settings/organization">{tr("settings.review.openInStructure")}</Link>
                    </span>
                    <span>
                      {t.compile_days
                        ? tr("settings.review.compileSummary", { count: t.compile_days })
                        : tr("settings.review.compileNone")}
                      {" · "}
                      {tr("settings.review.timesSummary", {
                        sla: t.sla_days,
                        reminder: t.reminder_days,
                        escalation: t.escalation_days ?? "—",
                      })}
                    </span>
                    <span>{scopeLabel(t.scope)}</span>
                    <span>
                      {tr("settings.review.templateLabel")}{" "}
                      <Link to="/settings/assessments" search={{ tab: "models", model: t.template_key }}>
                        {t.template ?? t.template_key}
                      </Link>
                      {t.template_version ? ` v${t.template_version}` : tr("settings.review.unpublished")}
                    </span>
                    <span>{t.mandatory ? tr("settings.common.obbligatoria") : tr("settings.review.facoltativa")}</span>
                    <span>
                      {t.deciders === "answers"
                        ? tr("settings.review.answersClose.summary")
                        : tr("settings.review.decides", {
                            who: t.deciders === "lead" ? tr("settings.review.theOwner") : tr("settings.review.ilTeam"),
                          })}
                    </span>
                  </span>
                  {t.answers_gap && (
                    <span className="text-[12.5px] text-flag" data-testid="chiusura-risposte-avviso">
                      {tr("settings.review.answersClose.gap", {
                        why: tr(`settings.review.answersClose.gap.${t.answers_gap}`),
                      })}
                    </span>
                  )}
                  {t.output_fields.length > 0 && (
                    <span className="text-[12.5px]" data-testid="scrive-sull-elemento">
                      {tr("settings.reviewOutputs.riepilogo", {
                        fields: t.output_fields.map((o) => fieldName(o.field)).join(", "),
                      })}
                    </span>
                  )}
                  <WhenOpens type={t} cfg={cfg} />
                  <span className="text-[12.5px] text-muted">
                    {tr("settings.review.outcomesFill", {
                      outcomes: t.outcomes.map((o) => o.label).join(", "),
                      roles: t.owner_roles.map((r) => ROLE_NAMES[r] ?? r).join(" → "),
                    })}
                  </span>
                </div>
                {(t.can_edit ?? cfg.can_edit) && (
                  <button className="text-[12.5px] text-accent underline" onClick={() => setEditing(t.id)}>
                    {tr("settings.common.modifica")}
                  </button>
                )}
              </div>
            )}
          </li>
        ))}
      </ul>
      {cfg.can_edit && editing !== "new" && (
        <button className="btn self-start" onClick={() => setEditing("new")}>
          {t("settings.review.newAssessmentType")}
        </button>
      )}
      {editing === "new" && <TypeForm cfg={cfg} onDone={() => setEditing(null)} />}
    </div>
  );
}

const POLARITY: Record<string, string> = {
  get positive() {
    return tr("settings.review.polarity.positive");
  },
  get conditional() {
    return tr("settings.review.polarity.conditional");
  },
  get negative() {
    return tr("settings.review.polarity.negative");
  },
};

/** Ambito del tipo in parole: per richiesta, per applicazione (impatto), per progetto, per work package. */
function scopeLabel(scope: ReviewScope): string {
  switch (scope) {
    case "impact":
      return tr("settings.review.perApplicationImpact");
    case "project":
      return tr("assessments.progetto.config.perProject");
    case "work_package":
      return tr("assessments.progetto.config.perWp");
    default:
      return tr("settings.review.perRequest");
  }
}

/** I nomi dei dati e dei loro valori, per leggere le condizioni a parole; con due tipi vale il primo che li conosce. */
function useFactNames([first, second]: [string, string]): Names {
  const a = useTypeFacts(first).facts;
  const b = useTypeFacts(second).facts;
  return useMemo(() => {
    const all = [...a, ...b];
    return { facts: Object.fromEntries([...all].reverse().map((f) => [f.key, f.name])), values: factValueNames(all) };
  }, [a, b]);
}

/** «Quando si apre»: le regole dei processi che aprono questo tipo di valutazione, come frasi. */
function WhenOpens({ type, cfg }: { type: ReviewType; cfg: Config }) {
  const t = useT();
  const nav = useNavigate();
  const [adding, setAdding] = useState(false);
  const [process, setProcess] = useState("");
  const mine = (cfg.triggers ?? []).filter((x) => x.review_type === type.key);
  const refs: RuleRefs = {
    reviewTypes: cfg.types.map((x) => ({ key: x.key, name: x.name, scope: x.scope })),
    catalogs: [],
    loaded: true,
  };
  const procs = useQuery({ queryKey: ["processes"], queryFn: api.processes, enabled: adding });
  // I tipi per progetto e work package si aprono dai processi del progetto, gli altri da quelli della richiesta.
  const onProject = type.scope === "project" || type.scope === "work_package";
  const procTypes: [string, string] = onProject ? ["project", "work_package"] : ["business_request", "impact"];
  const facts = useFactNames(procTypes);
  // Una regola può partire dalla fine di un'altra valutazione: anche quella si legge con il suo nome.
  const names: Names = { ...facts, reviewTypes: refs.reviewTypes };
  // La regola si scrive nel processo: la aggiunge chi può cambiarne almeno uno.
  const me = useMe().data;
  const canRule = managesAll(me, "processes") || managesAny(me, "processes");
  const choices = (procs.data?.items ?? []).filter(
    (p) => !p.archived && p.can_edit !== false && procTypes.includes(p.type),
  );
  // Con un solo processo non c'è niente da scegliere; con più d'uno decide la persona, non l'ordine dell'elenco.
  const chosen = process || (choices.length === 1 ? choices[0].key : "");
  return (
    <div className="flex flex-col gap-1 text-[12.5px]" data-testid="quando-si-apre">
      <span className="label">{t("configHub.review.whenOpens")}</span>
      {mine.length === 0 ? (
        <span className="text-muted">{t("settings.regole.noRuleOpens")}</span>
      ) : (
        <ul className="m-0 flex list-none flex-col gap-1.5 p-0">
          {mine.map((x) => (
            <li
              key={`${x.process_key}-${x.rule_key}`}
              className="flex flex-col gap-0.5"
              data-testid="quando-si-apre-regola"
            >
              <span>
                {ruleSentence(
                  t,
                  { on: x.on, when: x.when, actions: [{ kind: "open_review", ref: type.key }] },
                  refs,
                  names,
                )}
                {/* La condizione dell'azione sta a parte: la frase della regola la scriverebbe con i codici. */}
                {x.action_when &&
                  ` ${t(
                    type.scope === "work_package"
                      ? "settings.regole.onlyWorkPackagesIf"
                      : "settings.regole.onlyImpactsIf",
                    {
                      condition: describeCondition(x.action_when, names.facts, names.values),
                    },
                  )}`}
              </span>
              <Link
                to="/processes/$key"
                params={{ key: x.process_key }}
                search={{ rule: x.rule_key }}
                className="inline-flex min-h-11 items-center self-start md:min-h-0"
              >
                {x.process_name}: {t("settings.regole.openRule")}
              </Link>
            </li>
          ))}
        </ul>
      )}
      {cfg.can_edit && canRule && !adding && (
        <button className="btn min-h-11 self-start md:min-h-0" onClick={() => setAdding(true)}>
          {t("settings.regole.addRule")}
        </button>
      )}
      {adding && (
        <div
          className="flex flex-col gap-2 border-l-2 border-hair pl-3"
          role="group"
          aria-label={t("settings.regole.addRule")}
        >
          {procs.isPending ? null : choices.length === 0 ? (
            <span className="text-muted">{t("settings.regole.noProcess")}</span>
          ) : (
            <>
              <span className="label">{t("settings.regole.inWhichProcess")}</span>
              <Select
                aria-label={t("settings.regole.inWhichProcess")}
                className="field"
                value={chosen}
                onChange={(e) => setProcess(e.target.value)}
              >
                {!chosen && <option value="">{t("settings.regole.chooseProcess")}</option>}
                {choices.map((p) => (
                  <option key={p.key} value={p.key}>
                    {p.name}
                  </option>
                ))}
              </Select>
              <div className="flex flex-wrap gap-2">
                <button
                  className="btn btn-primary min-h-11 md:min-h-0"
                  disabled={!chosen}
                  onClick={() =>
                    nav({
                      to: "/processes/$key",
                      params: { key: chosen },
                      search: { create: `open_review:${type.key}` },
                    })
                  }
                >
                  {t("settings.regole.set")}
                </button>
                <button className="btn min-h-11 md:min-h-0" onClick={() => setAdding(false)}>
                  {t("settings.regole.annulla")}
                </button>
              </div>
            </>
          )}
        </div>
      )}
    </div>
  );
}

/** Esiti completi: quelli senza nome si scartano, quelli nuovi prendono la chiave dal nome. */
function cleanOutcomes(rows: ReviewOutcome[]): ReviewOutcome[] {
  const taken = rows.map((r) => r.key).filter(Boolean);
  return rows
    .filter((r) => r.label.trim())
    .map((r) => {
      if (r.key) return { ...r, label: r.label.trim() };
      const key = keyFrom(r.label, taken);
      taken.push(key);
      return { ...r, key, label: r.label.trim() };
    });
}

/** Esiti ammessi come righe: nome, effetto (favorevole, con riserva, contrario) e togli. */
function OutcomeRows({ rows, onChange }: { rows: ReviewOutcome[]; onChange: (r: ReviewOutcome[]) => void }) {
  const t = useT();
  const set = (i: number, p: Partial<ReviewOutcome>) => onChange(rows.map((r, j) => (j === i ? { ...r, ...p } : r)));
  return (
    <fieldset className="m-0 flex min-w-0 flex-col gap-1.5 border-0 p-0 sm:col-span-2">
      <legend className="label mb-1 p-0">{t("configHub.review.outcomes")}</legend>
      <ul className="m-0 flex list-none flex-col gap-1.5 p-0" data-testid="esiti">
        {rows.map((r, i) => (
          <li key={i} className="flex flex-wrap items-center gap-2">
            <input
              className="field min-w-0 flex-[1_1_200px]"
              aria-label={t("configHub.review.outcomeName", { n: i + 1 })}
              value={r.label}
              placeholder={t("configHub.review.outcomeNamePh")}
              onChange={(e) => set(i, { label: e.target.value })}
            />
            <Select
              className="field w-auto"
              aria-label={t("configHub.review.outcomeEffect", { n: i + 1 })}
              value={r.polarity}
              onChange={(e) => set(i, { polarity: e.target.value as ReviewOutcome["polarity"] })}
            >
              {(["positive", "conditional", "negative"] as const).map((p) => (
                <option key={p} value={p}>
                  {POLARITY[p]}
                </option>
              ))}
            </Select>
            <button
              type="button"
              className="text-[12px] text-muted underline hover:text-danger"
              disabled={rows.length <= 1}
              onClick={() => onChange(rows.filter((_, j) => j !== i))}
            >
              {t("settings.common.drop")}
            </button>
          </li>
        ))}
      </ul>
      <button
        type="button"
        className="self-start text-[12.5px] font-semibold text-accent hover:underline"
        onClick={() => onChange([...rows, { key: "", label: "", polarity: "positive" }])}
      >
        {t("configHub.review.addOutcome")}
      </button>
    </fieldset>
  );
}

/** Ruoli che compilano, in ordine di preferenza: un menu per riga, con su e giù. */
function RoleRows({ rows, onChange }: { rows: string[]; onChange: (r: string[]) => void }) {
  const t = useT();
  const known = Object.entries(ROLE_NAMES);
  const move = (i: number, d: -1 | 1) => {
    const j = i + d;
    if (j < 0 || j >= rows.length) return;
    const c = [...rows];
    [c[i], c[j]] = [c[j], c[i]];
    onChange(c);
  };
  return (
    <fieldset className="m-0 flex min-w-0 flex-col gap-1.5 border-0 p-0 sm:col-span-2">
      <legend className="label mb-1 p-0">{t("settings.review.rolesThatFillIn")}</legend>
      {rows.length === 0 && <p className="m-0 text-[12.5px] text-muted">{t("configHub.review.rolesDefault")}</p>}
      <ul className="m-0 flex list-none flex-col gap-1.5 p-0" data-testid="ruoli-compilano">
        {rows.map((r, i) => (
          <li key={i} className="flex flex-wrap items-center gap-2">
            <span className="w-5 text-right font-mono text-[12px] text-muted">{i + 1}</span>
            <Select
              className="field w-auto min-w-48"
              aria-label={t("configHub.review.roleN", { n: i + 1 })}
              value={r}
              onChange={(e) => onChange(rows.map((x, j) => (j === i ? e.target.value : x)))}
            >
              {!known.some(([k]) => k === r) && <option value={r}>{r}</option>}
              {known.map(([k, name]) => (
                <option key={k} value={k}>
                  {name}
                </option>
              ))}
            </Select>
            <button
              type="button"
              className="btn px-2 py-0.5"
              disabled={i === 0}
              aria-label={t("configHub.review.roleUp", { n: i + 1 })}
              onClick={() => move(i, -1)}
            >
              ↑
            </button>
            <button
              type="button"
              className="btn px-2 py-0.5"
              disabled={i === rows.length - 1}
              aria-label={t("configHub.review.roleDown", { n: i + 1 })}
              onClick={() => move(i, 1)}
            >
              ↓
            </button>
            <button
              type="button"
              className="text-[12px] text-muted underline hover:text-danger"
              onClick={() => onChange(rows.filter((_, j) => j !== i))}
            >
              {t("settings.common.drop")}
            </button>
          </li>
        ))}
      </ul>
      <button
        type="button"
        className="self-start text-[12.5px] font-semibold text-accent hover:underline"
        onClick={() => onChange([...rows, known.find(([k]) => !rows.includes(k))?.[0] ?? ""])}
      >
        {t("configHub.review.addRole")}
      </button>
    </fieldset>
  );
}

const TIME_LABEL = {
  compile_days: "settings.review.compileDays",
  sla_days: "settings.review.slaWorkingDays",
  reminder_days: "settings.review.reminderDaysBefore",
  escalation_days: "settings.review.escalationAfterDaysOf",
} as const;

function TypeForm({ cfg, type, onDone }: { cfg: Config; type?: ReviewType; onDone: () => void }) {
  const t = useT();
  const refresh = useRefresh();
  const [f, setF] = useState({
    key: type?.key ?? "",
    name: type?.name ?? "",
    description: type?.description ?? "",
    unit_id: type?.unit_id ?? "",
    compile_days: type ? (type.compile_days ?? 0) : 5,
    sla_days: type?.sla_days ?? 5,
    reminder_days: type?.reminder_days ?? 1,
    escalation_days: type?.escalation_days ?? 0,
    scope: type?.scope ?? "request",
    template_key: type?.template_key ?? "",
    mandatory: type?.mandatory ?? true,
    deciders: type?.deciders ?? "team",
    owner_roles: type?.owner_roles ?? [],
    outcomes: (type?.outcomes ?? cfg.outcomes_default).map((o) => ({ ...o })),
    output_fields: (type?.output_fields ?? []).map((o): ReviewOutputField => ({ ...o, map: { ...o.map } })),
    archived: type?.archived ?? false,
  });
  const save = useSingleSubmission({
    mutationFn: () => {
      const body = {
        ...f,
        key: type ? undefined : f.key,
        outcomes: cleanOutcomes(f.outcomes),
        output_fields: cleanOutputs(f.output_fields),
        owner_roles: f.owner_roles.filter(Boolean).length ? f.owner_roles.filter(Boolean) : undefined,
      };
      return type ? reviewsApi.updateType(type.id, body) : reviewsApi.createType(body);
    },
    onSuccess: () => {
      refresh();
      onDone();
    },
  });
  return (
    <form
      className="grid max-w-3xl grid-cols-1 gap-3 sm:grid-cols-2"
      onSubmit={(e) => {
        e.preventDefault();
        save.mutate();
      }}
    >
      {!type && (
        <label className="flex flex-col gap-1">
          <span className="label">{t("settings.common.chiave")}</span>
          <input
            className="field font-mono"
            value={f.key}
            onChange={(e) => setF({ ...f, key: e.target.value })}
            placeholder={t("settings.review.exLegalOpinion")}
            required
          />
        </label>
      )}
      <label className="flex flex-col gap-1">
        <span className="label">{t("settings.common.nome")}</span>
        <input className="field" value={f.name} onChange={(e) => setF({ ...f, name: e.target.value })} required />
      </label>
      <label className="flex flex-col gap-1 sm:col-span-2">
        <span className="label">{t("settings.common.descrizione")}</span>
        <input className="field" value={f.description} onChange={(e) => setF({ ...f, description: e.target.value })} />
      </label>
      <label className="flex flex-col gap-1 sm:col-span-2">
        <span className="label">{t("settings.review.evaluatingUnit")}</span>
        <EntitySelect
          kind="unit"
          className="field"
          value={f.unit_id}
          onChange={(v) => setF({ ...f, unit_id: v })}
          hints={type ? { [type.unit_id]: type.unit } : undefined}
          aria-label={t("settings.review.evaluatingUnit")}
        />
        <span className="text-[12px] text-muted">
          {t("settings.review.evaluatingUnitHint")}{" "}
          <Link to="/settings/organization">{t("settings.review.openInStructure")}</Link>
        </span>
      </label>
      {(["compile_days", "sla_days", "reminder_days", "escalation_days"] as const).map((k) => (
        <label key={k} className="flex flex-col gap-1">
          <span className="label">{t(TIME_LABEL[k])}</span>
          <input
            type="number"
            min={0}
            className="field tabular"
            value={f[k]}
            onChange={(e) => setF({ ...f, [k]: Number(e.target.value) })}
          />
        </label>
      ))}
      <label className="flex flex-col gap-1">
        <span className="label">{t("settings.review.ambito")}</span>
        <Select
          className="field"
          value={f.scope}
          onChange={(e) => setF({ ...f, scope: e.target.value as ReviewScope })}
          aria-describedby="ambito-hint"
        >
          <option value="request">{t("settings.review.wholeRequest")}</option>
          <option value="impact">{t("settings.review.everyApplicationImpact")}</option>
          <option value="project">{t("assessments.progetto.config.wholeProject")}</option>
          <option value="work_package">{t("assessments.progetto.config.everyWp")}</option>
        </Select>
        <span id="ambito-hint" className="text-[12px] text-muted">
          {t("assessments.progetto.config.scopeHint")}
        </span>
      </label>
      <label className="flex flex-col gap-1">
        <span className="label">{t("settings.review.questionnaireModel")}</span>
        <Select
          className="field"
          value={f.template_key}
          onChange={(e) => setF({ ...f, template_key: e.target.value })}
          required
        >
          <option value="">{t("settings.review.choose")}</option>
          {cfg.templates.map((t) => (
            <option key={t.key} value={t.key}>
              {t.name} ({t.key})
            </option>
          ))}
        </Select>
      </label>
      <label className="flex flex-col gap-1">
        <span className="label">{t("settings.review.whoDecidesOutcome")}</span>
        <Select
          className="field"
          value={f.deciders}
          onChange={(e) => setF({ ...f, deciders: e.target.value as ReviewDeciders })}
          aria-describedby={f.deciders === "answers" ? "deciders-hint" : undefined}
        >
          <option value="team">{t("settings.review.teamMembers")}</option>
          <option value="lead">{t("settings.review.onlyOwnerOfThe")}</option>
          <option value="answers">{t("settings.review.answersClose.option")}</option>
        </Select>
        {f.deciders === "answers" && (
          <span id="deciders-hint" className="text-[12px] text-muted">
            {t("settings.review.answersClose.hint")}
          </span>
        )}
      </label>
      <label className="flex items-center gap-2">
        <input type="checkbox" checked={f.mandatory} onChange={(e) => setF({ ...f, mandatory: e.target.checked })} />{" "}
        {t("settings.review.mandatoryBlocks")}
      </label>
      {type && (
        <label className="flex items-center gap-2">
          <input type="checkbox" checked={f.archived} onChange={(e) => setF({ ...f, archived: e.target.checked })} />{" "}
          {t("settings.review.archivedCap")}
        </label>
      )}
      <RoleRows rows={f.owner_roles} onChange={(owner_roles) => setF({ ...f, owner_roles })} />
      <OutcomeRows rows={f.outcomes} onChange={(outcomes) => setF({ ...f, outcomes })} />
      <ReviewOutputs
        scope={f.scope}
        templateKey={f.template_key}
        outcomes={cleanOutcomes(f.outcomes)}
        rows={f.output_fields}
        onChange={(output_fields) => setF({ ...f, output_fields })}
      />
      <div className="flex gap-2 sm:col-span-2">
        <button className="btn btn-primary" disabled={save.isPending}>
          {t("settings.common.salva")}
        </button>
        <button type="button" className="btn" onClick={onDone}>
          {t("settings.common.annulla")}
        </button>
      </div>
      <div className="sm:col-span-2">
        <ErrorNote error={save.error} />
      </div>
    </form>
  );
}

// ---------------------------------------------------------------------
// Modelli di questionario: JSON con anteprima dal vivo
// ---------------------------------------------------------------------

function Templates({ cfg, selected }: { cfg: Config; selected?: string }) {
  const t = useT();
  // Esiti noti: quelli dei tipi di valutazione e quelli di default, senza doppioni.
  const outcomes = useMemo(() => {
    const m = new Map<string, ReviewOutcome>();
    for (const o of [...cfg.outcomes_default, ...cfg.types.flatMap((t) => t.outcomes)])
      if (!m.has(o.key)) m.set(o.key, o);
    return [...m.values()];
  }, [cfg]);
  const [newKey, setNewKey] = useState("");
  const current = selected ?? cfg.templates[0]?.key;
  // Il responsabile di un team modifica i modelli dei suoi tipi; un modello nuovo (non ancora in elenco) solo chi configura tutta l'area.
  const canEditCurrent = cfg.templates.find((x) => x.key === current)?.can_edit ?? cfg.can_edit;
  return (
    <div className="flex flex-col gap-5">
      <ul className="m-0 flex list-none flex-wrap gap-x-5 gap-y-2 border-b border-hair p-0 pb-3">
        {cfg.templates.map((t) => (
          <li key={t.key}>
            <Link
              to="/settings/assessments"
              search={{ tab: "models", model: t.key }}
              className={`no-underline ${t.key === current ? "font-semibold text-accent" : "text-fg hover:text-accent"}`}
            >
              {t.name}
            </Link>{" "}
            <span className="font-mono text-[11.5px] text-muted">
              {t.current ? `v${t.current.version}` : "—"}
              {t.draft ? ` · ${tr("settings.processEditor.draftVersion", { version: t.draft.version })}` : ""}
            </span>
          </li>
        ))}
        {cfg.can_edit && (
          <li className="flex items-center gap-2">
            <input
              className="field w-[170px] py-1 font-mono text-[12.5px]"
              placeholder="chiave_nuovo_modello"
              value={newKey}
              onChange={(e) => setNewKey(e.target.value)}
            />
            {newKey && (
              <Link to="/settings/assessments" search={{ tab: "models", model: newKey }} className="text-[12.5px]">
                {t("settings.common.crea")}
              </Link>
            )}
          </li>
        )}
      </ul>
      {current && <OwnerLine area="reviews" kind="review_template" objectKey={current} readOnly={!canEditCurrent} />}
      {current && (
        <QuestionnaireEditor key={current} templateKey={current} canEdit={canEditCurrent} outcomes={outcomes} />
      )}
    </div>
  );
}

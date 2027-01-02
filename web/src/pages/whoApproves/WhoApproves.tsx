// «Chi approva» (configurazione delegata, docs/development/who-approves.md): una vista
// unica per gli iter di approvazione di richieste, progetti, budget, trasferimenti, documenti,
// rischi, deroghe, vulnerabilità e gate. Sopra chi lo gestisce; una tabella di soglie con i passi
// in sequenza (persone, ruoli e organi per nome, mai chiavi); gli esiti in frase per i processi;
// «Cosa cambia se pubblichi» in frasi, con le approvazioni già aperte; lo storico delle versioni.
// Chi non ha il permesso d'area la vede in sola lettura. La sintassi testuale resta solo in
// «Opzioni avanzate», chiuso.
import { Link } from "@tanstack/react-router";
import { isProposed } from "../../lib/fourEyesModel";
import { WaitingProposals } from "../../components/WaitingProposals";
import { useEffect, useMemo, useRef, useState } from "react";
import { approvalOn } from "../../modules";
import { useMe } from "../../shell";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import {
  whoApprovesApi,
  type Approver,
  type Area,
  type Choice,
  type PolicyDetail,
  type PolicyVersion,
  type Rule,
  type Rules,
  type Step,
  type StepMode,
} from "../../api/whoApprovesApi";
import { lookup } from "../../i18n/core";
import { moneyExact } from "../../lib/money";
import { fmtDateTime } from "../../i18n/format";
import { useT } from "../../i18n/react";
import { EntitySelect, OptionSelect, Select, type Opt } from "../../components/select";
import { ErrorNote, Loading, useSingleSubmission } from "../../components/ui";
import { useDraft } from "../../configHub/Draft";
import { LatestChanges } from "../../configHub/LatestChanges";
import { restoreOutcome, RestoreOutcome, type Esito } from "../../configHub/restore";
import { parseSteps, stepsText } from "../riskConfig/model";
import type { FactInfo } from "../../api";
import { ConditionBuilder } from "../processEditor/ConditionBuilder";
import { useCommonFacts } from "./commonFacts";
import { SignatureChoice } from "./SignatureChoice";
import { factValueNames, humanFact } from "../processEditor/model";
import { phrase } from "../../configHub/groups";
import { useTypeFacts } from "../../api/configHubApi";
import {
  addConditionRule,
  addPhaseRule,
  changeOrder,
  planPhaseNames,
  addThreshold,
  approverKey,
  boundsOf,
  changeText,
  cleanRules,
  whatOf,
  copyRules,
  euroInput,
  hasEmptyIf,
  hasIf,
  hasMissing,
  isBare,
  mergeSameSteps,
  missingText,
  modeText,
  noStepsText,
  parseEuro,
  setBound,
  stepWithoutPeopleLink,
  thresholdLabel,
  uniqueRoleNames,
  type Fmt,
  type Level,
} from "./model";
import { useDebounced } from "../../lib/useDebounced";

/** Gli iter che nascono alla prima modifica (internal/engine/approval/policies.go, creatableStages). */
const CREATABLE = ["@risk_acceptance", "@exception", "@vuln_exception", "@gate_override"];

type Props = {
  /** Le fasi con approvazione di un processo (chiave del processo). */
  process?: string;
  /** Un iter preciso, es. «@budget». */
  stage?: string;
  /** Un'area, es. «kb_document». */
  area?: Area;
  /** Nomi dei livelli di rischio (punteggio → nome) per le soglie sul rischio. */
  levels?: Level[];
  /** Dopo una pubblicazione: la pagina che ospita rilegge i suoi dati. */
  onSaved?: () => void;
  /** Politica da mettere in vista (link dall'editor del processo). */
  focus?: string;
  /** Per un iter che nasce alla prima modifica: chi guarda può crearlo (lo sa la pagina che ospita). */
  canCreate?: boolean;
};

const say = (k: string, p?: Record<string, string | number>) => lookup(k, p) ?? k;
const money = (cents: number) => moneyExact(cents);

export function WhoApproves({ process, stage, area, levels, onSaved, focus, canCreate }: Props) {
  const t = useT();
  const me = useMe();
  const filter = { process, stage, area };
  const list = useQuery({ queryKey: ["chi-approva", "list", filter], queryFn: () => whoApprovesApi.list(filter) });
  useEffect(() => {
    if (focus && list.data) document.getElementById(`chi-approva-${focus}`)?.scrollIntoView({ block: "start" });
  }, [focus, list.data]);
  if (list.isPending) return <Loading className="text-muted" />;
  if (list.error) return <ErrorNote error={list.error} />;
  // Una regola di un modulo spento non decide niente finché il modulo non si riaccende.
  const items = list.data.items.filter((p) => approvalOn(me.data, p));
  if (items.length === 0) {
    if (stage && CREATABLE.includes(stage))
      return <PolicyCard stage={stage} levels={levels} onSaved={onSaved} canCreate={!!canCreate} />;
    return <p className="m-0 text-muted">{t("whoApproves.approva.nessuna")}</p>;
  }
  return (
    <div className={`flex min-w-0 flex-col ${items.length >= 3 ? "gap-3" : "gap-8"}`} data-testid="chi-approva">
      <WaitingProposals kinds={kindsOfStage(stage)} />
      {items.length >= 3 && <Index ids={items.map((p) => p.id)} />}
      {/* Da tre regole in su ognuna è una riga chiusa con il riassunto; si apre con un clic, dall'indice o da un'ancora. */}
      {items.map((p) => (
        <PolicyCard
          key={p.id}
          id={p.id}
          levels={levels}
          onSaved={onSaved}
          chiudibile={items.length >= 3}
          apri={focus === p.id}
        />
      ))}
    </div>
  );
}

/** Con molte regole: l'indice dei soli titoli, come collegamenti in fila; il riassunto sta nelle righe chiuse sotto. */
function Index({ ids }: { ids: string[] }) {
  const t = useT();
  return (
    <nav
      aria-label={t("whoApproves.approva.indice.titolo")}
      className="flex min-w-0 flex-col gap-1"
      data-testid="chi-approva-indice"
    >
      <h2 className="m-0 text-[13px] font-semibold text-muted">{t("whoApproves.approva.indice.titolo")}</h2>
      <ul className="m-0 flex list-none flex-wrap gap-x-5 gap-y-0 p-0 text-[13px]">
        {ids.map((id) => (
          <RowIndex key={id} id={id} />
        ))}
      </ul>
    </nav>
  );
}

function RowIndex({ id }: { id: string }) {
  const det = useQuery({ queryKey: ["chi-approva", "policy", id], queryFn: () => whoApprovesApi.get(id) });
  const p = det.data;
  if (!p)
    return (
      <li className="py-1">
        {det.error ? <ErrorNote error={det.error} /> : <Loading className="text-muted" rows={1} />}
      </li>
    );
  return (
    <li className="min-w-0">
      <a
        href={`#chi-approva-${id}`}
        onClick={() => openRule(id)}
        className="touch-44 inline-flex min-w-0 items-center font-semibold md:min-h-0 md:py-0.5"
      >
        {whereText(p, p.stage)}
      </a>
    </li>
  );
}

/** Chi approva in ordine, per i primi due casi della regola: nell'indice e nella riga chiusa della regola. */
function Summary({ rules, fmt, nameOf }: { rules: Rule[]; fmt: Fmt; nameOf: (a: Approver) => string }) {
  const t = useT();
  const line = (r: Rule) =>
    r.steps.length === 0
      ? noStepsText(r, say)
      : r.steps
          .map((st) => {
            const ns = st.approvers.map(nameOf).join(say("whoApproves.approva.e"));
            return st.approvers.length > 1
              ? say("whoApproves.approva.indice.passo", {
                  names: ns,
                  how:
                    (st.mode ?? "all") === "any"
                      ? say("whoApproves.approva.indice.uno")
                      : say("whoApproves.approva.indice.tutti"),
                })
              : ns;
          })
          .join(" → ");
  const shown = rules.slice(0, 2);
  return (
    <>
      {shown.map((r, i) => (
        <span key={i} className="min-w-0 text-[12.5px] text-muted">
          {rules.length > 1 && (
            <span className="font-semibold">
              {thresholdLabel(rules, i, fmt)}
              {": "}
            </span>
          )}
          {line(r)}
        </span>
      ))}
      {rules.length > shown.length && (
        <span className="text-[12.5px] text-muted">
          {t("whoApproves.approva.indice.others_m", { count: rules.length - shown.length })}
        </span>
      )}
    </>
  );
}

/** Apre la regola chiusa con questo id (clic nell'indice anche quando l'ancora nell'indirizzo è già la sua). */
const APRI_REGOLA = "chi-approva-apri";
function openRule(id: string) {
  window.dispatchEvent(new CustomEvent<string>(APRI_REGOLA, { detail: id }));
}

/** Le modifiche sensibili in attesa che riguardano gli iter di quello stage (quattro occhi). */
function kindsOfStage(stage: string | undefined): string[] {
  switch (stage) {
    case "@risk_acceptance":
      return ["risk_acceptance_policy", "approval_stage_policy"];
    case "@exception":
      return ["requirement_exception_policy", "approval_stage_policy"];
    case "@vuln_exception":
      return ["vuln_exception_policy", "approval_stage_policy"];
    case "@gate_override":
      return ["gate_approvers", "approval_stage_policy"];
    default:
      return ["approval_policy", "approval_stage_policy"];
  }
}

/** Il titolo dell'iter: dove si usa. */
function whereText(p: PolicyDetail | undefined, stage: string | undefined): string {
  const a = p?.area ?? areaOfStage(stage);
  if (p && (a === "process" || a === "kb_document")) {
    const procs = p.processes;
    if (a === "kb_document") return say("whoApproves.approva.area.kb_document", { phase: procs[0]?.phase ?? p.stage });
    if (procs.length === 0) return say("whoApproves.approva.area.processNone", { phase: p.stage });
    return say("whoApproves.approva.area.process", {
      phase: procs[0].phase,
      process: procs.map((x) => x.name).join(", "),
    });
  }
  if (a === "other") return p?.name ?? stage ?? "";
  return say(`whoApproves.approva.area.${a}`);
}

function areaOfStage(stage?: string): Area {
  const m: Record<string, Area> = {
    "@risk_acceptance": "risk_acceptance",
    "@exception": "exception",
    "@vuln_exception": "vuln_exception",
    "@gate_override": "gate_override",
    "@test_acceptance": "test_acceptance",
    "@budget": "budget",
    "@budget_transfer": "budget_transfer",
  };
  return (stage && m[stage]) || "other";
}

function emptyRules(): Rules {
  return {
    outcomes: { approve: "", reject: "", defer: "" },
    rules: [{ when: {}, steps: [{ approvers: [{ role: "" }], mode: "all" }] }],
  };
}

/** Una politica: esistente (id) oppure da creare alla prima pubblicazione (stage). */
function PolicyCard({
  id,
  stage,
  levels,
  onSaved,
  canCreate,
  chiudibile = false,
  apri = false,
}: {
  id?: string;
  stage?: string;
  levels?: Level[];
  onSaved?: () => void;
  canCreate?: boolean;
  chiudibile?: boolean;
  apri?: boolean;
}) {
  const t = useT();
  const qc = useQueryClient();
  // Con molte regole la regola parte chiusa (titolo e riassunto); si apre col clic, dall'indice, dall'ancora
  // nell'indirizzo (#chi-approva-<id>, anche da un collegamento esterno) o dal «focus» della pagina.
  const ancora = id ? `#chi-approva-${id}` : "";
  const [aperta, setAperta] = useState(() => !chiudibile || apri || (!!id && window.location.hash === ancora));
  useEffect(() => {
    if (apri) setAperta(true);
  }, [apri]);
  useEffect(() => {
    if (!chiudibile || !id) return;
    const daAncora = () => {
      if (window.location.hash === ancora) setAperta(true);
    };
    const fromIndex = (e: Event) => {
      if ((e as CustomEvent<string>).detail === id) setAperta(true);
    };
    window.addEventListener("hashchange", daAncora);
    window.addEventListener(APRI_REGOLA, fromIndex);
    return () => {
      window.removeEventListener("hashchange", daAncora);
      window.removeEventListener(APRI_REGOLA, fromIndex);
    };
  }, [chiudibile, id, ancora]);
  const det = useQuery({
    queryKey: ["chi-approva", "policy", id],
    queryFn: () => whoApprovesApi.get(id!),
    enabled: !!id,
  });
  const choices = useQuery({
    queryKey: ["chi-approva", "approvers"],
    queryFn: whoApprovesApi.approvers,
    staleTime: 60_000,
  });
  const p = det.data;
  const creating = !id;
  // Arrivati con l'ancora (anche da un'altra pagina): a regola caricata la si apre e la si porta in vista.
  useEffect(() => {
    if (!p || !id || window.location.hash !== `#chi-approva-${id}`) return;
    setAperta(true);
    requestAnimationFrame(() => document.getElementById(`chi-approva-${id}`)?.scrollIntoView({ block: "start" }));
  }, [p, id]);
  const saved: Rules = useMemo(
    () =>
      p
        ? { outcomes: { ...p.rules.outcomes }, rules: copyRules(p.rules.rules), due_days: p.rules.due_days ?? 0 }
        : emptyRules(),
    [p],
  );
  const { draft, setDraft, dirty, discard } = useDraft<Rules>(
    saved,
    id ? `chi-approva.${id}.v${p?.version ?? 0}` : `chi-approva.nuova.${stage}`,
  );
  const [published, setPublished] = useState(false);
  // «Torna a questa versione»: la versione da cui è partita la modifica in corso.
  const [restoredFrom, setRestoredFrom] = useState<number | null>(null);
  const [esito, setOutcome] = useState<Esito | null>(null);
  const canEdit = creating ? !!canCreate : !!p?.can_edit;
  // Si legge come tabella di etichette; «Modifica» apre i selettori (una bozza aperta li tiene aperti).
  const [editing, setEditing] = useState(false);
  // Esiti, scadenza, versioni e ultime modifiche stanno in un gruppo chiuso; una regola in modifica lo apre.
  const edit = canEdit && (editing || dirty || creating);
  // Il gruppo dei dettagli non è controllato da React: si apre da solo quando la regola entra in modifica per
  // scelta («Modifica», «Torna a questa versione», regola nuova), non per la bozza che si ricarica all'apertura
  // della pagina (per un attimo «dirty» è vero e li aprirebbe tutti).
  const detailsRef = useRef<HTMLDetailsElement>(null);
  const intendedOpening = canEdit && (editing || creating);
  useEffect(() => {
    if (intendedOpening) setAperta(true);
    if (intendedOpening && detailsRef.current && !detailsRef.current.open) detailsRef.current.open = true;
  }, [intendedOpening]);
  const kind = p?.thresholds ?? (stage === "@gate_override" ? "none" : "risk");
  // La condizione libera delle regole: a parole con i nomi dei dati del tipo (solo se la politica vale per un tipo).
  const factType = p?.fact_type || undefined;
  const typeFacts = useTypeFacts(factType);
  // Senza un tipo solo (budget, trasferimenti) la condizione usa i dati comuni ai tipi coinvolti.
  const factTypes = factType ? [] : (p?.fact_types ?? []);
  const common = useCommonFacts(factTypes);
  const area = p?.area ?? areaOfStage(stage);
  const allFacts = useMemo<FactInfo[]>(() => {
    const standard = factType ? typeFacts.facts : common.facts;
    if (area !== "project_gate") return standard;
    return [
      {
        key: "plan_phase",
        kind: "text",
        name: t("projects.governance.phase"),
        source: "module",
        values: planPhaseNames,
        openValues: true,
      },
      { key: "change_authorized", kind: "bool", name: t("projects.governance.authorized"), source: "module" },
      ...standard.filter((f) => !["plan_phase", "change_authorized"].includes(f.key)),
    ];
  }, [factType, typeFacts.facts, common.facts, area, t]);
  const factNames = useMemo(
    () => Object.fromEntries(allFacts.map((f) => [f.key, f.name || humanFact(f.key)])),
    [allFacts],
  );
  const valueNames = useMemo(() => factValueNames(allFacts), [allFacts]);
  const ifText = (src: string) =>
    t("whoApproves.approva.condizione.se", { condition: phrase(src, factNames, valueNames) });
  const fmt: Fmt = { say, money, kind, levels, context: draft.rules, ifText, area };
  const names = useMemo(() => {
    const m: Record<string, string> = { ...(p?.names ?? {}) };
    for (const r of choices.data?.roles ?? []) m[`role:${r.key}`] = r.name;
    for (const b of choices.data?.bodies ?? []) m[`body:${b.key}`] = b.name;
    for (const g of choices.data?.groups ?? []) m[`group:${g.key}`] = g.name;
    return m;
  }, [p, choices.data]);
  const nameOf = (a: Approver) => names[approverKey(a)] ?? missingText(a, say);
  // In lettura le soglie con le stesse firme sono un caso solo; in modifica si vedono tutte, come sono salvate.
  const readRules = mergeSameSteps(saved.rules, kind);
  const shownRules = edit ? draft.rules : readRules;
  const inForce = edit ? draft.rules : saved.rules;
  const sameSigners = mergeSameSteps(inForce, kind).length < inForce.length;
  const readFmt: Fmt = { ...fmt, context: readRules };
  const incomplete =
    draft.rules.some((r) =>
      r.steps.some((s) => s.approvers.some((a) => !(a.role ?? a.body ?? a.group ?? a.member ?? "").trim())),
    ) || hasEmptyIf(draft.rules);
  const clean: Rules = { outcomes: draft.outcomes, rules: cleanRules(draft.rules), due_days: draft.due_days ?? 0 };
  const sig = JSON.stringify(clean);
  const debounced = useDebounced(sig, 350);
  const preview = useQuery({
    queryKey: ["chi-approva", "preview", id, debounced],
    queryFn: () => whoApprovesApi.preview(id!, JSON.parse(debounced) as Rules),
    enabled: !!id && canEdit && (dirty || creating) && !incomplete,
    retry: false,
  });
  const save = useSingleSubmission({
    mutationFn: () =>
      creating
        ? whoApprovesApi.create(stage!, clean)
        : whoApprovesApi.save(id!, p!.version, clean, restoredFrom ?? undefined),
    onSuccess: (d) => {
      // Un solo punto che legge l'esito del salvataggio di un ripristino (configHub/restore.tsx).
      setOutcome(restoredFrom !== null ? restoreOutcome(d, t("whoApproves.approva.published")) : null);
      setRestoredFrom(null);
      // Quattro occhi: chi non amministra prepara la modifica (202), l'iter resta com'è finché non è approvata.
      if (isProposed(d)) {
        void qc.invalidateQueries({ queryKey: ["config-proposals"] });
        setEditing(false);
        return;
      }
      qc.setQueryData(["chi-approva", "policy", d.id], d);
      void qc.invalidateQueries({ queryKey: ["chi-approva", "list"] });
      void qc.invalidateQueries({ queryKey: ["chi-approva", "history", d.id] });
      setPublished(true);
      setEditing(false);
      onSaved?.();
    },
  });
  useEffect(() => {
    if (dirty) setPublished(false);
  }, [dirty]);
  if (id && det.isPending) return <Loading className="text-muted" />;
  if (id && det.error) return <ErrorNote error={det.error} />;
  const setRules = (rules: Rule[]) => setDraft({ ...draft, rules });
  const title = whereText(p, stage);
  if (creating && !canEdit) {
    return (
      <section
        className="flex min-w-0 flex-col gap-1 border-b-2 border-rule pb-1.5"
        aria-label={title}
        data-testid="chi-approva-politica"
      >
        <h3 className="m-0 text-[15px] font-semibold">{title}</h3>
        <p className="m-0 text-[12.5px] text-muted">{t("whoApproves.approva.noneChosen")}</p>
      </section>
    );
  }
  const chiusa = chiudibile && !aperta && !creating;
  const titolo = chiudibile ? (
    <h3 className="m-0 text-[15px] font-semibold">
      <button
        type="button"
        aria-expanded={!chiusa}
        className="touch-44 inline-flex items-baseline gap-1.5 text-left font-semibold md:min-h-0"
        onClick={() => setAperta(chiusa)}
        data-testid="chi-approva-apri"
      >
        <span aria-hidden="true" className={`inline-block w-2 text-muted ${chiusa ? "" : "rotate-90"}`}>
          ›
        </span>
        {title}
      </button>
    </h3>
  ) : (
    <h3 className="m-0 text-[15px] font-semibold">{title}</h3>
  );
  if (chiusa) {
    return (
      <section
        id={ancora.slice(1)}
        className="scroll-mt-4 flex min-w-0 flex-col gap-0.5 border-b border-hair pb-1.5"
        aria-label={title}
        data-testid="chi-approva-politica"
      >
        {titolo}
        <span className="flex min-w-0 flex-col gap-0.5 pl-3.5">
          <Summary rules={readRules} fmt={readFmt} nameOf={nameOf} />
          {/* Al caricamento la bozza è vuota per un attimo («dirty» senza regole): non è una bozza vera. */}
          {dirty && draft.rules.length > 0 && (
            <span className="text-[12px] font-semibold text-flag">{t("whoApproves.approva.draftOpen")}</span>
          )}
        </span>
      </section>
    );
  }
  return (
    <section
      id={id ? `chi-approva-${id}` : undefined}
      className="scroll-mt-4 flex min-w-0 flex-col gap-3"
      aria-label={title}
      data-testid="chi-approva-politica"
    >
      <div className="flex flex-col gap-1 border-b-2 border-rule pb-1.5">
        <div className="flex flex-wrap items-center justify-between gap-2">
          {titolo}
          {canEdit && !edit && (
            <button type="button" className="btn" onClick={() => setEditing(true)}>
              {t("whoApproves.approva.modifica")}
            </button>
          )}
        </div>
        {p && <Managers p={p} />}
        {creating && <p className="m-0 text-[12.5px] text-muted">{t("whoApproves.approva.toCreate")}</p>}
      </div>
      {p && p.open_requests > 0 && (
        <p className="m-0 text-[12.5px] text-muted">
          {t("whoApproves.approva.openNow", { count: p.open_requests, ...whatOf(fmt, p.open_requests) })}
        </p>
      )}
      <AmbiguousBodies rules={edit ? draft.rules : saved.rules} ambiguous={p?.ambiguous ?? {}} />
      <ThresholdTable
        rules={shownRules}
        edit={edit}
        fmt={edit ? fmt : readFmt}
        needsSteps={p?.needs_steps ?? true}
        gateFacts={area === "project_gate" ? allFacts : undefined}
        factType={factType}
        factTypes={factTypes}
        nameOf={nameOf}
        names={names}
        roles={choices.data?.roles ?? []}
        bodies={choices.data?.bodies ?? []}
        groups={choices.data?.groups ?? []}
        ambiguous={p?.ambiguous ?? {}}
        onChange={setRules}
      />
      {sameSigners && (
        <p className="m-0 text-[12.5px] text-muted" data-testid="chi-approva-stesse-firme">
          {t("whoApproves.approva.sameSigners")}
        </p>
      )}
      {!edit && choices.isFetched && hasMissing(saved.rules, names) && (
        <p className="m-0 text-[12.5px] font-semibold text-flag" data-testid="chi-approva-manca">
          {t(canEdit ? "whoApproves.approva.missing.fix" : "whoApproves.approva.missing.ask")}
        </p>
      )}
      <details
        ref={detailsRef}
        className="min-w-0 border-t border-hair pt-1.5 text-[12.5px]"
        data-testid="chi-approva-dettagli"
      >
        <summary className="touch-44 inline-flex cursor-pointer items-center text-muted">
          {t("whoApproves.approva.dettagli")}
        </summary>
        <div className="mt-2 flex min-w-0 flex-col gap-3">
          {p?.has_outcomes && (
            <OutcomesLine
              outcomes={edit ? draft.outcomes : saved.outcomes}
              phases={p.phases}
              edit={edit}
              onChange={(outcomes) => setDraft({ ...draft, outcomes })}
            />
          )}
          {(p || creating) && (
            <DueDays
              value={(edit ? draft.due_days : saved.due_days) ?? 0}
              edit={edit}
              onChange={(due_days) => setDraft({ ...draft, due_days })}
            />
          )}
          {p && (
            <History
              id={p.id}
              nameOf={nameOf}
              fmt={fmt}
              canRestore={canEdit}
              onRestore={(v) => {
                setDraft({
                  outcomes: { ...v.rules.outcomes },
                  rules: copyRules(v.rules.rules),
                  due_days: v.rules.due_days ?? 0,
                });
                setRestoredFrom(v.version);
                setPublished(false);
                setEditing(true);
              }}
            />
          )}
          {p && canEdit && <LatestChanges area="approvals" kind="approval_policy" objectKey={p.id} />}
        </div>
      </details>
      {edit && (
        <ChangesBar
          dirty={dirty || creating}
          incomplete={incomplete}
          incompleteText={
            hasEmptyIf(draft.rules)
              ? t("whoApproves.approva.condizione.incomplete")
              : t("whoApproves.approva.incomplete")
          }
          changes={
            creating
              ? [t("whoApproves.approva.cambia.nuova")]
              : (preview.data?.changes.filter((c) => c.code !== "step_without_people").map((c) => changeText(c, fmt)) ??
                [])
          }
          warnings={
            creating
              ? []
              : (preview.data?.changes ?? [])
                  .filter((c) => c.code === "step_without_people")
                  .map((c) => ({ text: changeText(c, fmt), link: stepWithoutPeopleLink(c.params ?? {}) }))
          }
          loading={!creating && (preview.isFetching || debounced !== sig)}
          previewError={preview.error}
          error={save.error}
          pending={save.isPending}
          published={published && !dirty}
          onPublish={() => save.mutate()}
          onDiscard={() => {
            discard();
            save.reset();
            setEditing(false);
            setRestoredFrom(null);
          }}
        />
      )}
      {edit && restoredFrom !== null && (
        <p role="status" className="m-0 text-[12.5px] text-muted" data-testid="chi-approva-ripristino">
          {t("settings.torna.politica.uploaded", { n: restoredFrom })}
        </p>
      )}
      {!edit &&
        published &&
        (esito ? (
          <RestoreOutcome esito={esito} />
        ) : (
          <p role="status" className="m-0 text-[12.5px] text-ok">
            {t("whoApproves.approva.published")}
          </p>
        ))}
      {edit && <Advanced rules={draft.rules} fmt={fmt} onChange={setRules} />}
    </section>
  );
}

/** «Lo gestisce: Finanza e PMO, gruppo Finanza» e, per chi non può modificare, la sola lettura. */
function Managers({ p }: { p: PolicyDetail }) {
  const t = useT();
  // I responsabili veri con quante persone sono (gruppo: «Sicurezza (4 persone)»); i ruoli come prima.
  const who = p.managed_by
    .map((m) =>
      m.owner && m.kind === "group"
        ? t("owners.owns.group", { name: m.name, people: t("owners.people", { count: m.people ?? 0 }) })
        : m.kind === "group"
          ? t("whoApproves.approva.manages.gruppo", { name: m.name })
          : m.name,
    )
    .join(", ");
  return (
    <p className="m-0 flex flex-wrap items-baseline gap-x-2 text-[12.5px]" data-testid="chi-approva-gestisce">
      <span>{t("whoApproves.approva.manages", { who: who || t("whoApproves.approva.manages.admin") })}</span>
      {!p.can_edit && <span className="font-semibold text-muted">{t("whoApproves.approva.readOnly")}</span>}
    </p>
  );
}

type TableProps = {
  rules: Rule[];
  edit: boolean;
  fmt: Fmt;
  needsSteps: boolean;
  /** Tipo i cui dati si usano nella condizione libera; senza, la condizione non si scrive qui. */
  gateFacts?: FactInfo[];
  factType?: string;
  /** Senza tipo unico: i tipi coinvolti, di cui si usano i dati comuni. */
  factTypes?: string[];
  nameOf: (a: Approver) => string;
  names: Record<string, string>;
  roles: Choice[];
  bodies: Choice[];
  groups: Choice[];
  /** "body:<tipo>" → gli organi di quel tipo, quando sono più d'uno. */
  ambiguous: Record<string, Choice[]>;
  onChange: (r: Rule[]) => void;
};

/** La tabella delle soglie: «Quando» e «Chi approva, in ordine». Sul telefono le righe vanno a capo. */
function ThresholdTable({
  rules,
  edit,
  fmt,
  needsSteps,
  gateFacts,
  factType,
  factTypes = [],
  nameOf,
  names,
  roles,
  bodies,
  groups,
  ambiguous,
  onChange,
}: TableProps) {
  const t = useT();
  const set = (i: number, r: Rule) => onChange(rules.map((x, j) => (j === i ? r : x)));
  const thresholds = fmt.kind === "amount" || fmt.kind === "risk";
  // Le regole con condizione libera: si scrivono dove il tipo dei dati è noto; quelle già scritte si possono sempre togliere.
  const canIf = !!factType || factTypes.length > 0;
  return (
    <div className="flex min-w-0 flex-col gap-2">
      {gateFacts && (
        <div
          className="flex flex-col gap-2 rounded-md border border-hair bg-sel/40 p-3 text-[13px]"
          data-testid="gate-policy"
        >
          <span>{t("projects.governance.policyHint")}</span>
          {edit && (
            <>
              <label className="flex flex-wrap items-center gap-2 font-semibold">
                {t("projects.governance.addPhase")}
                <Select
                  className="field max-w-full"
                  value=""
                  onChange={(e) => onChange(addPhaseRule(rules, e.target.value))}
                >
                  <option value="">{t("projects.governance.newPhase")}</option>
                  {planPhaseNames.map((name) => (
                    <option value={name} key={name}>
                      {name}
                    </option>
                  ))}
                </Select>
              </label>
              <span className="text-muted">{t("projects.governance.evidence")}</span>
            </>
          )}
        </div>
      )}
      <table className="block w-full border-collapse text-[13px] md:table">
        <thead className="hidden md:table-header-group">
          <tr>
            <th scope="col" className="label w-56 border-b border-rule py-1.5 pr-3 text-left">
              {t("whoApproves.approva.col.quando")}
            </th>
            <th scope="col" className="label border-b border-rule py-1.5 text-left">
              {t("whoApproves.approva.col.chi")}
            </th>
          </tr>
        </thead>
        <tbody className="block md:table-row-group">
          {rules.map((r, i) => {
            const label = thresholdLabel(rules, i, fmt);
            return (
              <tr
                key={i}
                className="flex flex-col gap-2 border-b border-hair py-2.5 md:table-row"
                data-testid="chi-approva-soglia"
              >
                <th scope="row" className="block text-left align-top font-semibold md:table-cell md:py-2.5 md:pr-3">
                  {edit && thresholds && !isBare(r.when) ? (
                    <BoundEditor rule={r} n={i + 1} fmt={fmt} onChange={(w) => set(i, { ...r, when: w })} />
                  ) : edit && hasIf(r.when) ? null : (
                    <span>{label}</span>
                  )}
                  {edit && canIf && (i < rules.length - 1 || !isBare(r.when)) && (
                    <IfEditor
                      gateFacts={gateFacts}
                      rule={r}
                      n={i + 1}
                      type={factType}
                      types={factTypes}
                      onChange={(w) => set(i, { ...r, when: w })}
                    />
                  )}
                  {edit && gateFacts && hasIf(r.when) && rules.length > 2 && (
                    <span className="flex gap-2">
                      {([-1, 1] as const).map((dir) => (
                        <button
                          key={dir}
                          type="button"
                          className="btn min-h-11 min-w-11"
                          disabled={!r.when.if?.trim() || !rules[i + dir]?.when.if?.trim()}
                          aria-label={t(dir < 0 ? "projects.governance.up" : "projects.governance.down", { n: i + 1 })}
                          onClick={() => onChange(changeOrder(rules, i, dir))}
                        >
                          {dir < 0 ? "↑" : "↓"}
                        </button>
                      ))}
                    </span>
                  )}
                  {edit && (thresholds || hasIf(r.when)) && rules.length > 1 && (
                    <button
                      type="button"
                      className="touch-44 mt-1 block text-[12px] font-normal text-muted underline hover:text-danger"
                      onClick={() => onChange(rules.filter((_, j) => j !== i))}
                    >
                      {t("whoApproves.approva.dropThreshold", { soglia: label })}
                    </button>
                  )}
                </th>
                <td className="block min-w-0 align-top md:table-cell md:py-2.5">
                  {edit && gateFacts && <SignatureChoice rule={r} name={String(i)} onChange={(x) => set(i, x)} />}
                  <StepsCell
                    projectGate={!!gateFacts}
                    automatic={!!r.automatic}
                    steps={r.steps}
                    edit={edit}
                    needsSteps={needsSteps}
                    nameOf={nameOf}
                    names={names}
                    roles={roles}
                    bodies={bodies}
                    groups={groups}
                    ambiguous={ambiguous}
                    label={label}
                    onChange={(steps) => set(i, { ...r, steps })}
                  />
                </td>
              </tr>
            );
          })}
        </tbody>
      </table>
      {edit && thresholds && (
        <button type="button" className="btn self-start" onClick={() => onChange(addThreshold(rules, fmt))}>
          {t("whoApproves.approva.addThreshold")}
        </button>
      )}
      {edit && !thresholds && canIf && (
        <button type="button" className="btn self-start" onClick={() => onChange(addConditionRule(rules))}>
          {t("whoApproves.approva.condizione.addRule")}
        </button>
      )}
    </div>
  );
}

/**
 * La condizione libera di una regola («Solo se la dimensione è grande»): un pulsante la apre, poi si scrive con
 * le frasi del costruttore di condizioni, gli stessi dati delle regole di processo. Si combina con le soglie: tutte vere.
 */
function IfEditor({
  gateFacts,
  rule,
  n,
  type,
  types = [],
  onChange,
}: {
  gateFacts?: FactInfo[];
  rule: Rule;
  n: number;
  type?: string;
  types?: string[];
  onChange: (w: Rule["when"]) => void;
}) {
  const t = useT();
  const common = useCommonFacts(type ? [] : types);
  if (!hasIf(rule.when)) {
    return (
      <button
        type="button"
        className="touch-44 mt-1 block text-[12.5px] font-normal text-accent underline"
        onClick={() => onChange({ ...rule.when, if: "" })}
      >
        {t("whoApproves.approva.condizione.add", { n })}
      </button>
    );
  }
  return (
    <div
      className="mt-1 flex min-w-0 flex-col gap-1 border border-hair border-l-2 border-l-accent px-2.5 py-2 font-normal"
      data-testid="chi-approva-condizione"
    >
      <ConditionBuilder
        label={t("whoApproves.approva.condizione.titolo", { n })}
        value={rule.when.if ?? ""}
        onChange={(v) => onChange({ ...rule.when, if: v })}
        {...(gateFacts ? { facts: gateFacts } : type ? { type } : { facts: common.facts, count: common.count })}
        empty={t("whoApproves.approva.condizione.vuota")}
      />
      <button
        type="button"
        className="touch-44 inline-flex items-center self-start text-[12px] text-muted underline hover:text-danger"
        onClick={() => {
          const { if: _unused, ...rest } = rule.when;
          onChange(rest);
        }}
      >
        {t("whoApproves.approva.condizione.drop", { n })}
      </button>
    </div>
  );
}

/** «Fino a [50000] €», «Oltre [ ]» o entrambi; per il rischio con i livelli, un menu. */
function BoundEditor({
  rule,
  n,
  fmt,
  onChange,
}: {
  rule: Rule;
  n: number;
  fmt: Fmt;
  onChange: (w: Rule["when"]) => void;
}) {
  const t = useT();
  const { lte, gt } = boundsOf(rule.when, fmt.kind);
  const field = (which: "lte" | "gt", v: number | undefined) => {
    const label = t(which === "lte" ? "whoApproves.approva.fino" : "whoApproves.approva.beyond");
    const aria = t("whoApproves.approva.thresholdValue", { n, cosa: label });
    if (fmt.kind === "risk" && fmt.levels && fmt.levels.length > 0) {
      return (
        <Select
          className="field w-auto py-1"
          aria-label={aria}
          value={v == null ? "" : String(v)}
          onChange={(e) =>
            onChange(setBound(rule.when, which, fmt.kind, e.target.value === "" ? undefined : Number(e.target.value)))
          }
        >
          {fmt.levels.map((l) => (
            <option key={l.score} value={String(l.score)}>
              {l.name}
            </option>
          ))}
        </Select>
      );
    }
    return (
      <span className="inline-flex items-center gap-1">
        <input
          className="field w-28 py-1 tabular"
          inputMode="numeric"
          aria-label={aria}
          value={fmt.kind === "amount" ? euroInput(v) : v == null ? "" : String(v)}
          onChange={(e) =>
            onChange(
              setBound(
                rule.when,
                which,
                fmt.kind,
                fmt.kind === "amount"
                  ? parseEuro(e.target.value)
                  : e.target.value.trim() === ""
                    ? undefined
                    : Number(e.target.value),
              ),
            )
          }
        />
        {fmt.kind === "amount" && <span className="font-normal text-muted">€</span>}
      </span>
    );
  };
  return (
    <span className="flex flex-wrap items-center gap-x-2 gap-y-1 font-normal">
      {gt != null && (
        <>
          <span>{t("whoApproves.approva.beyond")}</span>
          {field("gt", gt)}
        </>
      )}
      {lte != null && (
        <>
          <span>{gt != null ? t("whoApproves.approva.andUntil") : t("whoApproves.approva.fino")}</span>
          {field("lte", lte)}
        </>
      )}
      {rule.when.driver && (
        <span className="text-[12px] text-muted">
          {t("whoApproves.approva.threshold.driver", { driver: rule.when.driver })}
        </span>
      )}
    </span>
  );
}

type StepsProps = {
  projectGate: boolean;
  /** Nessuna firma per scelta: non ci sono passi da scrivere. */
  automatic: boolean;
  steps: Step[];
  edit: boolean;
  needsSteps: boolean;
  nameOf: (a: Approver) => string;
  names: Record<string, string>;
  roles: Choice[];
  bodies: Choice[];
  groups: Choice[];
  ambiguous: Record<string, Choice[]>;
  label: string;
  onChange: (s: Step[]) => void;
};

/** I passi in sequenza come etichette («Sponsor → PMO → Comitato investimenti»); in modifica, un selettore per approvatore. */
function StepsCell({
  projectGate,
  automatic,
  steps,
  edit,
  needsSteps,
  nameOf,
  names,
  roles,
  bodies,
  groups,
  ambiguous,
  label,
  onChange,
}: StepsProps) {
  const t = useT();
  if (!edit) {
    if (steps.length === 0) return <span className="text-muted">{noStepsText({ automatic }, say)}</span>;
    return (
      <ol
        className="m-0 flex list-none flex-wrap items-center gap-x-1.5 gap-y-1 p-0"
        aria-label={t("whoApproves.approva.stepsOf", { soglia: label })}
      >
        {steps.map((s, i) => (
          <li key={i} className="inline-flex items-center gap-1.5">
            {i > 0 && (
              <span aria-hidden="true" className="text-muted">
                →
              </span>
            )}
            <span className="inline-flex flex-col border border-rule bg-sel px-2 py-0.5 text-fg">
              {s.approvers.map(nameOf).join(t("whoApproves.approva.e"))}
              {s.independent && (
                <span className="text-[12px] font-semibold text-accent">{t("projects.governance.review")}</span>
              )}
              {/* ogni passo dice se devono firmare tutti o ne basta uno. */}
              {modeText(s, s.approvers.map(nameOf), say) && (
                <span className="text-[12px] text-muted" data-testid="chi-approva-modo-testo">
                  {modeText(s, s.approvers.map(nameOf), say)}
                </span>
              )}
            </span>
            {s.approvers.some((a) => ambiguous[approverKey(a)]) && (
              <span className="text-[12px] font-semibold text-flag">{t("committees.organi.ambiguousShort")}</span>
            )}
          </li>
        ))}
      </ol>
    );
  }
  if (automatic) return null;
  const setStep = (i: number, approvers: Approver[]) =>
    onChange(
      approvers.length === 0
        ? steps.filter((_, j) => j !== i)
        : steps.map((s, j) => (j === i ? { ...s, approvers } : s)),
    );
  const setMode = (i: number, mode: StepMode) => onChange(steps.map((s, j) => (j === i ? { ...s, mode } : s)));
  return (
    // Come in lettura: i passi uno dopo l'altro, con la freccia; sul telefono uno sotto l'altro.
    <ol
      className="m-0 flex min-w-0 list-none flex-col gap-2 p-0 md:flex-row md:flex-wrap md:items-start"
      aria-label={t("whoApproves.approva.stepsOf", { soglia: label })}
    >
      {steps.length === 0 && (
        <li className="self-center text-muted">
          {needsSteps ? t("whoApproves.approva.serveUnPasso") : t("whoApproves.approva.noApproval")}
        </li>
      )}
      {steps.map((s, i) => (
        <li key={i} className="flex min-w-0 items-start gap-2">
          {i > 0 && (
            <span aria-hidden="true" className="hidden pt-7 text-muted md:inline">
              →
            </span>
          )}
          <div className="flex min-w-0 flex-1 flex-col gap-1.5 border border-hair border-l-2 border-l-accent px-2.5 py-2">
            <span className="label text-muted">{t("whoApproves.approva.passoN", { n: i + 1 })}</span>
            {s.approvers.map((a, k) => (
              <div key={k} className="flex min-w-0 flex-wrap items-center gap-2">
                {k > 0 && <span className="text-[12px] text-muted">{t("whoApproves.approva.setA")}</span>}
                <ApproverPicker
                  value={a}
                  n={i + 1}
                  names={names}
                  roles={roles}
                  bodies={bodies}
                  groups={groups}
                  ambiguous={ambiguous}
                  onChange={(v) =>
                    setStep(
                      i,
                      s.approvers.map((x, j) => (j === k ? v : x)),
                    )
                  }
                />
                <button
                  type="button"
                  className="touch-44 inline-flex items-center text-[12px] text-muted underline hover:text-danger"
                  aria-label={t("whoApproves.approva.dropApprover", { name: nameOf(a), n: i + 1 })}
                  onClick={() =>
                    setStep(
                      i,
                      s.approvers.filter((_, j) => j !== k),
                    )
                  }
                >
                  {t("whoApproves.approva.drop")}
                </button>
              </div>
            ))}
            <button
              type="button"
              className="touch-44 inline-flex items-center self-start text-[12.5px] text-accent underline"
              onClick={() => setStep(i, [...s.approvers, { role: "" }])}
            >
              {t("whoApproves.approva.addSet")}
            </button>
            {/* «devono firmare tutti» è la scelta iniziale; «ne basta uno» chiude il passo alla prima firma. */}
            <fieldset className="m-0 flex flex-col gap-0.5 border-0 p-0" data-testid="chi-approva-modo">
              <legend className="label mb-0.5 text-muted">{t("whoApproves.approva.modo.titolo")}</legend>
              {(["all", "any"] as const).map((m) => (
                <label key={m} className="flex min-h-[44px] items-center gap-2 text-[13px] md:min-h-0">
                  <input
                    type="radio"
                    disabled={s.independent && m === "all"}
                    name={`modo-${label}-${i}`}
                    checked={(s.mode ?? "all") === m}
                    onChange={() => setMode(i, m)}
                  />
                  {t(m === "all" ? "whoApproves.approva.modo.tutti" : "whoApproves.approva.modo.uno")}
                </label>
              ))}
              {modeText(s, s.approvers.map(nameOf), say) && (
                <span className="text-[12px] text-muted">{modeText(s, s.approvers.map(nameOf), say)}</span>
              )}
            </fieldset>
            {projectGate && (
              <div className="max-w-xs text-[12.5px]">
                <label className="flex min-h-11 items-center gap-2 font-semibold md:min-h-7">
                  <input
                    type="checkbox"
                    className="size-4 shrink-0"
                    checked={!!s.independent}
                    data-testid="gate-independent"
                    disabled={!s.independent && s.approvers.some((a) => !!a.body)}
                    onChange={(e) =>
                      onChange(
                        steps.map((st, j) =>
                          i !== j
                            ? st
                            : { ...st, independent: e.target.checked, mode: e.target.checked ? "any" : st.mode },
                        ),
                      )
                    }
                  />
                  {t("projects.governance.review")}
                </label>
                {s.independent && <span className="text-muted">{t("projects.governance.reviewRule")}</span>}
              </div>
            )}
          </div>
        </li>
      ))}
      <li className="md:self-center">
        <button
          type="button"
          className="touch-44 inline-flex items-center text-[12.5px] font-semibold text-accent underline"
          onClick={() => onChange([...steps, { approvers: [{ role: "" }], mode: "all" }])}
        >
          {t("whoApproves.approva.addAfter")}
        </button>
      </li>
    </ol>
  );
}

/** Un solo selettore per ruoli e organi (per nome); «Una persona precisa…» apre la ricerca delle persone. */
function ApproverPicker({
  value,
  n,
  names,
  roles,
  bodies,
  groups,
  ambiguous,
  onChange,
}: {
  value: Approver;
  n: number;
  names: Record<string, string>;
  roles: Choice[];
  bodies: Choice[];
  groups: Choice[];
  ambiguous: Record<string, Choice[]>;
  onChange: (a: Approver) => void;
}) {
  const t = useT();
  const key = approverKey(value);
  const options: Opt[] = [
    ...uniqueRoleNames(roles, value.role).map((r) => ({
      value: `role:${r.key}`,
      label: r.name,
      group: t("whoApproves.approva.gruppo.ruoli"),
    })),
    ...bodies.map((b) => ({ value: `body:${b.key}`, label: b.name, group: t("whoApproves.approva.gruppo.organi") })),
    ...groups.map((g) => ({ value: `group:${g.key}`, label: g.name, group: t("whoApproves.approva.gruppo.gruppi") })),
    { value: "member:", label: t("whoApproves.approva.unaPersona"), group: t("whoApproves.approva.gruppo.persone") },
  ];
  // Un ruolo o un organo che non c'è più resta visibile, segnalato.
  if ((value.role || value.body || value.group) && !options.some((o) => o.value === key))
    options.unshift({ value: key, label: names[key] ?? missingText(value, say) });
  const picked = value.member !== undefined ? "member:" : value.role || value.body || value.group ? key : "";
  return (
    <>
      <OptionSelect
        className="field w-auto min-w-48 max-w-full py-1"
        aria-label={t("whoApproves.approva.approverChoice", { n })}
        options={options}
        placeholder={t("whoApproves.approva.choose")}
        value={picked}
        onChange={(v) =>
          onChange(
            v.startsWith("role:")
              ? { role: v.slice(5) }
              : v.startsWith("body:")
                ? { body: v.slice(5) }
                : v.startsWith("group:")
                  ? { group: v.slice(6) }
                  : { member: "" },
          )
        }
      />
      {ambiguous[key] && (
        <span className="basis-full text-[12px] font-semibold text-flag">
          {t("committees.organi.ambiguous", { names: ambiguous[key].map((b) => b.name).join(", ") })}
        </span>
      )}
      {value.member !== undefined && (
        <EntitySelect
          kind="member"
          className="field w-auto min-w-48 max-w-full py-1"
          aria-label={t("whoApproves.approva.personChoice", { n })}
          value={value.member}
          hints={value.member ? { [value.member]: names[`member:${value.member}`] ?? "" } : undefined}
          filter={(o) => !o.requester}
          onChange={(v) => onChange({ member: v })}
        />
      )}
    </>
  );
}

/** Gli esiti in frase: «Se approvata passa in «Pianificazione»». */
/** Scadenza della decisione in giorni lavorativi: passata, chi decide, chi ha chiesto e i responsabili ricevono l'avviso. */
function DueDays({ value, edit, onChange }: { value: number; edit: boolean; onChange: (n: number) => void }) {
  const t = useT();
  if (!edit)
    return (
      <p className="m-0 text-[12.5px] text-muted">
        {value > 0
          ? t("whoApproves.approva.scadenza.giorni", { count: value })
          : t("whoApproves.approva.scadenza.nessuna")}
      </p>
    );
  return (
    <label className="flex flex-wrap items-center gap-2 text-[13px]">
      <span>{t("whoApproves.approva.scadenza.label")}</span>
      <input
        className="field w-20 py-1 tabular"
        type="number"
        min={0}
        max={60}
        inputMode="numeric"
        value={value || ""}
        placeholder="0"
        onChange={(e) => onChange(Math.max(0, Math.min(60, Math.round(Number(e.target.value) || 0))))}
      />
      <span className="text-[12.5px] text-muted">{t("whoApproves.approva.scadenza.aiuto")}</span>
    </label>
  );
}

function OutcomesLine({
  outcomes,
  phases,
  edit,
  onChange,
}: {
  outcomes: Rules["outcomes"];
  phases: string[];
  edit: boolean;
  onChange: (o: Rules["outcomes"]) => void;
}) {
  const t = useT();
  const keys = ["approve", "reject", "defer"] as const;
  if (!edit) {
    return (
      <ul className="m-0 flex list-none flex-col gap-0.5 p-0 text-[13px]" data-testid="chi-approva-esiti">
        {keys.map((k) => (
          <li key={k}>
            {outcomes[k]
              ? t(`whoApproves.approva.esito.${k}`, { phase: outcomes[k] })
              : t(`whoApproves.approva.esito.${k}.resta`)}
          </li>
        ))}
      </ul>
    );
  }
  return (
    <fieldset className="m-0 flex flex-col gap-1.5 border-0 p-0" data-testid="chi-approva-esiti">
      <legend className="label mb-1">{t("whoApproves.approva.esiti")}</legend>
      {keys.map((k) => (
        <label key={k} className="flex flex-wrap items-center gap-2 text-[13px]">
          <span>{t(`whoApproves.approva.esitoLabel.${k}`)}</span>
          <Select
            className="field w-auto py-1"
            value={outcomes[k]}
            onChange={(e) => onChange({ ...outcomes, [k]: e.target.value })}
          >
            <option value="">{t("whoApproves.approva.esito.nessuna")}</option>
            {outcomes[k] && !phases.includes(outcomes[k]) && <option value={outcomes[k]}>{outcomes[k]}</option>}
            {phases.map((ph) => (
              <option key={ph} value={ph}>
                {ph}
              </option>
            ))}
          </Select>
        </label>
      ))}
    </fieldset>
  );
}

type BarProps = {
  dirty: boolean;
  incomplete: boolean;
  incompleteText: string;
  changes: string[];
  /** passi che nessuno potrebbe fare; si pubblica solo confermando («Pubblica lo stesso») o correggendo. */
  warnings?: { text: string; link: { to: string; search?: Record<string, string> } }[];
  loading: boolean;
  previewError: unknown;
  error: unknown;
  pending: boolean;
  published: boolean;
  onPublish: () => void;
  onDiscard: () => void;
};

/** «Cosa cambia se pubblichi», in frasi, con Pubblica e Scarta. */
function ChangesBar({
  dirty,
  incomplete,
  incompleteText,
  changes,
  warnings = [],
  loading,
  previewError,
  error,
  pending,
  published,
  onPublish,
  onDiscard,
}: BarProps) {
  const t = useT();
  if (!dirty) {
    return published ? (
      <p role="status" className="m-0 text-[12.5px] text-ok">
        {t("whoApproves.approva.published")}
      </p>
    ) : null;
  }
  const blocked = incomplete || !!previewError || loading;
  return (
    <section
      className="flex min-w-0 flex-col gap-2 border border-hair border-l-2 border-l-accent bg-sel/40 p-3"
      aria-label={t("whoApproves.approva.cambia.titolo")}
      data-testid="chi-approva-cambia"
    >
      <h4 className="m-0 text-[13px] font-semibold">{t("whoApproves.approva.cambia.titolo")}</h4>
      {incomplete ? (
        <p className="m-0 text-[12.5px] text-muted">{incompleteText}</p>
      ) : previewError ? (
        <ErrorNote error={previewError} />
      ) : loading && changes.length === 0 ? (
        <p className="m-0 text-[12.5px] text-muted">{t("whoApproves.approva.cambia.calcolo")}</p>
      ) : (
        <ul className="m-0 flex list-disc flex-col gap-1 pl-5 text-[13px]" aria-live="polite">
          {changes.map((c, i) => (
            <li key={i}>{c}</li>
          ))}
        </ul>
      )}
      {!incomplete && !previewError && warnings.length > 0 && (
        <ul
          className="m-0 flex list-none flex-col gap-1.5 border-l-2 border-flag pl-3 text-[13px]"
          role="alert"
          data-testid="chi-approva-vuoti"
        >
          {warnings.map((w, i) => (
            <li key={i}>
              <span className="font-semibold text-flag">{w.text}</span>{" "}
              <Link
                to={w.link.to}
                search={w.link.search as never}
                className="touch-44 inline-flex items-center text-accent underline"
              >
                {t("whoApproves.approva.cambia.vaiA")}
              </Link>
            </li>
          ))}
        </ul>
      )}
      <div className="flex flex-wrap gap-2">
        <button type="button" className="btn btn-primary" disabled={blocked || pending} onClick={onPublish}>
          {pending
            ? t("whoApproves.approva.publishing")
            : warnings.length > 0
              ? t("whoApproves.approva.cambia.publishAnyway")
              : t("whoApproves.approva.pubblica")}
        </button>
        <button type="button" className="btn" disabled={pending} onClick={onDiscard}>
          {t("whoApproves.approva.discard")}
        </button>
      </div>
      <ErrorNote error={error} />
    </section>
  );
}

/** Lo storico delle versioni: chi e quando. Si legge all'apertura. */
function History({
  id,
  nameOf,
  fmt,
  canRestore,
  onRestore,
}: {
  id: string;
  nameOf: (a: Approver) => string;
  fmt: Fmt;
  canRestore?: boolean;
  onRestore?: (v: PolicyVersion) => void;
}) {
  const t = useT();
  const [open, setOpen] = useState(false);
  const h = useQuery({
    queryKey: ["chi-approva", "history", id],
    queryFn: () => whoApprovesApi.history(id),
    enabled: open,
  });
  const who = (n: string | null) => n ?? t("whoApproves.approva.someone");
  return (
    <details
      className="text-[12.5px]"
      onToggle={(e) => setOpen((e.target as HTMLDetailsElement).open)}
      data-testid="chi-approva-storico"
    >
      <summary className="touch-44 inline-flex cursor-pointer items-center text-muted">
        {t("whoApproves.approva.storico")}
      </summary>
      {h.isPending && open && <Loading className="mt-1 text-muted" rows={2} />}
      <ErrorNote error={h.error} />
      {h.data && (
        <ol className="m-0 mt-1 flex list-none flex-col gap-1 p-0">
          {h.data.items.map((v) => (
            <li key={v.version} className="flex flex-col gap-0.5 border-b border-hair pb-1.5">
              <span className="flex flex-wrap gap-x-2">
                <span className="font-semibold">{t("whoApproves.approva.versione", { n: v.version })}</span>
                {v.current && <span className="text-ok">{t("whoApproves.approva.inForce")}</span>}
                <span className="text-muted">
                  {v.at
                    ? t("whoApproves.approva.writtenBy", { who: who(v.by), when: fmtDateTime(v.at) })
                    : t("whoApproves.approva.iniziale")}
                </span>
                {v.replaced_at && (
                  <span className="text-muted">
                    {t("whoApproves.approva.replacedBy", {
                      who: who(v.replaced_by),
                      when: fmtDateTime(v.replaced_at),
                    })}
                  </span>
                )}
                {canRestore && !v.current && onRestore && (
                  <button
                    type="button"
                    className="inline-flex min-h-11 items-center text-accent underline md:min-h-0"
                    onClick={() => onRestore(v)}
                    data-testid={`chi-approva-torna-v${v.version}`}
                  >
                    {t("settings.torna.politica.button")}
                  </button>
                )}
              </span>
              {/* cosa conteneva la versione: per ogni caso, chi firma e in che ordine (tutti o uno). */}
              <ul
                className="m-0 flex list-none flex-col gap-0.5 p-0 text-[12px]"
                data-testid="chi-approva-storico-passi"
              >
                {(v.rules.rules ?? []).map((r, i, all) => {
                  const line =
                    r.steps.length === 0
                      ? noStepsText(r, say)
                      : r.steps
                          .map((st) => {
                            const ns = st.approvers.map(nameOf);
                            const m = modeText(st, ns, say);
                            return ns.length > 1
                              ? m || ns.join(say("whoApproves.approva.e"))
                              : [ns.join(say("whoApproves.approva.e")), m].filter(Boolean).join(" — ");
                          })
                          .join(" → ");
                  return (
                    <li key={i}>
                      <span className="font-semibold">{thresholdLabel(all, i, { ...fmt, context: all })}</span>
                      <span className="text-muted">
                        {": "}
                        {line}
                      </span>
                    </li>
                  );
                })}
              </ul>
            </li>
          ))}
        </ol>
      )}
    </details>
  );
}

/** Il testo grezzo dei passi per chi lo preferisce o deve incollarlo: chiuso, si applica uscendo dal campo. */
function Advanced({ rules, fmt, onChange }: { rules: Rule[]; fmt: Fmt; onChange: (r: Rule[]) => void }) {
  const t = useT();
  return (
    <details className="text-[12.5px]" data-testid="chi-approva-avanzate">
      <summary className="touch-44 inline-flex cursor-pointer items-center text-muted">
        {t("whoApproves.approva.advanced_f_pl")}
      </summary>
      <p className="m-0 mt-1 text-muted">{t("whoApproves.approva.advancedHelp")}</p>
      {rules.map((r, i) => {
        if (r.automatic) return null;
        const text = stepsText(r.steps);
        const label = thresholdLabel(rules, i, fmt);
        return (
          <label key={`${i}-${text}`} className="mt-1.5 flex flex-col gap-1">
            <span className="text-muted">{t("whoApproves.approva.advancedSteps", { soglia: label })}</span>
            <input
              className="field font-mono text-[12.5px]"
              defaultValue={text}
              onBlur={(e) =>
                e.target.value !== text &&
                onChange(rules.map((x, j) => (j === i ? { ...x, steps: parseSteps(e.target.value) } : x)))
              }
            />
          </label>
        );
      })}
    </details>
  );
}

/** Il tipo di organo con più organi: oggi decide il primo per nome; va scelto quello preciso. */
function AmbiguousBodies({ rules, ambiguous }: { rules: Rule[]; ambiguous: Record<string, Choice[]> }) {
  const t = useT();
  const keys = new Set<string>();
  for (const r of rules)
    for (const st of r.steps) for (const a of st.approvers) if (ambiguous[approverKey(a)]) keys.add(approverKey(a));
  if (keys.size === 0) return null;
  const names = [...keys].map((k) => ambiguous[k].map((b) => b.name).join(t("committees.organi.o"))).join("; ");
  return (
    <p
      className="m-0 max-w-3xl border-l-2 border-flag pl-2.5 text-[13px]"
      role="note"
      data-testid="chi-approva-ambiguo"
    >
      {t("committees.organi.ambiguousWarning", { names })}
    </p>
  );
}

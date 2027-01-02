import { Select } from "../../components/select";
import { Suspense, lazy, useEffect, useMemo, useRef, useState, type ReactNode } from "react";
import { Link, useNavigate, useSearch } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  api,
  ApiError,
  processEditorApi,
  type Definition,
  type ProcessInfo,
  type TransitionRule,
  type Problem,
  type VersionInfo,
} from "../../api";
import { typeOn } from "../../modules";
import { PageHeader, useMe } from "../../shell";
import { managesAll } from "../../api/ownersApi";
import { OwnerLine } from "../../components/OwnersUi";
import { ObjectActions } from "../guided/ReadyActionsLink";
import {
  ErrorNote,
  ROLE_NAMES,
  SectionTitle,
  StageGate,
  ago,
  date,
  Loading,
  useSingleSubmission,
} from "../../components/ui";
import { EmptyState } from "../../components/emptyState";
import { ConditionBuilder } from "../processEditor/ConditionBuilder";
import { describeCondition, factValueNames, humanFact, keyFrom, priorityTies } from "../processEditor/model";
import { Thumbnail } from "../processEditor/Thumbnail";
import { phrase } from "../../configHub/groups";
import { useTypeFacts } from "../../api/configHubApi";
import { useT } from "../../i18n/react";
import { Trans } from "../../i18n/Trans";
import { tr } from "../../i18n/core";
import { DraftBar, useDraft } from "../../configHub/Draft";
import { diffFields } from "../../configHub/differences";
import { VersionFlow, VersionLifecycle, InForceDates, type FlowOptions, type FlowPreview } from "./versions";
import { ProcessGuides } from "./ProcessGuides";
import { LatestChanges } from "../../configHub/LatestChanges";
import { WhoApproves } from "../whoApproves/WhoApproves";
import { RestoreVersion } from "./RestoreVersion";
import { ConfirmStep } from "../../components/ConfirmStep";
import { PublishNow } from "./PublishNow";
import { archiveEffects } from "./processEffects";
import { RestoreOutcome, avoidEditorSave, type Esito } from "../../configHub/restore";
import { BlockTypes } from "../../components/Blocks";
import { grantorsText, useGrantors } from "../../lib/chiConcede";
import { keepInView } from "../../lib/keepInView";

// Configurazione dei processi: elenco con una spiegazione e la
// creazione di un processo; nel dettaglio l'editor visuale della bozza, la lettura
// della definizione in tabelle e, per i casi avanzati, il JSON.

// L'editor visuale si carica alla prima apertura (bundle iniziale più leggero).
const ProcessAlerts = lazy(() => import("../admin/OrgNotices").then((m) => ({ default: m.ProcessAlerts })));
const ProcessEditor = lazy(() => import("../processEditor/Editor"));

const CATEGORY: Record<string, string> = {
  get todo() {
    return tr("settings.processEditor.category.todo");
  },
  get in_progress() {
    return tr("settings.processEditor.category.in_progress");
  },
  get done() {
    return tr("settings.processEditor.category.done");
  },
  get cancelled() {
    return tr("settings.processEditor.category.cancelled");
  },
};
const STATUS: Record<VersionInfo["status"], string> = {
  get draft() {
    return tr("settings.processes.status.draft");
  },
  get scheduled() {
    return tr("settings.versioni.lifecycle.scheduledShort");
  },
  get published() {
    return tr("settings.processes.status.current");
  },
  get superseded() {
    return tr("settings.processes.status.previous");
  },
};

export function Processes() {
  const t = useT();
  const qc = useQueryClient();
  const nav = useNavigate();
  const list = useQuery({ queryKey: ["processes"], queryFn: api.processes });
  const me = useMe();
  // I processi dei moduli spenti restano salvati ma non servono a nessuno finché il modulo non si riaccende.
  const shown = (list.data?.items ?? []).filter((p) => typeOn(me.data, p.type));
  // Creare e importare processi: chi gestisce tutti i processi. Chi ha una delega su alcuni li vede tutti
  // ma apre e modifica solo i suoi (can_edit).
  const canAll = managesAll(me.data, "processes");
  const file = useRef<HTMLInputElement>(null);
  const [creating, setCreating] = useState(false);
  const narrow = useNarrowList();
  const [view, setView] = useState<"elenco" | "mappa">("elenco");
  // Sul telefono la lista è una mappa di schede (la tabella a 6 colonne non ci sta); sul resto si sceglie.
  const mappa = narrow || view === "mappa";
  const imp = useMutation({
    mutationFn: async (f: File) => api.importProcess(JSON.parse(await f.text()), false),
    onSuccess: (r) => {
      qc.invalidateQueries({ queryKey: ["processes"] });
      nav({ to: "/processes/$key", params: { key: r.process.key } });
    },
  });
  return (
    <>
      <PageHeader
        path={t("settings.path.processes")}
        title={t("settings.processes.processes")}
        actions={
          canAll && (
            <>
              <button className="btn btn-primary" onClick={() => setCreating(!creating)} aria-expanded={creating}>
                {t("settings.processes.newProcess")}
              </button>
              <input
                ref={file}
                type="file"
                accept="application/json,.json"
                className="hidden"
                onChange={(e) => {
                  const f = e.target.files?.[0];
                  if (f) imp.mutate(f);
                  e.target.value = "";
                }}
              />
              <button className="btn" onClick={() => file.current?.click()} disabled={imp.isPending}>
                {t("settings.processes.importFromJson")}
              </button>
            </>
          )
        }
      />
      {canAll && creating && <NewProcess items={list.data?.items ?? []} onClose={() => setCreating(false)} />}
      <Intro />
      <p className="mx-4 mt-0 mb-3 max-w-3xl text-[13px] text-muted md:mx-7">
        {t("settings.automazioni.linkPrima")}{" "}
        <Link to="/settings/automations" className="text-accent">
          {t("settings.automazioni.link")}
        </Link>
        .
      </p>
      <div className="mx-4 md:mx-7 flex flex-col gap-2">
        {/* Senza delega niente «operazione non consentita»: si dice cosa serve e a chi chiederlo. */}
        {list.error instanceof ApiError && list.error.status === 403 ? (
          <NoDelegation />
        ) : (
          <ErrorNote error={imp.error ?? list.error} />
        )}
        {imp.error instanceof SyntaxError && <p className="text-danger">{t("settings.common.ilFileNonE")}</p>}
      </div>
      {!narrow && (
        <div role="group" aria-label={t("settings.mappa.vista")} className="mx-4 mb-3 flex gap-2 md:mx-7">
          {(
            [
              ["elenco", t("settings.mappa.elenco")],
              ["mappa", t("settings.mappa.mappa")],
            ] as const
          ).map(([v, label]) => (
            <button
              key={v}
              type="button"
              className={`btn ${view === v ? "btn-primary" : ""}`}
              aria-pressed={view === v}
              onClick={() => setView(v)}
            >
              {label}
            </button>
          ))}
        </div>
      )}
      {mappa && list.data && <ProcessMap items={shown} />}
      <div className={`overflow-x-auto px-4 pb-8 md:px-7 ${mappa ? "hidden" : ""}`}>
        <table className="w-full min-w-[720px] border-collapse tabular">
          <thead>
            <tr className="label h-9 text-left">
              <th scope="col" className="border-b-2 border-rule pr-3">
                {t("settings.processes.processo")}
              </th>
              <th scope="col" className="border-b-2 border-rule px-3">
                {t("settings.common.tipo")}
              </th>
              <th scope="col" className="border-b-2 border-rule px-3 text-right">
                {t("settings.processes.priorita")}
              </th>
              <th scope="col" className="border-b-2 border-rule px-3">
                {t("settings.processes.appliesWhen")}
              </th>
              <th scope="col" className="border-b-2 border-rule px-3">
                {t("settings.processes.versione")}
              </th>
              <th scope="col" className="border-b-2 border-rule pl-3 text-right">
                {t("settings.common.elementi")}
              </th>
            </tr>
          </thead>
          <tbody>
            {shown.map((p) => {
              const cur = p.versions.find((v) => v.status === "published");
              const draft = p.versions.find((v) => v.status === "draft");
              const total = p.versions.reduce((n, v) => n + v.elements, 0);
              // Richieste rimaste su una versione precedente: la migrazione è manuale.
              const stale =
                cur && p.can_edit !== false
                  ? p.versions.filter((v) => v.status === "superseded" && v.elements > 0)
                  : [];
              const staleCount = stale.reduce((n, v) => n + v.elements, 0);
              return (
                <tr key={p.id} className={`border-b border-hair hover:bg-sel/50 ${p.archived ? "text-muted" : ""}`}>
                  <td className="py-2.5 pr-3">
                    {p.can_edit === false ? (
                      <span className="font-medium" data-testid={`processo-chiuso-${p.key}`}>
                        {p.name}
                      </span>
                    ) : (
                      <Link
                        to="/processes/$key"
                        params={{ key: p.key }}
                        className="font-medium text-fg no-underline hover:underline"
                      >
                        {p.name}
                      </Link>
                    )}
                    <span className="ml-2 font-mono text-[11.5px] text-muted">{p.key}</span>
                    <OwnerLine
                      area="processes"
                      kind="process"
                      objectKey={p.key}
                      readOnly={p.can_edit === false}
                      className="mt-0.5"
                    />
                    {p.archived && <span className="ml-2 text-[12px]">{t("settings.common.archiviato")}</span>}
                    {stale.length > 0 && (
                      <Link
                        to="/processes/$key"
                        params={{ key: p.key }}
                        hash="migrazione"
                        className="mt-0.5 block text-[12px] font-semibold text-flag no-underline hover:underline"
                      >
                        {t("settings.processes.staleOn", {
                          count: staleCount,
                          versions: stale.map((v) => `v${v.number}`).join(", "),
                        })}
                        {cur ? ` ${t("settings.processes.currentParen", { version: cur.number })}` : ""} ·{" "}
                        {t("settings.processes.migrate")}
                      </Link>
                    )}
                  </td>
                  <td className="px-3 py-2.5">
                    <Link to="/settings/elements/$type" params={{ type: p.type }} className="text-accent">
                      {p.type_name}
                    </Link>
                  </td>
                  <td className="px-3 py-2.5 text-right font-mono text-[12px]">{p.priority}</td>
                  <td className="px-3 py-2.5 text-[12.5px]" title={p.applies_when || undefined}>
                    <Frase p={p} />
                  </td>
                  <td className="px-3 py-2.5 whitespace-nowrap">
                    {cur ? (
                      <span className="font-mono text-[12px]">v{cur.number}</span>
                    ) : (
                      <span className="text-flag">{t("settings.processes.unpublished")}</span>
                    )}
                    {draft && (
                      <span className="ml-2 border border-accent px-1 text-[11.5px] text-accent">
                        {t("settings.processEditor.draftVersion", { version: draft.number })}
                      </span>
                    )}
                  </td>
                  <td className="py-2.5 pl-3 text-right font-mono text-[12px]">{total}</td>
                </tr>
              );
            })}
            {list.data && shown.length === 0 && (
              <tr>
                <td colSpan={6} className="py-8">
                  <EmptyState
                    title={t("settings.processes.noProcessConfigured")}
                    text={t("settings.processes.aProcessSaysHow")}
                    action={
                      <button className="btn btn-primary" onClick={() => setCreating(true)}>
                        {t("settings.processes.createFirstProcess")}
                      </button>
                    }
                  />
                </td>
              </tr>
            )}
          </tbody>
        </table>
      </div>
    </>
  );
}

function useNarrowList() {
  const q = "(max-width: 767px)";
  const [narrow, setNarrow] = useState(() => typeof matchMedia !== "undefined" && matchMedia(q).matches);
  useEffect(() => {
    const m = matchMedia(q);
    const f = () => setNarrow(m.matches);
    m.addEventListener("change", f);
    return () => m.removeEventListener("change", f);
  }, []);
  return narrow;
}

/** Quando vale il processo, in una frase («Solo se Classificazione dei dati è personali»), non come codice. */
function Frase({ p }: { p: ProcessInfo }) {
  const t = useT();
  const { facts } = useTypeFacts(p.applies_when ? p.type : undefined);
  if (!p.applies_when.trim()) return <span className="text-muted">{t("settings.processes.sempre")}</span>;
  const names = Object.fromEntries(facts.map((f) => [f.key, f.name]));
  return <>{t("configHub.cond.onlyIf", { condition: phrase(p.applies_when, names, factValueNames(facts)) })}</>;
}

/** Stato di migrazione: quanti elementi sono ancora su una versione precedente della corrente. */
function Migrazione({ p }: { p: ProcessInfo }) {
  const t = useT();
  const cur = p.versions.find((v) => v.status === "published");
  if (!cur) return <span className="text-flag">{t("settings.processes.unpublished")}</span>;
  const stale = p.versions.filter((v) => v.status === "superseded" && v.elements > 0);
  const count = stale.reduce((n, v) => n + v.elements, 0);
  if (stale.length === 0)
    return <span className="text-muted">{t("settings.mappa.tuttiSullaCorrente", { version: cur.number })}</span>;
  return (
    <Link
      to="/processes/$key"
      params={{ key: p.key }}
      hash="migrazione"
      className="font-semibold text-flag no-underline hover:underline"
    >
      {t("settings.processes.staleOn", { count, versions: stale.map((v) => `v${v.number}`).join(", ") })}{" "}
      {t("settings.processes.currentParen", { version: cur.number })} · {t("settings.processes.migrate")}
    </Link>
  );
}

/** Mappa dei processi: una scheda per processo con la miniatura del diagramma, versione e stato di migrazione. */
function ProcessMap({ items }: { items: ProcessInfo[] }) {
  const t = useT();
  if (items.length === 0) return null;
  return (
    <ul
      className="m-0 mb-8 grid list-none gap-4 px-4 p-0 sm:grid-cols-2 md:px-7 xl:grid-cols-3"
      aria-label={t("settings.mappa.titolo")}
      data-testid="mappa-processi"
    >
      {items.map((p) => (
        <ProcessCard key={p.id} p={p} all={items} />
      ))}
    </ul>
  );
}

function ProcessCard({ p, all }: { p: ProcessInfo; all: ProcessInfo[] }) {
  const t = useT();
  const q = useQuery({
    queryKey: ["process", p.key],
    queryFn: () => api.process(p.key),
    staleTime: 60_000,
    enabled: p.can_edit !== false,
  });
  const def = q.data?.current ?? q.data?.draft;
  const cur = p.versions.find((v) => v.status === "published");
  const draft = p.versions.find((v) => v.status === "draft");
  const ties = priorityTies(all, { key: p.key, type: p.type, priority: p.priority, when: p.applies_when });
  return (
    <li className={`flex min-w-0 flex-col gap-2 border border-hair p-3 ${p.archived ? "text-muted" : ""}`}>
      <div className="flex min-w-0 flex-wrap items-baseline gap-x-2">
        {p.can_edit === false ? (
          <span className="font-semibold">{p.name}</span>
        ) : (
          <Link
            to="/processes/$key"
            params={{ key: p.key }}
            className="inline-flex min-h-11 min-w-0 items-center font-semibold text-fg no-underline hover:underline md:min-h-0"
          >
            {p.name}
          </Link>
        )}
        {p.archived && <span className="text-[12px]">{t("settings.common.archiviato")}</span>}
      </div>
      <OwnerLine area="processes" kind="process" objectKey={p.key} readOnly={p.can_edit === false} quiet />
      <p className="m-0 text-[12.5px] text-muted">
        {p.type_name} · {t("settings.processes.priorita")} <span className="font-mono">{p.priority}</span>
      </p>
      <div className="border border-hair bg-sel/30 p-2" style={{ minHeight: 72 }}>
        {def ? (
          <Thumbnail def={def} />
        ) : (
          <span className="text-[12px] text-muted">
            {q.error || p.can_edit === false ? "" : t("settings.mappa.caricamento")}
          </span>
        )}
      </div>
      <p className="m-0 text-[12.5px]">
        <Frase p={p} />
      </p>
      <p className="m-0 flex flex-wrap items-center gap-x-2 text-[12.5px]">
        {cur ? <span className="font-mono text-[12px]">v{cur.number}</span> : null}
        {draft && (
          <span className="border border-accent px-1 text-[11.5px] text-accent">
            {t("settings.processEditor.draftVersion", { version: draft.number })}
          </span>
        )}
        {p.can_edit !== false && <Migrazione p={p} />}
      </p>
      {ties.length > 0 && (
        <p className="m-0 text-[12px] font-semibold text-danger">
          {t("settings.mappa.tie", {
            names: ties.map((x) => t("settings.processEditor.quoted", { text: x.name })).join(", "),
          })}
        </p>
      )}
    </li>
  );
}

/** Che cos'è un processo, con l'esempio del ciclo di vita della domanda. */
/** /processes senza delega: quale delega serve e chi la assegna. */
function NoDelegation() {
  const t = useT();
  const who = useGrantors();
  return (
    <div
      role="status"
      className="flex max-w-3xl flex-col gap-1 border-l-2 border-flag pl-3"
      data-testid="processi-senza-delega"
    >
      <span className="font-semibold">{t("settings.processDelegation.noDelegate.titolo")}</span>
      <span>{t("settings.processDelegation.noDelegate.testo", { nomi: grantorsText(who.data?.names) })}</span>
    </div>
  );
}

function Intro() {
  const t = useT();
  const parts: { title: string; text: ReactNode }[] = [
    {
      title: t("settings.processes.fasi"),
      text: (
        <>
          <Trans
            k="settings.processes.introStages"
            slots={{
              flow: <i>{t("settings.processes.draftSentTriageAssessment")}</i>,
              onHold: <i>{t("settings.processes.sospesa")}</i>,
              rejected: <i>{t("settings.processes.respinta")}</i>,
            }}
          />
        </>
      ),
    },
    {
      title: t("settings.common.transitions"),
      text: (
        <>
          <Trans k="settings.processes.introTransitions" slots={{ example: <i>{t("settings.processes.send")}</i> }} />
        </>
      ),
    },
    {
      title: t("settings.common.gate"),
      text: (
        <>
          <Trans
            k="settings.processes.introGates"
            slots={{
              example: <code className="font-mono text-[12px]">{t("settings.processes.maxEstimatePresent")}</code>,
            }}
          />
        </>
      ),
    },
    {
      title: t("settings.common.regole"),
      text: <>{t("settings.processes.automaticActionsExample")}</>,
    },
  ];
  return (
    <section
      className="mx-4 mb-6 flex max-w-5xl flex-col gap-3 md:mx-7"
      aria-label={t("settings.processes.howProcessesWork")}
    >
      <p className="m-0 max-w-3xl">{t("settings.processes.aProcessDescribesHow")}</p>
      <dl className="m-0 grid border-y border-hair md:grid-cols-4">
        {parts.map((p, i) => (
          <div
            key={p.title}
            className={`py-3 md:px-4 ${i ? "border-t border-hair md:border-t-0 md:border-l" : "md:pl-0"}`}
          >
            <dt className="label mb-1">{p.title}</dt>
            <dd className="m-0 text-[13px] text-muted">{p.text}</dd>
          </div>
        ))}
      </dl>
      <p className="m-0 max-w-3xl text-[12.5px] text-muted">{t("settings.processes.ifMultipleProcessesApply")}</p>
    </section>
  );
}

type Origin = "blank" | "copy" | "starter";

/** Creazione di un processo: da zero, copiando un processo esistente o da un pacchetto di partenza. */
function NewProcess({ items, onClose }: { items: ProcessInfo[]; onClose: () => void }) {
  const t = useT();
  const qc = useQueryClient();
  const nav = useNavigate();
  const catalog = useQuery({ queryKey: ["processCatalog"], queryFn: processEditorApi.catalog });
  const [origin, setOrigin] = useState<Origin>("blank");
  const [source, setSource] = useState("");
  const [name, setName] = useState("");
  const [key, setKey] = useState("");
  const [keyEdited, setKeyEdited] = useState(false);
  const [type, setType] = useState("");
  const [description, setDescription] = useState("");
  const [priority, setPriority] = useState("");
  // Priorità proposta: un processo nuovo non pareggia con quelli del tipo. Senza condizione vale per
  // tutto e va dopo gli altri (numero più alto); la condizione si imposta dopo e può farlo passare davanti.
  const sameType = items.filter((p) => p.type === type && !p.archived);
  const suggested = sameType.length ? Math.max(...sameType.map((p) => p.priority)) + 10 : 100;
  const effectivePriority = priority.trim() === "" ? suggested : Number(priority) || suggested;
  const clash = sameType.filter((p) => p.priority === effectivePriority);
  const copyable = items.filter((p) => p.versions.some((v) => v.status === "published"));
  const starters = catalog.data?.starters ?? [];
  const types = catalog.data?.types ?? [];
  const taken = items.map((p) => p.key);
  const effectiveKey = keyEdited ? key : name ? keyFrom(name, taken) : "";
  const chosenType = types.find((t) => t.key === type);

  const pickSource = (o: Origin, src: string) => {
    setSource(src);
    const t =
      o === "copy"
        ? items.find((p) => p.key === src)?.type
        : o === "starter"
          ? starters.find((s) => s.key === src)?.type
          : undefined;
    if (t) setType(t);
  };
  const create = useSingleSubmission({
    mutationFn: async () => {
      const base = {
        key: effectiveKey,
        name: name.trim(),
        type,
        description: description.trim(),
        priority: effectivePriority,
      };
      if (origin === "starter") {
        const st = starters.find((s) => s.key === source);
        if (!st) throw new Error(t("settings.processes.choosePack"));
        const r = await api.importProcess(
          { ...st, ...base, notes: t("settings.processes.fromPack", { name: st.name }) },
          false,
        );
        return r.process;
      }
      return processEditorApi.create({ ...base, copy_from: origin === "copy" ? source : undefined });
    },
    onSuccess: (p) => {
      qc.invalidateQueries({ queryKey: ["processes"] });
      qc.invalidateQueries({ queryKey: ["processCatalog"] });
      onClose();
      nav({ to: "/processes/$key", params: { key: p.key } });
    },
  });
  const ready = name.trim() && effectiveKey && type && (origin === "blank" || source);
  return (
    <section
      className="mx-4 mb-6 flex max-w-3xl flex-col gap-4 border-y-2 border-rule py-4 md:mx-7"
      aria-label={t("settings.processes.newProcess")}
    >
      <h2 className="label m-0">{t("settings.processes.newProcess")}</h2>
      <ErrorNote error={catalog.error} />
      <fieldset className="m-0 flex flex-col gap-1.5 border-0 p-0">
        <legend className="label mb-1.5">{t("settings.processes.startsFrom")}</legend>
        {(
          [
            ["blank", t("settings.common.daZero"), t("settings.processes.withCurrentStages")],
            ["copy", t("settings.processes.copyingExistingProcess"), t("settings.processes.itsCurrentVersion")],
            ["starter", t("settings.processes.fromAPackageOf"), t("settings.processes.aReadyProcessIncluded")],
          ] as const
        ).map(([k, label, hint]) => (
          <label key={k} className="flex items-start gap-2">
            <input
              type="radio"
              name="origin"
              className="mt-1"
              checked={origin === k}
              onChange={() => {
                setOrigin(k);
                setSource("");
              }}
            />
            <span>
              {label}
              <span className="block text-[12.5px] text-muted">{hint}</span>
            </span>
          </label>
        ))}
      </fieldset>
      {origin === "copy" && (
        <label className="flex flex-col gap-1">
          <span className="label">{t("settings.processes.processToCopy")}</span>
          <Select className="field" value={source} onChange={(e) => pickSource("copy", e.target.value)}>
            <option value="">{t("settings.common.choose")}</option>
            {copyable.map((p) => (
              <option key={p.key} value={p.key}>
                {p.name} · {p.type_name}
              </option>
            ))}
          </Select>
        </label>
      )}
      {origin === "starter" && (
        <label className="flex flex-col gap-1">
          <span className="label">{t("settings.processes.package")}</span>
          <Select className="field" value={source} onChange={(e) => pickSource("starter", e.target.value)}>
            <option value="">{t("settings.common.choose")}</option>
            {starters.map((s) => (
              <option key={s.key} value={s.key}>
                {s.name} · {t("settings.processes.stageCount", { count: s.definition.phases.length })}
              </option>
            ))}
          </Select>
          {source && (
            <span className="text-[12.5px] text-muted">{starters.find((s) => s.key === source)?.description}</span>
          )}
        </label>
      )}
      <div className="grid gap-3 sm:grid-cols-2">
        <label className="flex flex-col gap-1">
          <span className="label">{t("settings.common.nome")}</span>
          <input
            className="field"
            value={name}
            onChange={(e) => setName(e.target.value)}
            placeholder={t("settings.processes.exQuickChange")}
          />
        </label>
        <label className="flex flex-col gap-1">
          <span className="label">{t("settings.common.chiave")}</span>
          <input
            className="field font-mono text-[12.5px]"
            value={effectiveKey}
            onChange={(e) => {
              setKeyEdited(true);
              setKey(e.target.value.toLowerCase().replaceAll(/[^a-z0-9_]/g, "_"));
            }}
          />
        </label>
        <label className="flex flex-col gap-1">
          <span className="label">{t("settings.processes.elementType")}</span>
          <Select className="field" value={type} onChange={(e) => setType(e.target.value)}>
            <option value="">{t("settings.common.choose")}</option>
            {types.map((t) => (
              <option key={t.key} value={t.key}>
                {t.name}
                {t.processes ? ` · ${tr("settings.processes.processCount", { count: t.processes })}` : ""}
              </option>
            ))}
          </Select>
        </label>
        <label className="flex flex-col gap-1">
          <span className="label">{t("settings.processes.priorita")}</span>
          <input
            className="field font-mono"
            inputMode="numeric"
            placeholder={String(suggested)}
            value={priority}
            onChange={(e) => setPriority(e.target.value)}
          />
        </label>
      </div>
      {clash.length > 0 && (
        <p className="m-0 text-[12.5px] font-semibold text-danger" role="alert">
          {t("settings.processes.priorityClash", {
            priority: effectivePriority,
            names: clash.map((p) => t("settings.processEditor.quoted", { text: p.name })).join(", "),
          })}
        </p>
      )}
      {chosenType && chosenType.processes > 0 && (
        <p className="m-0 text-[12.5px] text-muted">
          {t("settings.processes.typeHasProcesses", { name: chosenType.name, count: chosenType.processes })}
        </p>
      )}
      <label className="flex flex-col gap-1">
        <span className="label">{t("settings.common.descrizione")}</span>
        <input
          className="field"
          value={description}
          onChange={(e) => setDescription(e.target.value)}
          placeholder={t("settings.processes.whatFor")}
        />
      </label>
      <div className="flex flex-wrap gap-2">
        <button className="btn btn-primary" disabled={!ready || create.isPending} onClick={() => create.mutate()}>
          {t("settings.processes.createAndOpen")}
        </button>
        <button className="btn" onClick={onClose}>
          {t("settings.common.annulla")}
        </button>
      </div>
      <ErrorNote error={create.error instanceof ApiError ? create.error : null} />
      {create.error && !(create.error instanceof ApiError) && (
        <p className="m-0 text-danger">{(create.error as Error).message}</p>
      )}
    </section>
  );
}

type View = "editor" | "who" | "avvisi" | "read" | "json";
const VIEWS: { key: View; label: string }[] = [
  {
    key: "editor",
    get label() {
      return tr("settings.processes.view.editor");
    },
  },
  {
    key: "who",
    get label() {
      return tr("whoApproves.approva.tab");
    },
  },
  {
    key: "avvisi",
    get label() {
      return tr("settings.avvisi.tab");
    },
  },
  {
    key: "read",
    get label() {
      return tr("settings.processes.view.read");
    },
  },
  {
    key: "json",
    get label() {
      return tr("settings.processes.view.json");
    },
  },
];

export function ProcessDetail({ processKey }: { processKey: string }) {
  const t = useT();
  const p = useQuery({ queryKey: ["process", processKey], queryFn: () => api.process(processKey) });
  const [shown, setShown] = useState<number | null>(null);
  // Dopo «Riporta la vN in bozza» l'editor riparte dalla bozza nuova.
  const [editorGen, setEditorGen] = useState(0);
  // «Chi approva» si apre anche dal link dell'editor (?view=who-approves&policy=<id>).
  const search = useSearch({ strict: false }) as { view?: string; policy?: string };
  const [view, setView] = useState<View>(search.view === "who-approves" ? "who" : "editor");
  useEffect(() => {
    if (search.view === "who-approves") setView("who");
  }, [search.view, search.policy]);
  if (p.isPending) return <Loading className="p-8 text-muted" />;
  if (p.error)
    return (
      <div className="p-8">
        <ErrorNote error={p.error} />
      </div>
    );
  const proc = p.data!;
  const cur = proc.versions.find((v) => v.status === "published");
  const draft = proc.versions.find((v) => v.status === "draft");
  const selected = shown ?? cur?.number ?? draft?.number ?? 0;
  return (
    <>
      <PageHeader
        path={t("settings.path.process", { key: proc.key })}
        title={proc.name}
        actions={
          <a className="btn no-underline" href={api.exportUrl(proc.key, selected || undefined)} download>
            {t("settings.processes.exportVersion", { version: selected })}
          </a>
        }
      />
      <div className="flex flex-col gap-8 px-4 md:px-7 pb-10">
        {proc.description && <p className="m-0 max-w-3xl text-muted">{proc.description}</p>}
        {proc.can_edit !== false && <ObjectActions nomi={["field", "back"]} oggetto={proc.key} />}
        {/* Il disegno del processo in cima: è quello che chi arriva vuole cambiare; applicabilità, campi, versioni e guide stanno sotto. */}
        <section className="flex flex-col gap-5">
          <div
            role="tablist"
            aria-label={t("settings.processes.definitionView")}
            className="flex flex-wrap gap-x-5 border-b border-hair"
          >
            {VIEWS.map((v) => (
              <button
                key={v.key}
                role="tab"
                aria-selected={view === v.key}
                className={`-mb-px border-b-2 pb-2 font-semibold ${view === v.key ? "border-accent text-fg" : "border-transparent text-muted hover:text-fg"}`}
                onClick={() => setView(v.key)}
              >
                {v.label}
              </button>
            ))}
          </div>
          {view === "editor" && (
            <Suspense fallback={<p className="m-0 text-muted">{t("settings.processes.loadingEditor")}</p>}>
              <ProcessEditor key={`${proc.key}.${editorGen}`} proc={proc} />
            </Suspense>
          )}
          {view === "who" && (
            <div className="flex max-w-4xl flex-col gap-4">
              <p className="m-0 text-[13px] text-muted">{t("whoApproves.approva.intro")}</p>
              <WhoApproves process={proc.key} focus={search.policy} />
            </div>
          )}
          {view === "avvisi" && (
            <Suspense fallback={<Loading />}>
              <ProcessAlerts processKey={proc.key} />
            </Suspense>
          )}
          {view === "read" && <VersionView proc={proc} number={selected} />}
          {view === "json" && (
            <>
              <DraftEditor proc={proc} />
              <ConditionTester />
            </>
          )}
        </section>
        <ProcessPublishFlow proc={proc} />
        <Settings proc={proc} />
        {/* «Modificabile fino a» dei campi del tipo (blocchi per fase, Blocks.tsx). */}
        <BlockTypes typeKey={proc.type} />
        <Versions
          proc={proc}
          selected={selected}
          onSelect={setShown}
          onRestored={() => {
            // L'editor, se è aperto, si rimonta dalla bozza nuova senza riscriverla con i suoi cambiamenti non salvati.
            if (view === "editor") avoidEditorSave(proc.key);
            setEditorGen((g) => g + 1);
          }}
        />
        <ProcessGuides proc={proc} />
        {cur && <Migration proc={proc} />}
        <LatestChanges area="processes" kind="process" objectKey={proc.key} enabled={proc.can_edit !== false} />
      </div>
    </>
  );
}

function Settings({ proc }: { proc: ProcessInfo }) {
  const t = useT();
  const qc = useQueryClient();
  // Priorità e applicabilità sono una bozza: si vede cosa cambia e si pubblica (o si scarta).
  const { draft, patch, discard, dirty } = useDraft(
    { priority: String(proc.priority), when: proc.applies_when, name: proc.name, description: proc.description ?? "" },
    `processo.${proc.key}.applicabilita`,
  );
  const { priority, when } = draft;
  // Una bozza salvata prima che nome e descrizione ci fossero non li ha: valgono quelli del processo.
  const name = draft.name ?? proc.name;
  const description = draft.description ?? proc.description ?? "";
  const setPriority = (v: string) => patch({ priority: v });
  const setWhen = (v: string) => patch({ when: v });
  const meta = useQuery({
    queryKey: ["processMeta", proc.key],
    queryFn: () => processEditorApi.meta(proc.key),
    staleTime: 60_000,
  });
  const save = useMutation({
    mutationFn: (extra: { archived?: boolean }) =>
      api.updateProcess(proc.key, {
        name: name.trim(),
        description,
        priority: Number(priority),
        applies_when: when,
        ...extra,
      }),
    onSuccess: (p) => {
      qc.setQueryData(["process", proc.key], p);
      qc.invalidateQueries({ queryKey: ["processes"] });
    },
  });
  // La priorità decide chi vince tra processi dello stesso tipo: serve sempre, soprattutto con la condizione vuota.
  const priorityOk = /^\d+$/.test(priority.trim());
  const all = useQuery({ queryKey: ["processes"], queryFn: api.processes });
  const ties = priorityOk
    ? priorityTies(all.data?.items ?? [], { key: proc.key, type: proc.type, priority: Number(priority), when })
    : [];
  const names = useMemo(() => Object.fromEntries((meta.data?.facts ?? []).map((f) => [f.key, f.name])), [meta.data]);
  const values = useMemo(() => factValueNames(meta.data?.facts ?? []), [meta.data]);
  const always = t("settings.processes.processAppliesTo");
  const changes = diffFields([
    { label: t("settings.processes.nome"), before: proc.name, after: name },
    { label: t("settings.processes.descrizione"), before: proc.description ?? "", after: description },
    { label: t("settings.processes.priorita"), before: String(proc.priority), after: priority },
    {
      label: t("settings.processes.appliesWhen"),
      before: proc.applies_when,
      after: when,
      format: (v) => (String(v ?? "").trim() ? describeCondition(String(v), names, values) : always),
    },
  ]);
  return (
    <section className="flex flex-col gap-3">
      <SectionTitle
        aside={
          <span className="text-[12px] text-muted">{t("settings.processes.typeNamed", { name: proc.type_name })}</span>
        }
      >
        {t("settings.processes.applicabilita")}
      </SectionTitle>
      <form
        className="flex flex-wrap items-start gap-3"
        onSubmit={(e) => {
          e.preventDefault();
        }}
      >
        <label className="flex min-w-0 flex-[1_1_240px] flex-col gap-1">
          <span className="label">{t("settings.processes.nome")}</span>
          <input
            className="field"
            maxLength={200}
            value={name}
            onChange={(e) => patch({ name: e.target.value })}
            aria-invalid={!name.trim() || undefined}
            data-testid="processo-nome"
          />
        </label>
        <label className="flex min-w-0 basis-full flex-col gap-1">
          <span className="label">{t("settings.processes.descrizione")}</span>
          <textarea
            className="field min-h-[56px]"
            maxLength={2000}
            value={description}
            onChange={(e) => patch({ description: e.target.value })}
            data-testid="processo-descrizione"
          />
        </label>
        <label className="flex w-28 flex-col gap-1">
          <span className="label">{t("settings.processes.priorita")}</span>
          <input
            className="field font-mono"
            inputMode="numeric"
            value={priority}
            onChange={(e) => setPriority(e.target.value)}
          />
        </label>
        {ties.length > 0 && (
          <ul
            className="m-0 flex basis-full list-none flex-col gap-1 p-0 text-[12.5px] font-semibold text-danger"
            role="alert"
            data-testid="parita-priorita"
          >
            {ties.map((x) => (
              <li key={x.name}>
                {t(
                  x.kind === "all"
                    ? "settings.mappa.pariTutti"
                    : x.kind === "same"
                      ? "settings.mappa.tieSame"
                      : "settings.mappa.tieMaybe",
                  { name: x.name, type: proc.type_name, priority },
                )}
              </li>
            ))}
          </ul>
        )}
        {ties.length === 0 && (proc.warnings?.length ?? 0) > 0 && (
          <ul
            className="m-0 flex basis-full list-none flex-col gap-1 p-0 text-[12.5px] font-semibold text-danger"
            role="alert"
          >
            {proc.warnings!.map((w) => (
              <li key={w}>{w}</li>
            ))}
          </ul>
        )}
        <div className="min-w-0 flex-[1_1_360px]">
          {meta.data ? (
            <ConditionBuilder
              label={t("settings.processes.appliesWhen")}
              value={when}
              onChange={setWhen}
              facts={meta.data.facts}
              type={meta.data.type.key}
              sample={meta.data.sample}
              empty={always}
            />
          ) : (
            <label className="flex flex-col gap-1">
              <span className="label">{t("settings.processes.appliesWhen")}</span>
              <input
                className="field font-mono text-[12.5px]"
                spellCheck={false}
                placeholder={t("settings.processes.emptyAlwaysEgEstimate")}
                value={when}
                onChange={(e) => setWhen(e.target.value)}
              />
            </label>
          )}
        </div>
        {!priorityOk && (
          <p className="m-0 basis-full text-[12.5px] font-semibold text-danger" role="alert">
            {when.trim()
              ? t("settings.processes.priorityRequired")
              : t("settings.processes.priorityRequiredNoCondition")}
          </p>
        )}
        <div className="basis-full">
          <DraftBar
            changes={changes}
            blocked={!priorityOk || !name.trim()}
            pending={save.isPending}
            error={save.error}
            published={save.isSuccess && !dirty}
            cleanLabel={t("settings.processes.identityClean")}
            publishLabel={t("settings.processes.identitySave")}
            onPublish={() => save.mutate({})}
            onDiscard={() => {
              discard();
              save.reset();
            }}
            impact={t("configHub.processes.impact", { type: proc.type_name })}
          />
        </div>
        {proc.archived ? (
          <button
            type="button"
            className="btn"
            disabled={save.isPending}
            onClick={() => save.mutate({ archived: false })}
          >
            {t("settings.common.reactivate")}
          </button>
        ) : (
          // Senza l'elenco dei processi non si sa chi prenderà gli elementi nuovi: si aspetta di saperlo.
          <ConfirmStep
            label={t("settings.common.archive")}
            question={t("settings.processEffects.archive.question", { name: proc.name })}
            confirmLabel={t("settings.common.archive")}
            effects={archiveEffects(proc, all.data?.items ?? [])}
            disabled={save.isPending || !all.data}
            primary={false}
            onConfirm={() => save.mutate({ archived: true })}
            testId="processo-archivia"
          />
        )}
        <ErrorNote error={all.error} />
      </form>
    </section>
  );
}

function Versions({
  proc,
  selected,
  onSelect,
  onRestored,
}: {
  proc: ProcessInfo;
  selected: number;
  onSelect: (n: number) => void;
  onRestored: () => void;
}) {
  const t = useT();
  const qc = useQueryClient();
  // «Riporta la vN in bozza»: la versione scelta, finché il pannello è aperto.
  const [restoring, setRestoring] = useState<number | null>(null);
  const [esito, setOutcome] = useState<Esito | null>(null);
  const canRestore = proc.can_edit !== false;
  return (
    <section className="flex flex-col gap-2">
      <SectionTitle>{t("settings.common.versioni")}</SectionTitle>
      <div className="overflow-x-auto">
        <table className="w-full border-collapse tabular">
          <tbody>
            {proc.versions.map((v) => (
              <tr key={v.id} className={`border-b border-hair ${v.number === selected ? "bg-sel" : ""}`}>
                <td className="w-16 py-2 pr-3">
                  <button
                    className="touch-44 whitespace-nowrap font-mono text-[12.5px] font-semibold text-accent hover:underline"
                    onClick={() => onSelect(v.number)}
                  >
                    v{v.number}
                  </button>
                </td>
                <td className="w-44 px-3 py-2">
                  <VersionLifecycle
                    lifecycle={v.lifecycle}
                    from={v.effective_from}
                    to={v.effective_to}
                    deprecatedAt={v.deprecated_at}
                  />
                </td>
                <td className="px-3 py-2">{v.notes || <span className="text-muted">—</span>}</td>
                <td className="px-3 py-2 text-[12px] whitespace-nowrap text-muted">
                  {v.published_at
                    ? v.published_by
                      ? t("settings.processes.publishedOnBy", {
                          date: date(v.published_at),
                          name: v.published_by,
                        })
                      : t("settings.processes.publishedOn", { date: date(v.published_at) })
                    : t("settings.processes.savedAgo", { when: ago(v.created_at) })}
                </td>
                <td className="px-3 py-2">
                  <InForceDates
                    key={`${v.id}-${v.effective_from}-${v.effective_to}`}
                    lifecycle={v.lifecycle}
                    from={v.effective_from}
                    to={v.effective_to}
                    onSave={async (b) => {
                      const p = await api.setInForce(proc.key, v.number, b);
                      qc.setQueryData(["process", proc.key], p);
                      qc.invalidateQueries({ queryKey: ["processes"] });
                    }}
                  />
                </td>
                <td className="py-2 pl-3 text-right font-mono text-[12px] whitespace-nowrap">
                  {t("settings.admin.itemCount", { count: v.elements })}
                </td>
                <td className="py-2 pl-3 text-right whitespace-nowrap">
                  {canRestore && v.status === "superseded" && (
                    <button
                      type="button"
                      className="text-[12.5px] text-accent hover:underline"
                      aria-expanded={restoring === v.number}
                      onClick={() => {
                        setOutcome(null);
                        setRestoring(restoring === v.number ? null : v.number);
                      }}
                      data-testid={`riporta-v${v.number}`}
                    >
                      {t("settings.torna.processo.button", { version: v.number })}
                    </button>
                  )}
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
      {esito && <RestoreOutcome esito={esito} />}
      {restoring !== null && (
        <RestoreVersion
          key={restoring}
          proc={proc}
          number={restoring}
          onClose={() => setRestoring(null)}
          onRestored={(e) => {
            setRestoring(null);
            setOutcome(e);
            onRestored();
          }}
        />
      )}
    </section>
  );
}

function VersionView({ proc, number }: { proc: ProcessInfo; number: number }) {
  const t = useT();
  const v = proc.versions.find((x) => x.number === number);
  const inline = v?.status === "published" ? proc.current : v?.status === "draft" ? proc.draft : undefined;
  const q = useQuery({
    queryKey: ["processVersion", proc.key, number],
    queryFn: () => api.processVersion(proc.key, number),
    enabled: !!v && !inline,
    staleTime: Infinity,
  });
  const def = inline ?? q.data;
  if (!v) return null;
  if (!def) return q.error ? <ErrorNote error={q.error} /> : null;
  return (
    <DefinitionView
      def={def}
      type={proc.type}
      title={t("settings.processes.definitionTitle", { version: v.number, status: STATUS[v.status] })}
    />
  );
}

function Cell({ children, mono }: { children: ReactNode; mono?: boolean }) {
  return <td className={`px-3 py-2 align-top ${mono ? "font-mono text-[12px]" : ""}`}>{children}</td>;
}

function Head({ cols }: { cols: string[] }) {
  return (
    <thead>
      <tr className="label h-8 text-left">
        {cols.map((c) => (
          <th key={c} scope="col" className="border-b border-rule px-3 font-semibold">
            {c}
          </th>
        ))}
      </tr>
    </thead>
  );
}

function DefinitionView({ def, title, type }: { def: Definition; title: string; type?: string }) {
  const t = useT();
  // I nomi dei fatti del tipo: le condizioni si leggono con «Stima massima (euro)», non con la chiave.
  const { facts } = useTypeFacts(def.gates?.length || def.transitions?.some((x) => x.when) ? type : undefined);
  const names = Object.fromEntries(facts.map((f) => [f.key, f.name]));
  const values = factValueNames(facts);
  const states = def.phases.map((p) => ({ id: p.name, name: p.name, category: p.category, off_path: !!p.off_path }));
  return (
    <section className="flex flex-col gap-5">
      <SectionTitle>{title}</SectionTitle>
      <div className="flex flex-col gap-1.5">
        <StageGate states={states} current={def.initial} size="lg" />
        <p className="m-0 text-[12.5px] text-muted">
          {t("settings.processes.summary", {
            phases: def.phases.length,
            transitions: def.transitions.length,
            gates: def.gates?.length ?? 0,
            rules: def.rules?.length ?? 0,
          })}{" "}
          <span className="font-semibold text-fg">{def.initial}</span>
        </p>
      </div>
      <div className="overflow-x-auto">
        <h4 className="label m-0 mb-1">{t("settings.processes.fasi")}</h4>
        <table className="w-full min-w-[560px] border-collapse">
          <Head
            cols={[
              "#",
              t("settings.processes.col.stage"),
              t("settings.processEditor.categoria"),
              t("settings.common.descrizione"),
            ]}
          />
          <tbody>
            {def.phases.map((p, i) => (
              <tr key={p.name} className="border-b border-hair">
                <Cell mono>{String(i + 1).padStart(2, "0")}</Cell>
                <Cell>
                  <span className="inline-flex items-center gap-2">
                    {p.color && (
                      <span className="size-2.5 shrink-0" style={{ background: p.color }} aria-hidden="true" />
                    )}
                    <span className="font-medium">{p.name}</span>
                    {p.off_path && <span className="text-[11.5px] text-muted">{t("settings.common.offPath")}</span>}
                  </span>
                </Cell>
                <Cell>{CATEGORY[p.category] ?? p.category}</Cell>
                <Cell>{p.description ?? ""}</Cell>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
      <div className="overflow-x-auto">
        <h4 className="label m-0 mb-1">{t("settings.common.transitions")}</h4>
        <table className="w-full min-w-[720px] border-collapse">
          <Head
            cols={[
              t("settings.processEditor.from"),
              t("settings.processEditor.to"),
              t("settings.processes.col.button"),
              t("settings.processes.col.who"),
              t("settings.processes.col.gatesConditions"),
            ]}
          />
          <tbody>
            {def.transitions.map((t, i) => (
              <tr key={i} className="border-b border-hair">
                <Cell>{t.from.join(", ")}</Cell>
                <Cell>
                  <span className="font-medium">{t.to}</span>
                </Cell>
                <Cell>
                  {t.system ? (
                    <span className="text-muted">{tr("settings.processes.automaticApprovalOutcome")}</span>
                  ) : (
                    t.label
                  )}
                  {t.comment_required && (
                    <span className="block text-[12px] text-muted">{tr("settings.processes.reasonRequired")}</span>
                  )}
                </Cell>
                <Cell>
                  {t.system
                    ? tr("settings.processes.system")
                    : t.roles?.length
                      ? t.roles.map((r) => ROLE_NAMES[r] ?? r).join(", ")
                      : tr("settings.processes.whoCanEdit")}
                </Cell>
                <Cell>
                  <span className="flex flex-col gap-0.5">
                    {t.gates?.map((g) => (
                      <span key={g}>
                        <span className="label mr-1.5">{tr("settings.processes.gate")}</span>
                        {def.gates?.find((x) => x.key === g)?.name ?? g}
                      </span>
                    ))}
                    {t.when && (
                      <span className="text-[12px]" title={t.when}>
                        {tr("settings.processEditor.onlyIf", { condition: describeCondition(t.when, names, values) })}
                      </span>
                    )}
                    {t.approval && (
                      <span className="text-[12px] text-flag">
                        {tr("settings.processes.opensApproval", { name: t.approval })}
                      </span>
                    )}
                  </span>
                </Cell>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
      {!!def.gates?.length && (
        <div className="overflow-x-auto">
          <h4 className="label m-0 mb-1">{t("settings.common.gate")}</h4>
          <table className="w-full min-w-[560px] border-collapse">
            <Head
              cols={[
                t("settings.common.chiave"),
                t("settings.common.nome"),
                t("settings.common.condizione"),
                t("settings.processes.col.message"),
              ]}
            />
            <tbody>
              {def.gates.map((g) => (
                <tr key={g.key} className="border-b border-hair">
                  <Cell mono>{g.key}</Cell>
                  <Cell>{g.name}</Cell>
                  <Cell>
                    {g.condition
                      ? describeCondition(g.condition, names, values)
                      : t("settings.processEditor.checkNamed", { name: humanFact(g.check ?? "") })}
                  </Cell>
                  <Cell>{g.message}</Cell>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
      {!!def.rules?.length && (
        <div className="overflow-x-auto">
          <h4 className="label m-0 mb-1">{t("settings.common.regole")}</h4>
          <table className="w-full min-w-[560px] border-collapse">
            <Head
              cols={[
                t("settings.processes.col.rule"),
                t("settings.vuln.quando"),
                t("settings.processes.col.if"),
                t("settings.processes.col.effect"),
              ]}
            />
            <tbody>
              {def.rules.map((r) => (
                <tr key={r.key} className="border-b border-hair">
                  <Cell>{r.name}</Cell>
                  <Cell mono>
                    {r.on
                      .replace(/^enter:/, t("settings.processes.enterIn"))
                      .replace(/^exit:/, t("settings.processes.exitsFrom"))
                      .replace(/^create$/, t("settings.common.onCreation"))}
                  </Cell>
                  <Cell>{r.when ? describeCondition(r.when) : t("settings.processes.sempre")}</Cell>
                  <Cell>
                    {r.actions.map((a, i) => (
                      <span key={i} className="block">
                        {a.kind === "assign_role"
                          ? a.group
                            ? t("settings.processes.assignRoleGroup", {
                                role: ROLE_NAMES[a.role ?? ""] ?? a.role ?? "",
                                group: a.group,
                              })
                            : t("settings.processes.assignRoleMember", {
                                role: ROLE_NAMES[a.role ?? ""] ?? a.role ?? "",
                              })
                          : a.kind}
                      </span>
                    ))}
                  </Cell>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </section>
  );
}

function Problems({ problems }: { problems: Problem[] }) {
  const t = useT();
  if (problems.length === 0) return <p className="m-0 text-ok">{t("settings.common.noIssueTheDraft")}</p>;
  return (
    <ul className="m-0 flex list-none flex-col gap-1 p-0">
      {problems.map((p, i) => (
        <li key={i} className="text-[12.5px]">
          <span className={`font-semibold ${p.level === "error" ? "text-danger" : "text-flag"}`}>
            {p.level === "error" ? t("settings.common.errore") : t("settings.common.avviso")}
          </span>{" "}
          <span className="font-mono text-[11.5px] text-muted">{p.path}</span> {p.message}
        </li>
      ))}
    </ul>
  );
}

function DraftEditor({ proc }: { proc: ProcessInfo }) {
  const t = useT();
  const qc = useQueryClient();
  const draftV = proc.versions.find((v) => v.status === "draft");
  const base = proc.draft ?? proc.current;
  const [text, setText] = useState(() => JSON.stringify(base, null, 2));
  // Si pubblica la bozza salvata, non il testo a schermo.
  const unsaved = text !== JSON.stringify(base, null, 2);
  const [notes, setNotes] = useState(draftV?.notes ?? "");
  const [parseError, setParseError] = useState<string | null>(null);
  useEffect(() => {
    setText(JSON.stringify(proc.draft ?? proc.current, null, 2));
    setNotes(proc.versions.find((v) => v.status === "draft")?.notes ?? "");
  }, [proc]);
  const done = (p: ProcessInfo) => {
    qc.setQueryData(["process", proc.key], p);
    qc.invalidateQueries({ queryKey: ["processes"] });
    qc.invalidateQueries({ queryKey: ["type"] });
  };
  const save = useMutation({
    mutationFn: () => {
      let def: unknown;
      try {
        def = JSON.parse(text);
      } catch (e) {
        setParseError((e as Error).message);
        throw e;
      }
      setParseError(null);
      return api.saveDraft(proc.key, def, notes);
    },
    onSuccess: done,
  });
  const publish = useMutation({
    mutationFn: (transition: TransitionRule) => api.publishWith(proc.key, { notes, transition }),
    onSuccess: (r) => {
      // Con passi di approvazione la pubblicazione di chi non amministra è una proposta: il processo non cambia ancora.
      if (r.process) done(r.process);
      else qc.invalidateQueries({ queryKey: ["config-proposals"] });
    },
  });
  const discard = useMutation({
    mutationFn: () => api.discardDraft(proc.key),
    onSuccess: () => qc.invalidateQueries({ queryKey: ["process", proc.key] }),
  });
  const problems = (publish.error instanceof ApiError && publish.error.problems) || proc.draft_problems || [];
  const nextNumber = draftV?.number ?? Math.max(0, ...proc.versions.map((v) => v.number)) + 1;
  return (
    <section className="flex flex-col gap-3">
      <SectionTitle
        aside={
          <span className="text-[12px] text-muted">
            {draftV
              ? t("settings.processEditor.draftVersion", { version: draftV.number })
              : t("settings.processes.newDraftFromCurrent", { version: nextNumber })}
          </span>
        }
      >
        {t("settings.common.modifica")}
      </SectionTitle>
      <p className="m-0 max-w-3xl text-[12.5px] text-muted">
        <Trans
          k="settings.processes.jsonHelp"
          slots={{
            // i18n-ok: sintassi del linguaggio delle condizioni, uguale in ogni lingua
            example1: <code className="font-mono">stima_max: &gt;50000 driver: normativo</code>,
            example2: <code className="font-mono">{t("settings.processes.sponsorRolePresent")}</code>,
          }}
        />
      </p>
      <textarea
        aria-label={t("settings.processes.processDefinitionIn")}
        className="field min-h-[420px] font-mono text-[12px] leading-[1.5]"
        spellCheck={false}
        value={text}
        onChange={(e) => setText(e.target.value)}
      />
      {parseError && <p className="m-0 text-danger">{t("settings.processes.invalidJson", { error: parseError })}</p>}
      <label className="flex max-w-xl flex-col gap-1">
        <span className="label">{t("settings.common.versionNotes")}</span>
        <input
          className="field"
          value={notes}
          onChange={(e) => setNotes(e.target.value)}
          placeholder={t("settings.common.whatChangesAndWhy")}
        />
      </label>
      <div className="flex flex-wrap gap-2">
        <button className="btn" disabled={save.isPending} onClick={() => save.mutate()}>
          {t("settings.common.saveDraft")}
        </button>
        {draftV && (
          <>
            <PublishNow
              key={text}
              processKey={proc.key}
              version={draftV.number}
              disabled={publish.isPending || save.isPending || unsaved}
              onPublish={(rule) => publish.mutate(rule)}
            />
            <button className="btn btn-danger" disabled={discard.isPending} onClick={() => discard.mutate()}>
              {t("settings.common.discardDraft")}
            </button>
          </>
        )}
      </div>
      {draftV && unsaved && (
        <p className="m-0 text-[12.5px] text-muted">{t("settings.processEffects.publish.unsaved")}</p>
      )}
      {draftV && <Problems problems={problems} />}
      <ErrorNote error={save.error instanceof SyntaxError ? null : save.error} />
      <ErrorNote error={publish.error} />
      <ErrorNote error={discard.error} />
    </section>
  );
}

function Migration({ proc }: { proc: ProcessInfo }) {
  const t = useT();
  const qc = useQueryClient();
  const [map, setMap] = useState<Record<string, string>>({});
  const preview = useQuery({
    queryKey: ["migration", proc.key, proc.versions.find((v) => v.status === "published")?.id, map],
    queryFn: () => api.previewMigration(proc.key, map),
    // Cambiando una fase d'arrivo l'anteprima si ricalcola: la tabella resta a schermo.
    placeholderData: (previous) => previous,
  });
  const run = useMutation({
    mutationFn: () => api.migrate(proc.key, map),
    onSuccess: () => {
      setMap({});
      qc.invalidateQueries({ queryKey: ["process", proc.key] });
      qc.invalidateQueries({ queryKey: ["migration", proc.key] });
      qc.invalidateQueries({ queryKey: ["element"] });
    },
  });
  const plan = preview.data;
  const phases = proc.current?.phases ?? [];
  const visible = plan ? plan.total > 0 || run.isSuccess : !!preview.error;
  // La sezione compare a dati arrivati: chi segue il link dell'avviso ci va portato in quel momento.
  useEffect(() => {
    const section = visible && window.location.hash === "#migrazione" && document.getElementById("migrazione");
    return section ? keepInView(section) : undefined;
  }, [visible]);
  if (!visible) return null;
  return (
    <section id="migrazione" className="flex scroll-mt-4 flex-col gap-3">
      <SectionTitle
        aside={
          plan && (
            <span className="text-[12px] text-muted">
              {t("settings.processes.toVersion", { version: plan.to_version })}
            </span>
          )
        }
      >
        {t("settings.processes.requestsMigrationIn")}
      </SectionTitle>
      <ErrorNote error={preview.error} />
      {plan && plan.total > 0 && (
        <>
          <table className="w-full border-collapse tabular">
            <Head
              cols={[
                t("settings.processes.col.fromVersion"),
                t("settings.processes.col.currentStage"),
                t("settings.processes.col.requests"),
                t("settings.processes.col.targetStage"),
              ]}
            />
            <tbody>
              {plan.groups.map((g) => (
                <tr key={`${g.from_version}-${g.phase}`} className="border-b border-hair">
                  <Cell mono>v{g.from_version}</Cell>
                  <Cell>{g.phase || "—"}</Cell>
                  <Cell mono>{g.count}</Cell>
                  <Cell>
                    <Select
                      aria-label={t("settings.processes.targetStageFor", { phase: g.phase })}
                      className={`field py-1 ${g.ok ? "" : "border-flag"}`}
                      value={map[g.phase] ?? (g.ok ? g.target_phase : "")}
                      onChange={(e) => setMap({ ...map, [g.phase]: e.target.value })}
                    >
                      {!g.ok && <option value="">{t("settings.processes.chooseAStage")}</option>}
                      {phases.map((p) => (
                        <option key={p.name} value={p.name}>
                          {p.name}
                        </option>
                      ))}
                    </Select>
                  </Cell>
                </tr>
              ))}
            </tbody>
          </table>
          <div className="flex items-center gap-3">
            <button
              className="btn btn-primary"
              disabled={plan.blocked > 0 || run.isPending}
              onClick={() => run.mutate()}
            >
              {t("settings.processes.migrateCount", { count: plan.total, version: plan.to_version })}
            </button>
            {plan.blocked > 0 && (
              <span className="text-[12.5px] text-flag">
                {t("settings.processes.blocked", { count: plan.blocked })}
              </span>
            )}
          </div>
        </>
      )}
      <ErrorNote error={run.error} />
      {run.data && (
        <p className="m-0 text-ok">
          {t("settings.processes.migrated", { count: run.data.total, version: run.data.to_version })}
        </p>
      )}
    </section>
  );
}

function ConditionTester() {
  const t = useT();
  const [cond, setCond] = useState("");
  const [el, setEl] = useState("");
  const check = useMutation({ mutationFn: () => api.checkCondition(cond, el.trim() || undefined) });
  const r = check.data;
  return (
    <section className="flex flex-col gap-3">
      <SectionTitle>{t("settings.processes.testACondition")}</SectionTitle>
      <form
        className="flex flex-wrap items-end gap-3"
        onSubmit={(e) => {
          e.preventDefault();
          check.mutate();
        }}
      >
        <label className="flex min-w-0 flex-[1_1_360px] flex-col gap-1">
          <span className="label">{t("settings.common.condizione")}</span>
          <input
            className="field font-mono text-[12.5px]"
            spellCheck={false}
            value={cond}
            onChange={(e) => setCond(e.target.value)}
            placeholder={t("settings.processes.regulatoryDriverOrEstimate")}
          />
        </label>
        <label className="flex w-36 flex-col gap-1">
          <span className="label">{t("settings.processes.onElement")}</span>
          <input
            className="field font-mono text-[12.5px]"
            value={el}
            onChange={(e) => setEl(e.target.value)}
            placeholder="DEM-12"
          />
        </label>
        <button className="btn btn-primary" disabled={check.isPending}>
          {t("settings.common.prova")}
        </button>
      </form>
      <ErrorNote error={check.error} />
      {r && !r.ok && (
        <p className="m-0 text-danger">{t("settings.conditionBuilder.invalid", { error: r.error ?? "" })}</p>
      )}
      {r && r.ok && r.result === undefined && (
        <p className="m-0 text-ok">
          {t("settings.processes.validUses", {
            keys: r.keys.join(", ") || t("settings.processes.noField"),
          })}
        </p>
      )}
      {r && r.result !== undefined && (
        <p className="m-0">
          <Trans
            k="settings.processes.conditionResult"
            slots={{
              element: el.toUpperCase(),
              result: (
                <span className={`font-semibold ${r.result ? "text-ok" : "text-flag"}`}>
                  {r.result ? t("settings.processes.true") : t("settings.processes.false")}
                </span>
              ),
            }}
          />
        </p>
      )}
      {r?.facts && (
        <table className="w-full max-w-2xl border-collapse">
          <Head cols={[t("settings.processes.col.fact"), t("settings.conditionBuilder.valore")]} />
          <tbody>
            {Object.entries(r.facts)
              .sort(([a], [b]) => a.localeCompare(b))
              .map(([k, v]) => (
                <tr key={k} className="border-b border-hair">
                  <Cell mono>{k}</Cell>
                  <Cell>
                    {v.length ? (
                      v.map(String).join(", ")
                    ) : (
                      <span className="text-muted">{t("settings.common.assente")}</span>
                    )}
                  </Cell>
                </tr>
              ))}
          </tbody>
        </table>
      )}
    </section>
  );
}

/** Pubblicazione con data di entrata in vigore e regola di transizione (componente generico in versions.tsx). */
function ProcessPublishFlow({ proc }: { proc: ProcessInfo }) {
  const qc = useQueryClient();
  const draft = proc.versions.find((v) => v.status === "draft");
  const body = (o: FlowOptions) => ({
    effective_from: o.effectiveFrom || undefined,
    effective_to: o.effectiveTo || undefined,
    transition: o.rule,
  });
  const loadPreview = async (o: FlowOptions): Promise<FlowPreview> => {
    const r = await api.previewPublish(proc.key, body(o));
    const changed = new Set((r.exits_changed ?? []).map((p) => p.toLowerCase()));
    return {
      immediate: r.immediate,
      effectiveFrom: r.effective_from,
      inForce: r.in_force ? `v${r.in_force}` : "",
      withdrawn: r.withdrawn ? `v${r.withdrawn}` : "",
      rule: r.plan.rule,
      groups: r.plan.groups.map((g) => ({
        from: `v${g.from_version}`,
        phase: g.phase,
        count: g.count,
        mode: g.mode,
        missing: g.missing,
        note: changed.has(g.phase.toLowerCase()) ? tr("settings.sposta.previewNote") : undefined,
      })),
      counts: { auto: r.plan.auto, stay: r.plan.stay, manual: r.plan.manual },
      errors: (r.problems ?? []).filter((p) => p.level === "error").length,
    };
  };
  return (
    <VersionFlow
      scope={["process", proc.key]}
      hasDraft={!!draft}
      versionLabel={`v${draft?.number ?? Math.max(0, ...proc.versions.map((v) => v.number)) + 1}`}
      loadPreview={loadPreview}
      publish={async (o) => {
        const r = await api.publishWith(proc.key, body(o));
        qc.setQueryData(["process", proc.key], r.process);
        return r;
      }}
      onPublished={() => {
        qc.invalidateQueries({ queryKey: ["processes"] });
        qc.invalidateQueries({ queryKey: ["type"] });
        qc.invalidateQueries({ queryKey: ["processMeta", proc.key] });
        qc.invalidateQueries({ queryKey: ["migration", proc.key] });
      }}
    />
  );
}

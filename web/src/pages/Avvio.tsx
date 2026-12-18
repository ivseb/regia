import { LaunchGuide } from "./LaunchGuide";
import { currentSteps, STEP_LINK } from "../avvioPassi";
import { pathOn } from "../modules";
// Configurazione → Inizia da qui (replica/usabilita.md, proposta 7B): la checklist del primo avvio con
// stato calcolato dal sistema, i modelli per tipo di azienda con anteprima prima di applicare e
// l'elenco di ciò che è applicato, con il ripristino di un processo di partenza.
import { useEffect, useRef, useState } from "react";
import { Link } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { ApiError } from "../api";
import {
  avvioApi,
  modelKey,
  MODEL_KEYS,
  type ModelParams,
  type Percorso,
  type Applied as AppliedData,
  type AppliedProcess,
  type AvvioItem,
  type AvvioPreview,
  type IssueCode,
  type ItemKind,
  type ModelKey,
  type StepKey,
  type TappaKey,
} from "../avvioApi";
import { diffList, type Change } from "../casa/differenze";
import type { Definition } from "../api";
import { PageHeader, useMe } from "../shell";
import { languageApi } from "../languageApi";
import { LANGUAGES } from "../i18n/languages";
import { ErrorNote, Loading, SectionTitle, date } from "../ui";
import { useT } from "../i18n/react";
import type { Key } from "../i18n/core";

export type AvvioTab = "guida" | "passi" | "modelli" | "applicato";
const TABS: AvvioTab[] = ["guida", "passi", "modelli", "applicato"];

/** Passo di «Inizia da qui» a cui appartiene ogni area delle incoerenze. */
const AREA_STEP: Record<TappaKey, StepKey | null> = {
  persone: "persone",
  team: "team",
  processi: "processo",
  valutazioni: "valutazioni",
  spazi: "spazi",
  moduli: null,
};

/** Dove si sistema ogni incoerenza. */
const ISSUE_LINK: Record<IssueCode, { to: string; search?: Record<string, string> }> = {
  team_senza_membri: { to: "/tempo/team" },
  team_senza_spazio: { to: "/tempo/team" },
  processo_non_pubblicato: { to: "/processi" },
  processo_di_partenza: { to: "/processi" },
  valutazione_team_senza_membri: { to: "/configurazione/valutazioni", search: { tab: "team" } },
  valutazione_senza_regola: { to: "/configurazione/valutazioni", search: { tab: "tipi" } },
  regola_valutazione_mancante: { to: "/processi" },
  approvazione_senza_politica: { to: "/processi" },
  spazio_senza_responsabile: { to: "/documenti" },
  spazio_team_senza_referente: { to: "/tempo/team" },
  ruoli_scoperti: { to: "/configurazione/persone", search: { tab: "compiti" } },
};

/** Testi di un passo: i due passi aggiunti con l'unificazione delle guide stanno nelle chiavi «accordatura2.c». */
const stepText = (key: StepKey, part: string) =>
  (key === "spazi" || key === "valutazioni"
    ? `accordatura2.c.avvio.step.${key}.${part}`
    : `configurazione.avvio.step.${key}.${part}`) as Key;

export function AvvioPage({ tab }: { tab: AvvioTab }) {
  const t = useT();
  return (
    <>
      <PageHeader path={t("configurazione.avvio.path")} title={t("configurazione.avvio.title")} />
      <div className="flex max-w-[860px] flex-col gap-5 px-4 pb-12 md:px-7">
        <div
          role="tablist"
          aria-label={t("configurazione.avvio.title")}
          className="flex flex-wrap gap-x-5 border-b border-hair"
        >
          {TABS.map((k) => (
            <Link
              key={k}
              to="/configurazione/avvio"
              search={{ tab: k }}
              role="tab"
              aria-selected={tab === k}
              className={`inline-flex min-h-11 items-center no-underline ${tab === k ? "border-b-2 border-fg font-semibold text-fg" : "text-muted hover:text-fg"}`}
            >
              {t(`configurazione.avvio.tab.${k}` as Key)}
            </Link>
          ))}
        </div>
        {tab === "guida" && <LaunchGuide models={(k) => <Models key={k} suggested={k} />} />}
        {tab === "passi" && <Steps />}
        {tab === "modelli" && <Models />}
        {tab === "applicato" && <AppliedTab />}
      </div>
    </>
  );
}

// ---------------------------------------------------------------------
// Passi

function Steps() {
  const t = useT();
  const qc = useQueryClient();
  const state = useQuery({ queryKey: ["avvio"], queryFn: avvioApi.state });
  const toggle = useMutation({
    mutationFn: (close: boolean) => (close ? avvioApi.close() : avvioApi.reopen()),
    onSuccess: (data) => qc.setQueryData(["avvio"], data),
  });
  // «Va bene così»: conferma un passo con contenuti di partenza (o toglie la conferma).
  const review = useMutation({
    mutationFn: (v: { step: StepKey; on: boolean }) => (v.on ? avvioApi.review(v.step) : avvioApi.unreview(v.step)),
    onSuccess: (data) => qc.setQueryData(["avvio"], data),
  });
  // «Va bene l'italiano»: conferma la lingua attuale come lingua dell'organizzazione, senza passare dal profilo.
  const me = useMe().data;
  const current = me?.language?.effective;
  const confirmLang = useMutation({
    mutationFn: () => languageApi.setTenant(current!),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ["avvio"] });
      qc.invalidateQueries({ queryKey: ["me"] });
    },
  });
  // Le incoerenze trovate nei dati veri, sotto il passo che le riguarda; se non arrivano la guida funziona uguale.
  const percorso = useQuery({ queryKey: ["avvio", "percorso"], queryFn: avvioApi.percorso, retry: false });
  const issuesOf = (step: StepKey) =>
    (percorso.data?.tappe ?? [])
      .filter((tp) => AREA_STEP[tp.key] === step && !tp.not_needed)
      .flatMap((tp) => tp.issues)
      .filter((is) => pathOn(me, ISSUE_LINK[is.code].to));
  if (state.isPending) return <Loading />;
  if (!state.data) return <ErrorNote error={state.error} />;
  const s = currentSteps(me, state.data);
  const complete = s.done === s.total;
  return (
    <div className="flex flex-col gap-4">
      <p className="m-0 max-w-3xl text-muted">{t("configurazione.avvio.intro")}</p>
      <StepZero model={s.model} />
      <OraFaiQuesto percorso={percorso.data} />
      <div className="flex flex-wrap items-center gap-3">
        <span className="font-semibold tabular" data-testid="avvio-progress">
          {t("configurazione.avvio.progress", { done: s.done, total: s.total })}
        </span>
        <div className="h-2 min-w-32 flex-1 bg-sel" aria-hidden="true">
          <div className="h-2 bg-ok" style={{ width: `${(s.done / Math.max(1, s.total)) * 100}%` }} />
        </div>
      </div>
      <ol className="m-0 flex list-none flex-col p-0">
        {s.steps.map((st, i) => {
          // Se mancano solo i referenti dei team, «Vai» porta alla pagina dei team, non ai documenti.
          const spaceIssues = st.key === "spazi" ? issuesOf("spazi") : [];
          const gaps = st.key === "persone" && st.reason === "ruoli_scoperti";
          const title = gaps ? t("configurazione.avvio.gapsTitle") : t(stepText(st.key, "title"));
          const link = gaps
            ? { to: "/configurazione/persone", search: { tab: "compiti" } }
            : spaceIssues.length > 0 && spaceIssues.every((x) => x.code === "spazio_team_senza_referente")
              ? { to: "/tempo/team" }
              : STEP_LINK[st.key];
          return (
            <li
              key={st.key}
              className="flex flex-wrap items-start gap-x-3 gap-y-2 border-b border-hair py-3"
              data-testid={`passo-${st.key}`}
              data-done={st.done ? "true" : "false"}
              data-starter={st.starter ? "true" : "false"}
            >
              <span
                aria-hidden="true"
                className={`mt-0.5 inline-flex size-7 shrink-0 items-center justify-center border font-mono text-[12.5px] ${st.done ? "border-ok bg-ok text-bg" : st.starter ? "border-ok text-ok" : "border-rule text-muted"}`}
              >
                {st.done ? "✓" : st.starter ? "◐" : i + 1}
              </span>
              <div className="flex min-w-0 flex-1 basis-56 flex-col gap-0.5">
                <span className="font-semibold">
                  {title}
                  <span className="sr-only">
                    {" "}
                    —{" "}
                    {st.done
                      ? t("configurazione.avvio.stato.fatto")
                      : st.starter
                        ? t("configurazione.avvio.stato.dipartenza")
                        : t("configurazione.avvio.stato.dafare")}
                  </span>
                </span>
                <span className="text-[13px] text-muted">{t(stepText(st.key, "text"))}</span>
                <span className="text-[12.5px] text-muted" data-testid={`passo-${st.key}-stato`}>
                  {st.not_needed
                    ? t("configurazione.avvio.nonServe")
                    : st.starter
                      ? t(
                          st.key === "organi"
                            ? "configurazione.avvio.step.organi.starter"
                            : "configurazione.avvio.step.starter",
                          { count: Math.max(0, st.count) },
                        )
                      : st.reason === "ruoli_scoperti"
                        ? t("configurazione.avvio.step.persone.gaps", {
                            count: Math.max(0, st.count),
                            gaps: s.role_gaps,
                          })
                        : t(stepText(st.key, st.done ? "done" : "todo"), { count: Math.max(0, st.count) })}
                </span>
              </div>
              <span className="flex flex-wrap gap-2">
                {st.starter && (
                  <button
                    className="btn"
                    disabled={review.isPending}
                    onClick={() => review.mutate({ step: st.key, on: true })}
                    aria-label={t("configurazione.avvio.vaBeneCosiPer", { name: t(stepText(st.key, "title")) })}
                  >
                    {t("configurazione.avvio.vaBeneCosi")}
                  </button>
                )}
                {st.key === "organizzazione" && !st.done && current && (
                  <button
                    className="btn btn-primary"
                    disabled={confirmLang.isPending}
                    onClick={() => confirmLang.mutate()}
                  >
                    {t("accordatura.c.avvio.vaBene", {
                      lingua: LANGUAGES.find((l) => l.key === current)?.name ?? current,
                    })}
                  </button>
                )}
                <Link
                  to={link.to as never}
                  search={link.search as never}
                  className="btn no-underline"
                  aria-label={t("configurazione.avvio.apri", {
                    name: gaps ? t("configurazione.avvio.gapsAction") : title,
                  })}
                >
                  {gaps
                    ? t("configurazione.avvio.gapsAction")
                    : st.done || st.starter
                      ? t("configurazione.avvio.rivedi")
                      : t("configurazione.avvio.vai")}
                </Link>
              </span>
            </li>
          );
        })}
      </ol>
      <div className="flex flex-wrap items-center gap-3">
        <Link to="/mappa-processi" className="btn no-underline" data-testid="avvio-vai-mappa">
          {t("percorso.mappa")}
        </Link>
        {complete && !s.closed && (
          <button className="btn btn-primary" disabled={toggle.isPending} onClick={() => toggle.mutate(true)}>
            {t("configurazione.avvio.richiudi")}
          </button>
        )}
        {s.closed && (
          <>
            <span className="text-muted" role="status">
              {t("configurazione.avvio.richiusa")}
            </span>
            <button className="btn" disabled={toggle.isPending} onClick={() => toggle.mutate(false)}>
              {t("configurazione.avvio.riapri")}
            </button>
          </>
        )}
        {!complete && <span className="text-[12.5px] text-muted">{t("configurazione.avvio.richiudiDopo")}</span>}
      </div>
      <ErrorNote error={toggle.error ?? confirmLang.error ?? review.error} />
    </div>
  );
}

/** Passo 0: partire da un modello o da vuoto (la scelta che cambia tutti i passi dopo). */
function StepZero({ model }: { model: string }) {
  const t = useT();
  return (
    <div
      className="flex flex-wrap items-start gap-x-3 gap-y-2 border-y border-hair py-3"
      data-testid="avvio-passo-zero"
    >
      <span
        aria-hidden="true"
        className="mt-0.5 inline-flex size-7 shrink-0 items-center justify-center border border-rule font-mono text-[12.5px] text-muted"
      >
        0
      </span>
      <div className="flex min-w-0 flex-1 basis-56 flex-col gap-0.5">
        <span className="font-semibold">{t("configurazione.avvio.zero.title")}</span>
        <span className="text-[13px] text-muted">
          {model
            ? t("configurazione.avvio.zero.fatto", { name: t(modelKey(model, "nome")) })
            : t("configurazione.avvio.zero.text")}
        </span>
      </div>
      <Link to="/configurazione/avvio" search={{ tab: model ? "applicato" : "modelli" }} className="btn no-underline">
        {model ? t("configurazione.avvio.vediApplicato") : t("configurazione.avvio.zero.scegli")}
      </Link>
    </div>
  );
}

/** Ordine in cui si sistemano le incoerenze: prima le persone nei ruoli e nei team, poi spazi e processi. */
const ORA_ORDINE: IssueCode[] = [
  "ruoli_scoperti",
  "valutazione_team_senza_membri",
  "team_senza_membri",
  "team_senza_spazio",
  "spazio_senza_responsabile",
  "spazio_team_senza_referente",
  "processo_non_pubblicato",
  "regola_valutazione_mancante",
  "approvazione_senza_politica",
  "valutazione_senza_regola",
  "processo_di_partenza",
];

/** «Ora fai questo»: le cose da sistemare, in ordine, con il collegamento che le sistema. */
function OraFaiQuesto({ percorso }: { percorso?: Percorso }) {
  const t = useT();
  const me = useMe().data;
  const rows = (percorso?.tappe ?? [])
    .filter((tp) => !tp.not_needed)
    .flatMap((tp) => tp.issues)
    .filter((is) => pathOn(me, ISSUE_LINK[is.code].to))
    .sort((a, b) => ORA_ORDINE.indexOf(a.code) - ORA_ORDINE.indexOf(b.code));
  if (rows.length === 0) return null;
  return (
    <section className="flex flex-col gap-2" aria-labelledby="avvio-ora" data-testid="avvio-ora">
      <h2 id="avvio-ora" className="m-0 text-[15px] font-semibold">
        {t("configurazione.avvio.ora.title")}
      </h2>
      <p className="m-0 text-[13px] text-muted">{t("configurazione.avvio.ora.intro")}</p>
      <ol className="m-0 flex list-decimal flex-col gap-1 pl-6">
        {rows.map((is) => {
          const to = ISSUE_LINK[is.code];
          return (
            <li key={is.code} className="pl-1 text-[13.5px]">
              <span className="inline-flex flex-wrap items-center gap-x-3">
                <span data-testid={`percorso-incoerenza-${is.code}`}>
                  {t(`percorso.issue.${is.code}` as Key, { count: is.count })}
                </span>
                <Link
                  to={to.to as never}
                  search={to.search as never}
                  className="touch-44 inline-flex items-center font-semibold text-accent underline"
                >
                  {t(`percorso.fai.${is.code}` as Key)}
                </Link>
              </span>
            </li>
          );
        })}
      </ol>
    </section>
  );
}

// ---------------------------------------------------------------------
// Modelli

const KIND_ORDER: ItemKind[] = [
  "module",
  "type",
  "field",
  "process",
  "review_type",
  "version",
  "team",
  "board",
  "body",
  "catalog",
  "setting",
  "space",
  "plan_template",
  "document_plan",
  "approval_policy",
  "gate_rule",
  "waiver_class",
  "change_model",
  "agenda",
];

function Models({ suggested }: { suggested?: ModelKey }) {
  const t = useT();
  const qc = useQueryClient();
  const models = useQuery({ queryKey: ["avvio", "modelli"], queryFn: avvioApi.models });
  const [open, setOpen] = useState<ModelKey | null>(suggested ?? null);
  const [result, setResult] = useState<AvvioPreview | null>(null);
  // Prima di applicare si chiede conferma: il modello non si toglie con un pulsante.
  const [confirming, setConfirming] = useState(false);
  const confirmRef = useRef<HTMLDivElement>(null);
  useEffect(() => {
    if (confirming) {
      confirmRef.current?.scrollIntoView({ block: "center" });
      confirmRef.current?.querySelector("button")?.focus();
    }
  }, [confirming]);
  // Le cose da fare dopo il modello, nell'ordine giusto.
  const dopo = useQuery({
    queryKey: ["avvio", "percorso"],
    queryFn: avvioApi.percorso,
    retry: false,
    enabled: !!result,
  });
  // Parametri del modello «persona sola»: l'anteprima si rilegge quando si esce dal campo.
  const [draft, setDraft] = useState({ board_key: "HL", team_name: t("configurazione.persona.teamPredefinito") });
  const [params, setParams] = useState<ModelParams>(draft);
  const paramsOf = (k: ModelKey): ModelParams | undefined => (k === "persona_sola" ? params : undefined);
  const preview = useQuery({
    queryKey: ["avvio", "anteprima", open, open === "persona_sola" ? params : null],
    queryFn: () => avvioApi.preview(open!, paramsOf(open!)),
    enabled: !!open && !result,
    retry: false,
  });
  const apply = useMutation({
    mutationFn: (key: ModelKey) =>
      avvioApi.apply(
        key,
        key === "persona_sola"
          ? { board_key: draft.board_key.trim().toUpperCase(), team_name: draft.team_name.trim() }
          : undefined,
      ),
    onSuccess: (data) => {
      setResult(data);
      setConfirming(false);
      qc.invalidateQueries({ queryKey: ["avvio"] });
      qc.invalidateQueries({ queryKey: ["me"] });
      qc.invalidateQueries({ queryKey: ["tenant-modules"] });
    },
  });
  const rows = new Map((models.data?.items ?? []).map((m) => [m.key, m]));
  return (
    <div className="flex flex-col gap-4">
      <p className="m-0 max-w-3xl text-muted">{t("configurazione.avvio.modelli.intro")}</p>
      {models.isPending && <Loading />}
      <ErrorNote error={models.error} />
      <ul className="m-0 flex list-none flex-col p-0">
        {(suggested ? [suggested] : MODEL_KEYS).map((k) => {
          const row = rows.get(k);
          const available = !!row?.available;
          return (
            <li
              key={k}
              className="flex flex-wrap items-start gap-x-4 gap-y-2 border-b border-hair py-3"
              data-testid={`modello-${k}`}
            >
              <div className="flex min-w-0 flex-1 basis-64 flex-col gap-1">
                <span className="font-semibold">
                  {t(modelKey(k, "nome"))}
                  {!available && (
                    <span className="ml-2 border border-rule px-1.5 font-mono text-[11.5px] font-normal text-muted">
                      {t("configurazione.avvio.inArrivo")}
                    </span>
                  )}
                  {row?.applied && (
                    <span className="ml-2 border border-ok px-1.5 font-mono text-[11.5px] font-normal text-ok">
                      {t("configurazione.avvio.applicato")}
                    </span>
                  )}
                </span>
                <span className="text-[13px] text-muted">{t(modelKey(k, "testo"))}</span>
              </div>
              {available && (
                <button
                  className="btn"
                  aria-expanded={open === k}
                  onClick={() => {
                    setResult(null);
                    setConfirming(false);
                    setOpen(open === k ? null : k);
                  }}
                >
                  {open === k ? t("configurazione.avvio.chiudiAnteprima") : t("configurazione.avvio.anteprima")}
                </button>
              )}
              {open === k && (
                <div className="flex w-full basis-full flex-col gap-3 border-t border-hair pt-3">
                  {!result && <ModelSummary k={k} />}
                  {k === "persona_sola" && !result && (
                    <PersonaFields
                      value={draft}
                      onChange={setDraft}
                      onCommit={() =>
                        setParams({
                          board_key: draft.board_key.trim().toUpperCase(),
                          team_name: draft.team_name.trim(),
                        })
                      }
                    />
                  )}
                  {!result && preview.isPending && <Loading />}
                  <ErrorNote error={preview.error} />
                  {!result && preview.data && (
                    <ApplyBar
                      testid="modello-applica"
                      k={k}
                      data={preview.data}
                      confirming={confirming}
                      confirmRef={confirmRef}
                      pending={apply.isPending}
                      disabled={preview.isError}
                      onAsk={() => setConfirming(true)}
                      onCancel={() => setConfirming(false)}
                      onConfirm={() => apply.mutate(k)}
                    />
                  )}
                  {!result && preview.data && <PreviewList data={preview.data} />}
                  {result && <PreviewList data={result} done />}
                  <ErrorNote error={apply.error} />
                  {!result && preview.data && !confirming && (
                    <button
                      className="btn self-start"
                      disabled={apply.isPending || preview.isError}
                      onClick={() => setConfirming(true)}
                      data-testid="modello-applica-fondo"
                    >
                      {t("configurazione.avvio.applica")}
                    </button>
                  )}
                  {result && <OraFaiQuesto percorso={dopo.data} />}
                  {result && (
                    <div className="flex flex-wrap items-center gap-3">
                      {k === "persona_sola" && result.items.some((i) => i.kind === "board") && (
                        <Link
                          to={"/delivery/board" as never}
                          search={{ spazio: result.items.find((i) => i.kind === "board")!.key } as never}
                          className="btn btn-primary no-underline"
                          data-testid="modello-apri-board"
                        >
                          {t("configurazione.persona.fattoVaiBoard")}
                        </Link>
                      )}
                      <Link
                        to="/configurazione/avvio"
                        search={{ tab: "passi" }}
                        className="btn btn-primary no-underline"
                      >
                        {t("configurazione.avvio.tornaAiPassi")}
                      </Link>
                      <Link to="/configurazione/avvio" search={{ tab: "applicato" }} className="btn no-underline">
                        {t("configurazione.avvio.vediApplicato")}
                      </Link>
                    </div>
                  )}
                </div>
              )}
            </li>
          );
        })}
      </ul>
    </div>
  );
}

/** Tre righe in cima: cosa cambia nel lavoro, se si somma agli altri modelli, se si torna indietro. */
function ModelSummary({ k }: { k: ModelKey }) {
  const t = useT();
  return (
    <dl className="m-0 flex flex-col gap-1.5 border-l-2 border-rule pl-3 text-[13px]" data-testid="modello-riepilogo">
      {(["cambia", "somma"] as const).map((r) => (
        <div key={r} className="flex flex-wrap gap-x-2">
          <dt className="font-semibold">{t(`configurazione.avvio.riga.${r}` as Key)}</dt>
          <dd className="m-0 min-w-0 flex-1 basis-64 text-muted">{t(modelKey(k, r))}</dd>
        </div>
      ))}
      <div className="flex flex-wrap gap-x-2">
        <dt className="font-semibold">{t("configurazione.avvio.riga.indietro")}</dt>
        <dd className="m-0 min-w-0 flex-1 basis-64 text-muted">{t("configurazione.avvio.indietro")}</dd>
      </div>
    </dl>
  );
}

function ApplyBar(props: {
  testid: string;
  k: ModelKey;
  data: AvvioPreview;
  confirming: boolean;
  confirmRef: React.RefObject<HTMLDivElement | null>;
  pending: boolean;
  disabled: boolean;
  onAsk: () => void;
  onCancel: () => void;
  onConfirm: () => void;
}) {
  const t = useT();
  if (props.confirming) {
    return (
      <div
        ref={props.confirmRef}
        role="group"
        aria-label={t("configurazione.avvio.conferma.titolo", { name: t(modelKey(props.k, "nome")) })}
        className="flex flex-col gap-2 border border-rule p-3"
        data-testid="modello-conferma-riquadro"
      >
        <p className="m-0 font-semibold">
          {t("configurazione.avvio.conferma.titolo", { name: t(modelKey(props.k, "nome")) })}
        </p>
        <p className="m-0 text-[13px] text-muted">
          {t("configurazione.avvio.conferma.testo", { new: props.data.new, present: props.data.present })}
        </p>
        <div className="flex flex-wrap gap-2">
          <button
            className="btn btn-primary"
            disabled={props.pending}
            onClick={props.onConfirm}
            data-testid="modello-conferma"
          >
            {props.pending ? t("configurazione.avvio.applicazione") : t("configurazione.avvio.conferma.si")}
          </button>
          <button className="btn" disabled={props.pending} onClick={props.onCancel}>
            {t("configurazione.common.annulla")}
          </button>
        </div>
      </div>
    );
  }
  return (
    <div className="flex flex-wrap items-center gap-3">
      <button
        className="btn btn-primary"
        disabled={props.pending || props.disabled}
        onClick={props.onAsk}
        data-testid={props.testid}
      >
        {t("configurazione.avvio.applica")}
      </button>
      <span className="text-[12.5px] text-muted">{t("configurazione.avvio.nonCancellaNiente")}</span>
    </div>
  );
}

type PersonaDraft = { board_key: string; team_name: string };

function PersonaFields({
  value,
  onChange,
  onCommit,
}: {
  value: PersonaDraft;
  onChange: (v: PersonaDraft) => void;
  onCommit: () => void;
}) {
  const t = useT();
  return (
    <div className="flex flex-col gap-3" data-testid="persona-campi">
      <div className="flex flex-wrap gap-3">
        <label className="flex w-40 flex-col gap-1">
          <span className="label">{t("configurazione.persona.chiave")}</span>
          <input
            className="field font-mono uppercase"
            value={value.board_key}
            maxLength={20}
            onChange={(e) => onChange({ ...value, board_key: e.target.value.toUpperCase() })}
            onBlur={onCommit}
            onKeyDown={(e) => e.key === "Enter" && onCommit()}
            aria-describedby="persona-chiave-aiuto"
          />
        </label>
        <label className="flex min-w-48 flex-1 flex-col gap-1">
          <span className="label">{t("configurazione.persona.team")}</span>
          <input
            className="field"
            value={value.team_name}
            maxLength={120}
            onChange={(e) => onChange({ ...value, team_name: e.target.value })}
            onBlur={onCommit}
            onKeyDown={(e) => e.key === "Enter" && onCommit()}
          />
        </label>
      </div>
      <p id="persona-chiave-aiuto" className="m-0 text-[12.5px] text-muted">
        {t("configurazione.persona.chiaveAiuto")} {t("configurazione.persona.teamAiuto")}
      </p>
      <p className="m-0 text-[12.5px] text-muted">{t("configurazione.persona.nota")}</p>
    </div>
  );
}

function PreviewList({ data, done = false }: { data: AvvioPreview; done?: boolean }) {
  const t = useT();
  const unverified = data.items.some((i) => i.unverified);
  return (
    <div className="flex flex-col gap-3" data-testid={done ? "modello-applicato" : "modello-anteprima"}>
      <p className="m-0 font-semibold" role="status">
        {done
          ? t("configurazione.avvio.fatto", { new: data.new, present: data.present })
          : t("configurazione.avvio.creera", { new: data.new, present: data.present })}
      </p>
      {unverified && (
        <p role="note" className="m-0 border border-danger p-3 text-[13px]" data-testid="nota-da-verificare">
          <span className="font-semibold">{t("configurazione.avvio.daVerificare")}. </span>
          {t("configurazione.avvio.notaNormativa")}
        </p>
      )}
      {KIND_ORDER.map((kind) => {
        const items = data.items.filter((i) => i.kind === kind);
        if (items.length === 0) return null;
        const nuovi = items.filter((i) => i.state === "new").length;
        return (
          <details key={kind} className="group border-b border-hair" data-kind={kind}>
            <summary className="flex min-h-11 cursor-pointer flex-wrap items-center gap-x-3 py-1.5">
              <h3 id={`k-${kind}`} className="label m-0 inline">
                {t(`configurazione.avvio.kind.${kind}` as Key)}{" "}
                <span className="font-mono tabular">{items.length}</span>
              </h3>
              <span className="text-[12px] text-muted">
                {t("configurazione.avvio.gruppoConteggio", { new: nuovi, present: items.length - nuovi })}
              </span>
            </summary>
            <ul className="m-0 list-none p-0">
              {items.map((it) => (
                <PreviewRow key={`${it.kind}:${it.key}`} item={it} done={done} />
              ))}
            </ul>
          </details>
        );
      })}
    </div>
  );
}

function PreviewRow({ item, done }: { item: AvvioItem; done: boolean }) {
  const t = useT();
  return (
    <li className="flex flex-wrap items-center gap-x-3 gap-y-1 border-b border-hair py-2" data-state={item.state}>
      <span className="min-w-0 flex-1 basis-48">
        {item.name}
        {item.using ? (
          <span className="block text-[12.5px] text-muted">
            {t("configurazione.avvio.usaOrgano", { name: item.using })}
          </span>
        ) : null}
      </span>
      {item.detail ? (
        <span className="font-mono text-[12px] text-muted tabular">
          {t("configurazione.avvio.voci", { count: item.detail })}
        </span>
      ) : null}
      {item.unverified && (
        <span className="border border-danger px-1.5 font-mono text-[11.5px] text-danger">
          {t("configurazione.avvio.daVerificare")}
        </span>
      )}
      {item.off && (
        <span className="font-mono text-[11.5px] text-muted">
          {item.kind === "module" ? t("configurazione.persona.spento") : t("configurazione.persona.archiviato")}
        </span>
      )}
      <span className={`font-mono text-[11.5px] ${item.state === "new" ? "font-semibold text-fg" : "text-muted"}`}>
        {item.state === "new"
          ? done
            ? t("configurazione.avvio.stato.creato")
            : t("configurazione.avvio.stato.nuovo")
          : t("configurazione.avvio.stato.presente")}
      </span>
    </li>
  );
}

// ---------------------------------------------------------------------
// Cosa è applicato

function AppliedTab() {
  const t = useT();
  const qc = useQueryClient();
  const applied = useQuery({ queryKey: ["avvio", "applicato"], queryFn: avvioApi.applied });
  const [restoring, setRestoring] = useState<string | null>(null);
  const verify = useMutation({
    mutationFn: (key: string) => avvioApi.verify(key),
    onSuccess: (data) => qc.setQueryData(["avvio", "applicato"], data),
  });
  if (applied.isPending) return <Loading />;
  if (!applied.data) return <ErrorNote error={applied.error} />;
  const a = applied.data;
  return (
    <div className="flex flex-col gap-6">
      <p className="m-0 max-w-3xl text-muted">{t("configurazione.avvio.applicato.intro")}</p>

      <section className="flex flex-col" aria-label={t("configurazione.avvio.applicato.modelli")}>
        <SectionTitle>{t("configurazione.avvio.applicato.modelli")}</SectionTitle>
        {a.models.length === 0 && <p className="m-0 text-muted">{t("configurazione.avvio.applicato.nessunModello")}</p>}
        {a.models.map((m) => (
          <div key={m.key} className="border-b border-hair py-2">
            <span className="font-semibold">{t(modelKey(m.key, "nome"))}</span>
            <span className="text-muted">
              {" "}
              —{" "}
              {m.applied_by
                ? t("configurazione.avvio.applicato.il", { date: date(m.applied_at), by: m.applied_by })
                : t("configurazione.avvio.applicato.ilSistema", { date: date(m.applied_at) })}
            </span>
          </div>
        ))}
      </section>

      <section className="flex flex-col" aria-label={t("configurazione.avvio.applicato.processi")}>
        <SectionTitle>{t("configurazione.avvio.applicato.processi")}</SectionTitle>
        {a.processes.map((p) => (
          <div
            key={p.key}
            className="flex flex-col gap-2 border-b border-hair py-2.5"
            data-testid={`processo-${p.key}`}
            data-state={p.state}
          >
            <div className="flex flex-wrap items-center gap-x-3 gap-y-1">
              <span className="min-w-0 flex-1 basis-56">
                <span className="font-semibold">{p.name}</span>
                <span className="text-[12.5px] text-muted">
                  {" "}
                  · {p.type_name} · {t("configurazione.avvio.versione", { n: p.version })}
                </span>
                {p.model && (MODEL_KEYS as string[]).includes(p.model) && (
                  <span className="text-[12.5px] text-muted">
                    {" "}
                    · {t("configurazione.avvio.portatoDal", { name: t(modelKey(p.model, "nome")) })}
                  </span>
                )}
              </span>
              <span
                className={`font-mono text-[11.5px] ${p.state === "modified" ? "font-semibold text-danger" : "text-muted"}`}
              >
                {t(`configurazione.avvio.processo.${p.state}` as Key)}
              </span>
              {p.restored_at && (
                <span className="text-[12px] text-muted">
                  {t("configurazione.avvio.ripristinatoIl", { date: date(p.restored_at) })}
                </span>
              )}
              {p.state === "modified" && restoring !== p.key && (
                <button
                  className="btn"
                  onClick={() => setRestoring(p.key)}
                  aria-label={t("configurazione.avvio.ripristinaPacchetto", { name: p.name })}
                >
                  {t("configurazione.avvio.ripristina")}
                </button>
              )}
            </div>
            {restoring === p.key && (
              <RestorePanel
                p={p}
                onClose={() => setRestoring(null)}
                onDone={(data) => qc.setQueryData(["avvio", "applicato"], data)}
              />
            )}
          </div>
        ))}
      </section>

      <section className="flex flex-col" aria-label={t("configurazione.avvio.applicato.cataloghi")}>
        <SectionTitle>{t("configurazione.avvio.applicato.cataloghi")}</SectionTitle>
        {a.catalogs.length === 0 && (
          <p className="m-0 text-muted">{t("configurazione.avvio.applicato.nessunCatalogo")}</p>
        )}
        {a.catalogs.map((c) => (
          <div
            key={c.key}
            className="flex flex-wrap items-center gap-x-3 gap-y-1 border-b border-hair py-2.5"
            data-testid={`catalogo-${c.key}`}
            data-unverified={c.unverified ? "true" : "false"}
          >
            <span className="min-w-0 flex-1 basis-56">
              <span className="font-semibold">{c.name}</span>
              {c.model && (MODEL_KEYS as string[]).includes(c.model) && (
                <span className="text-[12.5px] text-muted">
                  {" "}
                  · {t("configurazione.avvio.portatoDal", { name: t(modelKey(c.model, "nome")) })}
                </span>
              )}
            </span>
            {c.unverified ? (
              <>
                <span className="border border-danger px-1.5 font-mono text-[11.5px] text-danger">
                  {t("configurazione.avvio.daVerificare")}
                </span>
                <button
                  className="btn"
                  disabled={verify.isPending}
                  onClick={() => verify.mutate(c.key)}
                  aria-label={t("configurazione.avvio.segnaVerificato", { name: c.name })}
                >
                  {t("configurazione.avvio.segnaVerificatoBreve")}
                </button>
              </>
            ) : (
              <span className="text-[12.5px] text-ok">
                {t("configurazione.avvio.verificatoIl", { date: date(c.verified_at), by: c.verified_by ?? "—" })}
              </span>
            )}
          </div>
        ))}
        {a.catalogs.some((c) => c.unverified) && (
          <p role="note" className="mt-2 mb-0 text-[12.5px] text-muted">
            {t("configurazione.avvio.notaNormativa")}
          </p>
        )}
        <ErrorNote error={verify.error} />
      </section>

      <section className="flex flex-col" aria-label={t("configurazione.avvio.applicato.organi")}>
        <SectionTitle>{t("configurazione.avvio.applicato.organi")}</SectionTitle>
        {a.bodies.length === 0 && <p className="m-0 text-muted">{t("configurazione.avvio.applicato.nessunOrgano")}</p>}
        {a.bodies.map((b) => (
          <div key={b.key} className="flex flex-wrap items-center gap-x-3 border-b border-hair py-2">
            <span className="min-w-0 flex-1 basis-48">{b.name}</span>
            <span className="text-[12.5px] text-muted">
              {t("configurazione.avvio.portatoDal", { name: t(modelKey(b.model, "nome")) })}
            </span>
          </div>
        ))}
      </section>

      <section className="flex flex-col" aria-label={t("configurazione.avvio.kind.module")}>
        <SectionTitle>{t("configurazione.avvio.kind.module")}</SectionTitle>
        {a.modules.map((m) => (
          <div key={m.key} className="flex gap-3 border-b border-hair py-2">
            <span className="flex-1">{m.name}</span>
            <span className={`font-mono text-[11.5px] ${m.enabled ? "text-ok" : "text-muted"}`}>
              {m.enabled ? t("configurazione.modules.on") : t("configurazione.modules.off")}
            </span>
          </div>
        ))}
        <Link to="/configurazione/moduli" className="touch-44 mt-2 inline-flex items-center text-accent underline">
          {t("configurazione.avvio.gestisciModuli")}
        </Link>
      </section>
    </div>
  );
}

function RestorePanel({
  p,
  onClose,
  onDone,
}: {
  p: AppliedProcess;
  onClose: () => void;
  onDone: (a: AppliedData) => void;
}) {
  const t = useT();
  const prev = useQuery({ queryKey: ["avvio", "ripristino", p.key], queryFn: () => avvioApi.restorePreview(p.key) });
  const run = useMutation({
    mutationFn: (version: number) => avvioApi.restore(p.key, version),
    onSuccess: (data) => {
      onDone(data);
      onClose();
    },
  });
  const d = prev.data;
  const changes: Change[] = d && d.current ? diffDefinitions(d.current, d.original, t) : [];
  return (
    <div className="flex flex-col gap-3 border border-rule p-3" data-testid="ripristino-pannello">
      <span className="label">{t("configurazione.avvio.cosaCambia")}</span>
      {prev.isPending && <Loading />}
      <ErrorNote error={prev.error} />
      {d && (
        <>
          <p className="m-0 text-[13px]">
            {t("configurazione.avvio.ripristinoSpiega", { name: d.name, version: d.version })}
          </p>
          {changes.length === 0 && <p className="m-0 text-muted">{t("configurazione.avvio.nessunaDifferenza")}</p>}
          <ul className="m-0 flex list-none flex-col gap-2 p-0">
            {changes.map((c, i) => (
              <li
                key={i}
                className="flex flex-col gap-0.5 border-b border-hair pb-2 text-[13px]"
                data-testid="ripristino-differenza"
              >
                <span className="font-semibold">{c.label}</span>
                <span className="text-muted">
                  {t("configurazione.avvio.ora")}: {c.before}
                </span>
                <span>
                  {t("configurazione.avvio.dopo")}: {c.after}
                </span>
              </li>
            ))}
          </ul>
          {d.has_draft && (
            <p role="note" className="m-0 text-[12.5px] text-danger">
              {t("configurazione.avvio.bozzaSostituita")}
            </p>
          )}
          {d.elements > 0 && (
            <p className="m-0 text-[12.5px] text-muted">
              {t("configurazione.avvio.elementiRestano", { count: d.elements })}
            </p>
          )}
          <ErrorNote
            error={
              run.error instanceof ApiError && run.error.status === 409
                ? new ApiError(409, "conflict", t("configurazione.avvio.versioneCambiata"))
                : run.error
            }
          />
          <div className="flex flex-wrap gap-2">
            <button
              className="btn btn-primary"
              disabled={run.isPending || !d.modified}
              onClick={() => run.mutate(d.version)}
            >
              {run.isPending ? t("configurazione.avvio.ripristino") : t("configurazione.avvio.confermaRipristino")}
            </button>
            <button className="btn" onClick={onClose}>
              {t("configurazione.common.annulla")}
            </button>
          </div>
        </>
      )}
    </div>
  );
}

/** Differenze tra la versione in uso e quella di partenza, in parole: fasi, passaggi, gate e regole. */
function diffDefinitions(cur: Definition, orig: Definition, t: ReturnType<typeof useT>): Change[] {
  const phase = (x: Definition["phases"][number]) =>
    `${x.category}${x.description ? ` · ${x.description}` : ""}${x.off_path ? ` · ${t("configurazione.avvio.fuoriPercorso")}` : ""}`;
  const step = (x: Definition["transitions"][number]) =>
    [
      x.label,
      (x.roles ?? []).join(", "),
      (x.gates ?? []).length ? `${t("configurazione.avvio.gate")}: ${(x.gates ?? []).join(", ")}` : "",
      x.when ?? "",
    ]
      .filter(Boolean)
      .join(" · ") || "—";
  return [
    ...diffList(
      t("configurazione.avvio.fase"),
      cur.phases ?? [],
      orig.phases ?? [],
      (x) => x.name,
      (x) => x.name,
      phase,
    ),
    ...diffList(
      t("configurazione.avvio.passaggio"),
      cur.transitions ?? [],
      orig.transitions ?? [],
      (x) => `${(x.from ?? []).join("+")}>${x.to}`,
      (x) => `${(x.from ?? []).join(", ")} → ${x.to}`,
      step,
    ),
    ...diffList(
      t("configurazione.avvio.gate"),
      cur.gates ?? [],
      orig.gates ?? [],
      (x) => x.key,
      (x) => x.name || x.key,
      (x) => x.condition || x.check || x.message || "—",
    ),
    ...diffList(
      t("configurazione.avvio.regola"),
      cur.rules ?? [],
      orig.rules ?? [],
      (x) => x.key,
      (x) => x.name || x.key,
      (x) => `${x.on}${x.when ? ` · ${x.when}` : ""} · ${(x.actions ?? []).map((a) => a.kind).join(", ")}`,
    ),
  ];
}

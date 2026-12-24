// Panoramica del progetto,:
// la scadenza del progetto (sua, o quella delle richieste come valore predefinito);
// le richieste del progetto e «Collega una richiesta» da un selettore;
// ciò che non torna tra progetto, work package, richieste e date, con la voce da aprire;
// le condizioni dell'approvazione delle richieste ancora aperte.
import { useState, type ReactNode } from "react";
import { Link } from "@tanstack/react-router";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { Select } from "../../components/select";
import { ErrorNote, SectionTitle, date, useModuleDraft } from "../../components/ui";
import { useT } from "../../i18n/react";
import { projectKeys, projectsApi, type Coherence, type Overview } from "../../api/projectsApi";
import { ItemLink } from "./shared";
import { ConfirmStep } from "./ConfirmStep";
import { OpenConditions } from "../committees/OpenConditions";

export function ProjectFrame({
  data,
  refKey,
  part = "all",
}: {
  data: Overview;
  refKey: string;
  part?: "all" | "alert" | "rest";
}) {
  const t = useT();
  const coherence = data.numbers.coherence ?? [];
  // «alert»: ciò che non torna e le condizioni aperte (stato, restano in vista); «rest»: scadenza e richieste (Altri dettagli).
  if (part === "rest") {
    return (
      <div className="grid gap-7 md:grid-cols-2">
        <Deadline data={data} refKey={refKey} />
        <Requests data={data} refKey={refKey} />
      </div>
    );
  }
  return (
    <div className="flex flex-col gap-5">
      {coherence.length > 0 && (
        <section
          aria-label={t("projects.coerenza.title")}
          className="flex flex-col gap-2 border-l-[3px] border-flag bg-sel/40 px-3 py-2"
          data-testid="panoramica-coerenza"
        >
          <span className="font-semibold">{t("projects.coerenza.title")}</span>
          <ul className="m-0 flex list-none flex-col gap-1 p-0 text-[13px]">
            {coherence.map((c) => (
              <CoherenceRow key={c.code + (c.ref?.id ?? "")} c={c} />
            ))}
          </ul>
        </section>
      )}
      <OpenConditions refKey={refKey} withRequest />
      {part === "all" && (
        <div className="grid gap-7 md:grid-cols-2">
          <Deadline data={data} refKey={refKey} />
          <Requests data={data} refKey={refKey} />
        </div>
      )}
    </div>
  );
}

function CoherenceRow({ c }: { c: Coherence }) {
  const t = useT();
  const p = { count: c.count, key: c.ref?.key ?? "", state: c.state ?? "", date: c.date ? date(c.date) : "" };
  return (
    <li className="flex flex-wrap items-center gap-x-2">
      <span>{t(`projects.coerenza.${c.code}`, p)}</span>
      {c.ref && <ItemLink itemKey={c.ref.key} title={c.ref.title} />}
    </li>
  );
}

/** Invalida i dati che dipendono dalla testa del progetto. */
function useRefresh() {
  const qc = useQueryClient();
  return () =>
    Promise.all([
      qc.invalidateQueries({ queryKey: ["project-overview"] }),
      qc.invalidateQueries({ queryKey: ["project-plan"] }),
      qc.invalidateQueries({ queryKey: ["element"] }),
      qc.invalidateQueries({ queryKey: projectKeys.list }),
    ]);
}

function Block({ title, children, testId }: { title: string; children: ReactNode; testId: string }) {
  return (
    <section className="flex min-w-0 flex-col gap-2" aria-label={title} data-testid={testId}>
      <SectionTitle>{title}</SectionTitle>
      {children}
    </section>
  );
}

/** Scadenza: quella del progetto o, senza, quella delle richieste; chi pianifica la cambia. */
function Deadline({ data, refKey }: { data: Overview; refKey: string }) {
  const t = useT();
  const refresh = useRefresh();
  const h = data.project;
  // La data scritta resta cambiando scheda (useBozzaModulo); quando quella salvata cambia si riparte da lì.
  const bozza = useModuleDraft(h.deadline ?? h.request_target ?? "", data.can_edit ? `scadenza.${refKey}` : null, {
    notifies: data.can_edit,
  });
  const value = bozza.draft;
  const setValue = bozza.setDraft;
  const [err, setErr] = useState<unknown>(null);
  const [busy, setBusy] = useState(false);
  const save = async (d: string) => {
    setBusy(true);
    setErr(null);
    try {
      await projectsApi.setDeadline(refKey, d);
      await refresh();
    } catch (e) {
      setErr(e);
    } finally {
      setBusy(false);
    }
  };
  const source =
    h.target_kind === "project"
      ? t("projects.scadenza.ofProject")
      : h.target_kind
        ? t(`projects.scadenza.from.${h.target_kind}`)
        : "";
  return (
    <Block title={t("projects.scadenza.title")} testId="panoramica-scadenza">
      {h.target ? (
        <span className="flex flex-wrap items-baseline gap-x-2">
          <span className="tabular font-semibold">{date(h.target)}</span>
          <span className="text-[12.5px] text-muted">{source}</span>
        </span>
      ) : (
        <span className="font-semibold text-flag">{t("projects.scadenza.none")}</span>
      )}
      {data.can_edit && (
        <form
          className="flex flex-wrap items-end gap-2"
          onSubmit={(e) => {
            e.preventDefault();
            if (value) void save(value);
          }}
        >
          <label className="flex flex-col gap-1">
            <span className="label">{t("projects.scadenza.label")}</span>
            <input type="date" className="field" value={value} onChange={(e) => setValue(e.target.value)} />
          </label>
          <button type="submit" className="btn touch-44" disabled={busy || !value || value === h.deadline}>
            {t("projects.scadenza.save")}
          </button>
          {h.deadline && (
            <button type="button" className="btn btn-quiet touch-44" disabled={busy} onClick={() => void save("")}>
              {h.request_target ? t("projects.scadenza.useRequest") : t("projects.scadenza.clear")}
            </button>
          )}
        </form>
      )}
      {data.can_edit && !h.deadline && (
        <span className="text-[12px] text-muted">
          {h.request_target ? t("projects.scadenza.helpRequest") : t("projects.scadenza.help")}
        </span>
      )}
      <ErrorNote error={err} />
    </Block>
  );
}

/** Richieste del progetto e «Collega una richiesta». */
function Requests({ data, refKey }: { data: Overview; refKey: string }) {
  const t = useT();
  const refresh = useRefresh();
  const list = data.project.requests;
  const candidates = useQuery({
    queryKey: ["project-request-candidates", refKey],
    queryFn: () => projectsApi.requestCandidates(refKey),
    enabled: data.can_edit,
  });
  const [pick, setPick] = useState("");
  const [err, setErr] = useState<unknown>(null);
  const [busy, setBusy] = useState(false);
  const attach = async () => {
    setBusy(true);
    setErr(null);
    try {
      await projectsApi.attachRequest(refKey, pick);
      setPick("");
      await Promise.all([refresh(), candidates.refetch()]);
    } catch (e) {
      setErr(e);
    } finally {
      setBusy(false);
    }
  };
  const items = candidates.data?.items ?? [];
  // «Togli dal progetto»: i work package nati dagli impatti restano; dopo, la richiesta torna fra quelle da collegare.
  const detach = async (key: string) => {
    setBusy(true);
    setErr(null);
    try {
      await projectsApi.detachRequest(refKey, key);
      await Promise.all([refresh(), candidates.refetch()]);
    } catch (e) {
      setErr(e);
    } finally {
      setBusy(false);
    }
  };
  return (
    <Block title={t("projects.richieste.title")} testId="panoramica-richieste">
      {list.length === 0 ? (
        <p className="m-0 text-[13px] text-muted">{t("projects.richieste.none")}</p>
      ) : (
        <ul className="m-0 list-none p-0">
          {list.map((r) => (
            <li key={r.id} className="flex flex-wrap items-center justify-between gap-x-3 border-b border-hair py-1">
              {r.restricted ? (
                <span className="text-muted">{t("projects.restricted")}</span>
              ) : (
                <Link
                  to="/e/$key"
                  params={{ key: r.key }}
                  className="inline-flex min-h-[44px] items-center gap-1.5 text-accent no-underline hover:underline md:min-h-0"
                >
                  <span className="font-mono text-[11.5px] font-medium">{r.key}</span>
                  <span className="text-fg">{r.title}</span>
                </Link>
              )}
              {!r.restricted && <span className="text-[12.5px] text-muted">{r.state}</span>}
              {!r.carries_scope && (
                <span className="basis-full text-[12.5px] text-muted">{t("projects.richieste.additional")}</span>
              )}
              {!r.restricted && data.can_edit && (
                <ConfirmStep
                  primary={false}
                  label={t("projects.manageables.request.detach")}
                  question={t("projects.manageables.request.detachAsk", { key: r.key })}
                  confirmLabel={t("projects.manageables.request.detachYes")}
                  onConfirm={() => void detach(r.key)}
                  disabled={busy}
                  testId={`richiesta-togli-${r.key}`}
                />
              )}
            </li>
          ))}
        </ul>
      )}
      {data.can_edit && (
        <div className="flex flex-col gap-1.5">
          {candidates.data && items.length === 0 ? (
            <span className="text-[12.5px] text-muted">{t("projects.richieste.noCandidates")}</span>
          ) : (
            <div className="flex flex-wrap items-end gap-2">
              <Select
                className="field w-full sm:w-80"
                aria-label={t("projects.richieste.attach")}
                value={pick}
                onChange={(e) => setPick(e.target.value)}
              >
                <option value="">{t("projects.richieste.choose")}</option>
                {items.map((c) => (
                  <option key={c.id} value={c.id}>{`${c.key} · ${c.title} · ${c.state}`}</option>
                ))}
              </Select>
              <button type="button" className="btn touch-44" disabled={busy || !pick} onClick={() => void attach()}>
                {t("projects.richieste.attach")}
              </button>
            </div>
          )}
          <span className="text-[12px] text-muted">{t("projects.richieste.help")}</span>
        </div>
      )}
      <ErrorNote error={err} />
    </Block>
  );
}

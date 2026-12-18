// Configurazione → Change → Modelli standard (ondata 3, C7). Un modello dice quando un change è «standard»:
// una condizione sui dati del change e della sua applicazione, una finestra, una scadenza e quanti change
// rivedere a campione. Lo approva il CAB; finché è approvato e non scaduto, i change che lo rispettano si
// autorizzano senza riunione. Server: internal/api/cab.go.
import { useEffect, useState } from "react";
import { Link } from "@tanstack/react-router";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { api } from "../../api";
import { cabApi, type CabWindow, type ChangeModel } from "../../cabApi";
import { PageHeader, useMe } from "../../shell";
import { ErrorNote, Loading, SectionTitle, useInvioUnico } from "../../ui";
import { EmptyState } from "../../emptyState";
import { ConditionBuilder } from "../processEditor/ConditionBuilder";
import { fmtDate, loc } from "../../i18n/format";
import { useT } from "../../i18n/react";
import { ElencoVerifichePartenza } from "../change/ElencoVerifiche";

const dayNames = () =>
  Array.from({ length: 7 }, (_, i) =>
    new Intl.DateTimeFormat(loc(), { weekday: "short" }).format(new Date(2024, 0, i + 1)),
  );
const NO_WINDOW: CabWindow = { days: [1, 2, 3, 4, 5], from: "08:00", to: "18:00", timezone: "Europe/Rome" };

export function ModelliStandardPage() {
  const t = useT();
  const me = useMe();
  const perms = me.data?.active_tenant?.permissions ?? [];
  const canWrite = perms.includes("*") || perms.includes("element.write");
  const list = useQuery({ queryKey: ["change-models"], queryFn: cabApi.models });
  const [open, setOpen] = useState<string | null>(null);
  const [creating, setCreating] = useState(false);
  return (
    <>
      <PageHeader path={t("cab.path")} title={t("cab.modelli.title")} aiuto={t("cab.modelli.intro")} />
      <div className="flex max-w-4xl flex-col gap-5 px-4 pb-12 md:px-7">
        {canWrite && !creating && (
          <button className="btn btn-primary self-start" data-testid="nuovo-modello" onClick={() => setCreating(true)}>
            {t("cab.modelli.nuovo")}
          </button>
        )}
        {creating && (
          <NuovoModello
            onDone={(m) => {
              setCreating(false);
              setOpen(m.key);
              void list.refetch();
            }}
            onCancel={() => setCreating(false)}
          />
        )}
        {list.isLoading && <Loading />}
        <ErrorNote error={list.error} />
        {list.data && list.data.items.length === 0 && !creating && (
          <EmptyState title={t("cab.modelli.vuoto.title")} text={t("cab.modelli.vuoto.text")} />
        )}
        {list.data && list.data.items.length > 0 && (
          <ul className="m-0 flex list-none flex-col p-0" data-testid="elenco-modelli">
            {list.data.items.map((m) => (
              <ModelloRiga
                key={m.id}
                m={m}
                open={open === m.key}
                onToggle={() => setOpen(open === m.key ? null : m.key)}
                canWrite={canWrite}
              />
            ))}
          </ul>
        )}
        <ElencoVerifichePartenza />
      </div>
    </>
  );
}

/** Perché il modello vale o no, in una riga. */
function Validita({ m }: { m: ChangeModel }) {
  const t = useT();
  if (m.active) return <span className="text-ok">{t("cab.modelli.vale")}</span>;
  return <span className={m.revoke_proposed_at ? "text-flag" : "text-muted"}>{m.why || t("cab.modelli.nonVale")}</span>;
}

function ModelloRiga({
  m,
  open,
  onToggle,
  canWrite,
}: {
  m: ChangeModel;
  open: boolean;
  onToggle: () => void;
  canWrite: boolean;
}) {
  return (
    <li className="border-b border-hair" data-testid={`modello-${m.key}`}>
      <button
        className="flex w-full flex-wrap items-baseline gap-x-3 gap-y-0.5 py-3 text-left"
        aria-expanded={open}
        onClick={onToggle}
      >
        <span className="font-mono text-[12.5px] text-accent">{m.key}</span>
        <span className="min-w-0 flex-1 font-semibold">{m.title}</span>
        <span className="border border-rule px-1.5 text-[12px]">{m.state}</span>
        <span className="basis-full pl-0 text-[12.5px] sm:basis-auto">
          <Validita m={m} />
        </span>
      </button>
      {open && <ModelloDettaglio m={m} canWrite={canWrite} />}
    </li>
  );
}

function windowText(w: CabWindow, days: string[]): string {
  const d = w.days.length === 0 || w.days.length === 7 ? "" : w.days.map((x) => days[x - 1]).join(", ");
  const h = w.from === w.to ? "" : `${w.from}–${w.to}`;
  return [d, h, w.timezone].filter(Boolean).join(" · ");
}

function ModelloDettaglio({ m, canWrite }: { m: ChangeModel; canWrite: boolean }) {
  const t = useT();
  const qc = useQueryClient();
  const refresh = () => qc.invalidateQueries({ queryKey: ["change-models"] });
  const editable = m.editable && canWrite;
  const [condition, setCondition] = useState(m.condition);
  const [win, setWin] = useState<CabWindow | null>(m.window);
  const [until, setUntil] = useState(m.valid_until ?? "");
  const [sample, setSample] = useState(String(m.sample_rate));
  useEffect(() => {
    setCondition(m.condition);
    setWin(m.window);
    setUntil(m.valid_until ?? "");
    setSample(String(m.sample_rate));
  }, [m.condition, m.window, m.valid_until, m.sample_rate]);
  const days = dayNames();
  const dirty =
    condition !== m.condition ||
    JSON.stringify(win) !== JSON.stringify(m.window) ||
    until !== (m.valid_until ?? "") ||
    sample !== String(m.sample_rate);
  const save = useInvioUnico({
    mutationFn: () =>
      cabApi.update(m.key, {
        condition,
        ...(win ? { window: win } : { clear_window: true }),
        valid_until: until,
        sample_rate: Number(sample) || 0,
      }),
    onSuccess: refresh,
  });
  const ask = useInvioUnico({ mutationFn: () => api.transition(m.id, "In approvazione"), onSuccess: refresh });
  const [reopening, setReopening] = useState(false);
  const [reopenWhy, setReopenWhy] = useState("");
  const reopen = useInvioUnico({
    mutationFn: () => api.transition(m.id, "Bozza", reopenWhy.trim()),
    onSuccess: () => {
      setReopening(false);
      setReopenWhy("");
      void refresh();
    },
  });
  const [revoking, setRevoking] = useState(false);
  const [revokeWhy, setRevokeWhy] = useState("");
  const revoke = useInvioUnico({
    mutationFn: () => cabApi.proposeRevocation(m.key, revokeWhy.trim()),
    onSuccess: () => {
      setRevoking(false);
      setRevokeWhy("");
      void refresh();
    },
  });
  const approved = m.state_category === "done";
  const closed = m.state_category === "cancelled";
  return (
    <div className="flex flex-col gap-4 pb-5 pl-0 md:pl-4" data-testid={`dettaglio-${m.key}`}>
      {m.description && <p className="m-0 text-muted">{m.description}</p>}
      {m.revoke_proposed_at && (
        <div className="flex flex-col gap-1 border border-flag p-3" role="status" data-testid="revoca-proposta">
          <span className="font-semibold">
            {t("cab.modelli.revoca.proposta", { date: fmtDate(m.revoke_proposed_at) })}
          </span>
          {m.revoke_reason && <span className="text-[13px]">{m.revoke_reason}</span>}
          <span className="text-[12.5px] text-muted">{t("cab.modelli.revoca.nota")}</span>
        </div>
      )}
      {m.state === "In approvazione" && <p className="m-0 text-[13px] text-muted">{t("cab.modelli.inApprovazione")}</p>}
      {editable ? (
        <form
          className="flex flex-col gap-4"
          onSubmit={(e) => {
            e.preventDefault();
            save.mutate();
          }}
        >
          <ConditionBuilder
            value={condition}
            onChange={setCondition}
            type="change"
            count={(c) => cabApi.preview(c)}
            noun={t("cab.modelli.noun")}
            label={t("cab.modelli.condizione")}
            empty={t("cab.modelli.condizioneVuota")}
          />
          <fieldset className="m-0 flex min-w-0 flex-col gap-2 border-0 p-0">
            <legend className="label mb-1 p-0">{t("cab.modelli.finestra")}</legend>
            <label className="flex items-center gap-2 text-[13px]">
              <input
                type="checkbox"
                checked={win !== null}
                onChange={(e) => setWin(e.target.checked ? NO_WINDOW : null)}
              />
              {t("cab.modelli.finestraSolo")}
            </label>
            {win && (
              <>
                <div className="flex flex-wrap items-center gap-1.5">
                  {days.map((d, i) => {
                    const on = win.days.includes(i + 1);
                    return (
                      <button
                        key={d}
                        type="button"
                        aria-pressed={on}
                        className={`border px-2 py-1 text-[12.5px] ${on ? "border-accent bg-sel font-semibold" : "border-hair"}`}
                        onClick={() =>
                          setWin({
                            ...win,
                            days: on ? win.days.filter((x) => x !== i + 1) : [...win.days, i + 1].sort(),
                          })
                        }
                      >
                        {d}
                      </button>
                    );
                  })}
                </div>
                <div className="flex flex-wrap items-center gap-2 text-[13px]">
                  {t("cab.modelli.dalle")}
                  <input
                    type="time"
                    className="field w-28 py-1 font-mono"
                    aria-label={t("cab.modelli.dalle")}
                    value={win.from}
                    onChange={(e) => setWin({ ...win, from: e.target.value })}
                  />
                  {t("cab.modelli.alle")}
                  <input
                    type="time"
                    className="field w-28 py-1 font-mono"
                    aria-label={t("cab.modelli.alle")}
                    value={win.to}
                    onChange={(e) => setWin({ ...win, to: e.target.value })}
                  />
                  <span className="text-[12px] text-muted">{win.timezone}</span>
                </div>
              </>
            )}
          </fieldset>
          <div className="flex flex-wrap items-end gap-4">
            <label className="flex flex-col gap-1">
              <span className="label">{t("cab.modelli.scadenza")}</span>
              <input
                type="date"
                className="field w-auto font-mono"
                value={until}
                onChange={(e) => setUntil(e.target.value)}
              />
            </label>
            <label className="flex flex-col gap-1">
              <span className="label">{t("cab.modelli.campione")}</span>
              <input
                type="number"
                min={0}
                max={100}
                className="field w-24 font-mono"
                value={sample}
                onChange={(e) => setSample(e.target.value)}
              />
            </label>
            <p className="m-0 basis-full text-[12px] text-muted">{t("cab.modelli.campioneAiuto")}</p>
          </div>
          <ErrorNote error={save.error} />
          <div className="flex flex-wrap items-center gap-2">
            <button className="btn" disabled={save.isPending || !dirty}>
              {t("cab.modelli.salva")}
            </button>
            <button
              type="button"
              className="btn btn-primary"
              disabled={ask.isPending || dirty || !m.condition.trim()}
              onClick={() => ask.mutate()}
              data-testid="chiedi-approvazione"
            >
              {t("cab.modelli.chiedi")}
            </button>
            {dirty && <span className="text-[12.5px] text-muted">{t("cab.modelli.salvaPrima")}</span>}
          </div>
          <ErrorNote error={ask.error} />
        </form>
      ) : (
        <dl className="m-0 grid grid-cols-1 gap-x-6 gap-y-2 sm:grid-cols-[10rem_1fr]">
          <dt className="label">{t("cab.modelli.condizione")}</dt>
          <dd className="m-0 break-words font-mono text-[12.5px]">{m.condition || t("cab.modelli.condizioneVuota")}</dd>
          <dt className="label">{t("cab.modelli.finestra")}</dt>
          <dd className="m-0">{m.window ? windowText(m.window, days) : t("cab.modelli.sempre")}</dd>
          <dt className="label">{t("cab.modelli.scadenza")}</dt>
          <dd className="m-0">{m.valid_until ? fmtDate(m.valid_until) : t("cab.modelli.nessunaScadenza")}</dd>
          <dt className="label">{t("cab.modelli.campione")}</dt>
          <dd className="m-0">{m.sample_rate}%</dd>
        </dl>
      )}
      <p className="m-0 text-[12.5px] text-muted">{t("cab.modelli.usato", { count: m.used })}</p>
      <div className="flex flex-wrap items-center gap-3">
        <Link to="/e/$key" params={{ key: m.key }} className="text-[13px]">
          {t("cab.modelli.apri")}
        </Link>
        {canWrite && approved && !m.revoke_proposed_at && !revoking && (
          <button className="btn py-1" onClick={() => setRevoking(true)}>
            {t("cab.modelli.revoca.proponi")}
          </button>
        )}
        {canWrite && (approved || closed) && !reopening && (
          <button className="btn py-1" onClick={() => setReopening(true)}>
            {t("cab.modelli.riapri")}
          </button>
        )}
      </div>
      {revoking && (
        <form
          className="flex flex-col gap-2"
          onSubmit={(e) => {
            e.preventDefault();
            revoke.mutate();
          }}
        >
          <label className="flex flex-col gap-1">
            <span className="label">{t("cab.modelli.revoca.perche")}</span>
            <textarea
              className="field min-h-16"
              required
              value={revokeWhy}
              onChange={(e) => setRevokeWhy(e.target.value)}
            />
          </label>
          <p className="m-0 text-[12.5px] text-muted">{t("cab.modelli.revoca.effetto")}</p>
          <div className="flex gap-2">
            <button className="btn btn-danger" disabled={revoke.isPending || !revokeWhy.trim()}>
              {t("cab.modelli.revoca.conferma")}
            </button>
            <button type="button" className="btn" onClick={() => setRevoking(false)}>
              {t("cab.modelli.annulla")}
            </button>
          </div>
          <ErrorNote error={revoke.error} />
        </form>
      )}
      {reopening && (
        <form
          className="flex flex-col gap-2"
          onSubmit={(e) => {
            e.preventDefault();
            reopen.mutate();
          }}
        >
          <label className="flex flex-col gap-1">
            <span className="label">{t("cab.modelli.riapriPerche")}</span>
            <textarea
              className="field min-h-16"
              required
              value={reopenWhy}
              onChange={(e) => setReopenWhy(e.target.value)}
            />
          </label>
          <p className="m-0 text-[12.5px] text-muted">{t("cab.modelli.riapriEffetto")}</p>
          <div className="flex gap-2">
            <button className="btn btn-primary" disabled={reopen.isPending || !reopenWhy.trim()}>
              {t("cab.modelli.riapri")}
            </button>
            <button type="button" className="btn" onClick={() => setReopening(false)}>
              {t("cab.modelli.annulla")}
            </button>
          </div>
          <ErrorNote error={reopen.error} />
        </form>
      )}
    </div>
  );
}

function NuovoModello({ onDone, onCancel }: { onDone: (m: ChangeModel) => void; onCancel: () => void }) {
  const t = useT();
  const [title, setTitle] = useState("");
  const [description, setDescription] = useState("");
  const create = useInvioUnico({
    mutationFn: () => cabApi.create({ title: title.trim(), description: description.trim() }),
    onSuccess: onDone,
  });
  return (
    <form
      className="flex max-w-xl flex-col gap-3 border border-rule p-4"
      data-testid="form-nuovo-modello"
      onSubmit={(e) => {
        e.preventDefault();
        create.mutate();
      }}
    >
      <SectionTitle>{t("cab.modelli.nuovo")}</SectionTitle>
      <label className="flex flex-col gap-1">
        <span className="label">{t("cab.modelli.nome")}</span>
        <input
          className="field"
          required
          maxLength={200}
          value={title}
          onChange={(e) => setTitle(e.target.value)}
          placeholder={t("cab.modelli.nomeEsempio")}
        />
      </label>
      <label className="flex flex-col gap-1">
        <span className="label">{t("cab.modelli.descrizione")}</span>
        <textarea className="field min-h-16" value={description} onChange={(e) => setDescription(e.target.value)} />
      </label>
      <p className="m-0 text-[12.5px] text-muted">{t("cab.modelli.nuovoAiuto")}</p>
      <ErrorNote error={create.error} />
      <div className="flex gap-2">
        <button className="btn btn-primary" disabled={create.isPending || !title.trim()}>
          {t("cab.modelli.crea")}
        </button>
        <button type="button" className="btn" onClick={onCancel}>
          {t("cab.modelli.annulla")}
        </button>
      </div>
    </form>
  );
}

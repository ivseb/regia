// «Dati della domanda» di una richiesta: si leggono e si cambiano tutti dopo
// la creazione (unità richiedente, motivazione, obbligo normativo, scadenza normativa, data desiderata, stima), le date si
// svuotano. Cambiare l'obbligo chiede il perché; dopo l'approvazione anche cambiare la stima, e se supera
// l'importo approvato il modulo lo dice prima di salvare: serve una nuova approvazione.
import { useEffect, useRef, useState, type ReactNode } from "react";
import { useMutation } from "@tanstack/react-query";
import { call, type ElementDetail } from "../../api";
import { useMe } from "../../shell";
import { EditLink, canCorrectNow, readOnlyReason } from "../../components/fields";
import { SectionTitle, date, euro, euroRange, firma, useModuleDraft } from "../../components/ui";
import { EntitySelect, Select } from "../../components/select";
import { useT } from "../../i18n/react";
import { driverName } from "../elements/ElementSections";
import { REMEDY_EVENT, takeRemedy, type RemedyEvent } from "../../components/Remedy";
import type { ClearNeed, FieldLock } from "../../api/blocksApi";
import { BlockError, LockNote, Lucchetto, NeedNote, ProposalBlocksElement } from "../../components/Blocks";
import { DataRows, type DataRow } from "./DataRows";
import { periodLabel, quarterLabel, quarterOptions } from "./quarters";

const DRIVERS = ["strategic", "regulatory", "operational", "efficiency", "risk"] as const;

/** I dati che si mandano (demand.Data); "" svuota driver e date, clear svuota le stime. */
type DemandPatch = {
  requesting_unit_id?: string;
  driver?: string;
  is_mandatory?: boolean;
  regulatory_deadline?: string;
  desired_date?: string;
  estimate_low_cents?: number;
  estimate_high_cents?: number;
  estimate_effort_days?: number;
  /** Stima di massima nel tempo: i due trimestri insieme; "" su entrambi la toglie. */
  period_from?: string;
  period_to?: string;
  reason?: string;
  clear?: ("estimate_low_cents" | "estimate_high_cents" | "estimate_effort_days")[];
};

const patchDemand = (id: string, d: DemandPatch) =>
  call<void>("PATCH", `/demand/requests/${encodeURIComponent(id)}`, d);

/** k€ con la virgola o il punto → centesimi; vuoto → undefined. */
const kToCents = (v: string) => (v.trim() ? Math.round(Number(v.replace(",", ".")) * 100_000) : undefined);
const centsToK = (c: number | null | undefined) => (c == null ? "" : String(c / 100_000));
const day = (iso: string | null | undefined) => (iso ? iso.slice(0, 10) : "");

/** Importo dell'ultima approvazione di fase della richiesta, se c'è. */
export function approvedAmount(detail: ElementDetail): number | null {
  for (const r of detail.approvals as (ElementDetail["approvals"][number] & { subject?: string })[]) {
    if (
      (r.subject ?? "stage_gate") === "stage_gate" &&
      (r.status === "approved" || r.status === "approved_with_conditions")
    )
      return r.amount_cents;
  }
  return null;
}

type Form = {
  unit: string;
  driver: string;
  mandatory: boolean;
  deadline: string;
  desired: string;
  from: string;
  to: string;
  low: string;
  high: string;
  days: string;
  reason: string;
};
/** only: il dato che si sta correggendo da solo, perché la fase lo blocca ("" = tutti quelli liberi). */
type Bozza = Form & { editing: boolean; only: string };
const EMPTY: Form = {
  unit: "",
  driver: "",
  mandatory: false,
  deadline: "",
  desired: "",
  from: "",
  to: "",
  low: "",
  high: "",
  days: "",
  reason: "",
};
const fromDemand = (d: NonNullable<ElementDetail["demand"]>): Form => ({
  unit: d.requesting_unit_id ?? "",
  driver: d.driver ?? "",
  mandatory: d.is_mandatory,
  deadline: day(d.regulatory_deadline),
  desired: day(d.desired_date),
  from: d.period_from ?? "",
  to: d.period_to ?? "",
  low: centsToK(d.estimate_low_cents),
  high: centsToK(d.estimate_high_cents),
  days: d.estimate_effort_days != null ? String(d.estimate_effort_days) : "",
  reason: "",
});

export function DemandData({ detail, onDone }: { detail: ElementDetail; onDone: () => void }) {
  const t = useT();
  const d = detail.demand;
  const perms = useMe().data?.active_tenant?.permissions ?? [];
  // Il server verifica comunque (anche demand manager e PMO della richiesta): qui si evita di offrire un'azione rifiutata.
  // Chiusa o in approvazione la richiesta è in sola lettura: lo dice la testata (fields.tsx, readOnlyReason).
  const canEdit = (perms.includes("*") || perms.includes("element.write")) && readOnlyReason(detail) === null;
  const ref = useRef<HTMLElement>(null);
  // Il modulo aperto e ciò che si sta scrivendo restano cambiando scheda; uscendo dalla pagina
  // con modifiche si chiede conferma (useBozzaModulo).
  const saved: Bozza = { editing: false, only: "", ...(d ? fromDemand(d) : EMPTY) };
  const bozza = useModuleDraft<Bozza>(saved, `dati-domanda.${detail.element.id}`, {
    modified: (b, s) => b.editing && firma({ ...b, editing: false, only: "" }) !== firma(s),
  });
  const { editing, only, ...f } = bozza.draft;
  const setF = (next: Form) => bozza.setDraft({ ...next, editing: true, only });
  const setEditing = (on: boolean) => (on ? bozza.setDraft((b) => ({ ...b, editing: true })) : bozza.discard());
  // «Salvato»: conferma dopo il salvataggio; sparisce alla prossima modifica.
  const [saved2, setSaved2] = useState(false);
  const open = (one = "") => {
    if (!d || editing) return;
    setSaved2(false);
    bozza.setDraft({ ...fromDemand(d), editing: true, only: one });
  };
  // «Aggiorna la stima» dal rimedio di un controllo bloccante (Remedy.tsx): annunciato con la pagina già
  // aperta (evento) o prima che la scheda dei dettagli fosse disegnata (takeRemedy).
  useEffect(() => {
    if (d && takeRemedy("estimate")) {
      open();
      ref.current?.scrollIntoView({ block: "center" });
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [!!d]);
  useEffect(() => {
    const on = (e: Event) => {
      if ((e as RemedyEvent).detail?.kind === "estimate" && takeRemedy("estimate")) {
        open();
        ref.current?.scrollIntoView({ block: "center" });
      }
    };
    window.addEventListener(REMEDY_EVENT, on);
    return () => window.removeEventListener(REMEDY_EVENT, on);
  });
  const save = useMutation({
    mutationFn: () => {
      const p: DemandPatch = {};
      if (f.unit !== (d?.requesting_unit_id ?? "")) p.requesting_unit_id = f.unit;
      if (f.driver !== (d?.driver ?? "")) p.driver = f.driver;
      if (f.mandatory !== d?.is_mandatory) p.is_mandatory = f.mandatory;
      if (f.deadline !== day(d?.regulatory_deadline)) p.regulatory_deadline = f.deadline;
      if (f.desired !== day(d?.desired_date)) p.desired_date = f.desired;
      if (f.from !== (d?.period_from ?? "") || f.to !== (d?.period_to ?? "")) {
        p.period_from = f.from;
        p.period_to = f.to;
      }
      const low = kToCents(f.low),
        high = kToCents(f.high);
      if (low !== undefined && low !== d?.estimate_low_cents) p.estimate_low_cents = low;
      if (high !== undefined && high !== d?.estimate_high_cents) p.estimate_high_cents = high;
      if (f.days.trim() && Number(f.days.replace(",", ".")) !== d?.estimate_effort_days)
        p.estimate_effort_days = Number(f.days.replace(",", "."));
      // Una stima cancellata dal campo si toglie: prima restava quella vecchia, senza dirlo (il server legge
      // un numero che manca come «non cambiare»).
      const clear: NonNullable<DemandPatch["clear"]> = [];
      if (low === undefined && d?.estimate_low_cents != null) clear.push("estimate_low_cents");
      if (high === undefined && d?.estimate_high_cents != null) clear.push("estimate_high_cents");
      if (!f.days.trim() && d?.estimate_effort_days != null) clear.push("estimate_effort_days");
      if (clear.length > 0) p.clear = clear;
      if (f.reason.trim()) p.reason = f.reason.trim();
      return patchDemand(detail.element.id, p);
    },
    onSuccess: () => {
      bozza.discard();
      setSaved2(true);
      onDone();
    },
  });
  if (!d) return null;
  // Un dato bloccato si corregge anche senza poter modificare il resto: bastano i ruoli scelti per quel dato.
  const show = editing && (canEdit || !!only);
  // Dati bloccati nella fase della richiesta (blocchi per fase): in sola lettura, con il motivo e il rimedio.
  // Chi li può correggere li apre uno alla volta con «Correggi», e al salvataggio scrive il motivo.
  const locks: Record<string, FieldLock> = (d as typeof d & { locks?: Record<string, FieldLock> }).locks ?? {};
  const can = (l: FieldLock) => canCorrectNow(detail, l);
  const lk = (...keys: string[]) => keys.map((k) => locks[k]).filter(Boolean);
  // Le stime che il processo chiede per una fase già raggiunta: si cambiano, non si svuotano (engine/clear.go).
  const needed: Record<string, ClearNeed> = (d as typeof d & { needed?: Record<string, ClearNeed> }).needed ?? {};
  // Una nota per ogni modo di rimediare, con i dati di cui parla.
  const notes: { lock: FieldLock; names: string[] }[] = [];
  for (const l of Object.values(locks)) {
    if (can(l)) continue;
    const same = notes.find((n) => n.lock.until === l.until && n.lock.correct_by?.join() === l.correct_by?.join());
    if (same) same.names.push(l.name);
    else notes.push({ lock: l, names: [l.name] });
  }
  const refKey = detail.element.key || detail.element.id;
  const approved = approvedAmount(detail);
  const newHigh = kToCents(f.high);
  const estimateChanged =
    (kToCents(f.low) ?? null) !== (d.estimate_low_cents ?? null) ||
    (newHigh ?? null) !== (d.estimate_high_cents ?? null);
  const over = approved != null && newHigh != null && newHigh > approved ? newHigh - approved : 0;
  // Mentre si corregge un dato bloccato il motivo lo chiede il dialogo, con l'effetto della correzione.
  const needReason = f.mandatory !== d.is_mandatory || (approved != null && estimateChanged);
  const row = (id: string, name: string, value: string, ...keys: string[]): DataRow => ({
    id,
    name,
    value,
    locks: lk(...keys),
  });
  const days = d.estimate_effort_days;
  const rows: DataRow[] = [
    row("unit", t("work.elementsections.requestingUnit"), d.requesting_unit ?? "—", "unit"),
    row("driver", t("work.elementsections.driver"), d.driver ? driverName(d.driver) : "—", "driver"),
    row(
      "mandatory",
      t("requestData.mandatory"),
      d.is_mandatory ? t("requestData.yes") : t("requestData.no"),
      "mandatory",
    ),
    row("deadline", t("requestData.deadline"), date(d.regulatory_deadline), "regulatory_deadline"),
    row("desired", t("work.elementsections.desiredDate"), date(d.desired_date), "desired_date"),
    row("period", t("requestData.period"), periodLabel(d.period_from, d.period_to, t) || "—", "period"),
    row(
      "estimate",
      t("work.elementsections.estimate"),
      euroRange(d.estimate_low_cents, d.estimate_high_cents),
      "estimate_min",
      "estimate_max",
    ),
    row(
      "days",
      t("work.elementsections.effort"),
      days != null ? t("work.elementsections.personDays", { count: days }) : "—",
      "person_days",
    ),
  ];
  if (approved != null) rows.push(row("approved", t("requestData.approved"), euro(approved)));
  const quarters = quarterOptions(new Date(), [d.period_from, d.period_to]);
  const set = (k: keyof typeof f) => (e: { target: { value: string } }) => setF({ ...f, [k]: e.target.value });
  // I campi del modulo: quelli modificabili in cima, quelli bloccati dalla fase raccolti sotto, ognuno con il
  // lucchetto e fino a quando si modifica (dopo l'approvazione sono quasi tutti bloccati).
  const shut = (l: FieldLock | undefined) => !!l && !(only && can(l));
  type Item = {
    id: string;
    lock?: FieldLock;
    need?: ClearNeed;
    wide?: boolean;
    label: string;
    control: ReactNode;
    inline?: boolean;
  };
  const all: Item[] = [
    {
      // L'unità richiedente si cambia qui, insieme agli altri dati: bloccata come loro dalla fase.
      id: "unit",
      lock: locks.unit,
      label: t("work.elementsections.requestingUnit"),
      control: (
        <EntitySelect
          kind="unit"
          className="field"
          aria-label={t("work.elementsections.requestingUnit")}
          disabled={shut(locks.unit)}
          value={f.unit}
          onChange={(v) => setF({ ...f, unit: v })}
          noneLabel="—"
          hints={d.requesting_unit_id && d.requesting_unit ? { [d.requesting_unit_id]: d.requesting_unit } : undefined}
        />
      ),
    },
    {
      id: "driver",
      lock: locks.driver,
      label: t("work.elementsections.driver"),
      control: (
        <Select className="field" value={f.driver} disabled={shut(locks.driver)} onChange={set("driver")}>
          <option value="">—</option>
          {DRIVERS.map((k) => (
            <option key={k} value={k}>
              {driverName(k)}
            </option>
          ))}
        </Select>
      ),
    },
    {
      id: "deadline",
      lock: locks.regulatory_deadline,
      label: t("requestData.deadline"),
      control: (
        <input
          className="field"
          type="date"
          value={f.deadline}
          disabled={shut(locks.regulatory_deadline)}
          onChange={set("deadline")}
        />
      ),
    },
    {
      id: "desired",
      lock: locks.desired_date,
      label: t("work.elementsections.desiredDate"),
      control: (
        <input
          className="field"
          type="date"
          value={f.desired}
          disabled={shut(locks.desired_date)}
          onChange={set("desired")}
        />
      ),
    },
    // Stima di massima nel tempo: da quale a quale trimestre. Scelto l'inizio, la fine non resta prima.
    {
      id: "from",
      lock: locks.period,
      label: t("requestData.periodFrom"),
      control: (
        <Select
          className="field"
          value={f.from}
          disabled={shut(locks.period) || !!d.period_from_plan}
          onChange={(e) =>
            setF({
              ...f,
              from: e.target.value,
              to: !e.target.value ? "" : !f.to || f.to < e.target.value ? e.target.value : f.to,
            })
          }
        >
          <option value="">—</option>
          {quarters.map((q) => (
            <option key={q} value={q}>
              {quarterLabel(q, t)}
            </option>
          ))}
        </Select>
      ),
    },
    {
      id: "to",
      lock: locks.period,
      label: t("requestData.periodTo"),
      control: (
        <Select
          className="field"
          value={f.to}
          disabled={shut(locks.period) || !!d.period_from_plan}
          onChange={(e) =>
            setF({
              ...f,
              to: e.target.value,
              from: !e.target.value ? "" : !f.from || f.from > e.target.value ? e.target.value : f.from,
            })
          }
        >
          <option value="">—</option>
          {quarters.map((q) => (
            <option key={q} value={q}>
              {quarterLabel(q, t)}
            </option>
          ))}
        </Select>
      ),
    },
    {
      id: "mandatory",
      lock: locks.mandatory,
      wide: true,
      inline: true,
      label: t("requestData.mandatoryLong"),
      control: (
        <input
          type="checkbox"
          checked={f.mandatory}
          disabled={shut(locks.mandatory)}
          onChange={(e) => setF({ ...f, mandatory: e.target.checked })}
        />
      ),
    },
    {
      id: "low",
      lock: locks.estimate_min,
      need: needed.estimate_min,
      label: t("work.elementsections.minK"),
      control: (
        <input
          className="field tabular"
          inputMode="decimal"
          value={f.low}
          disabled={shut(locks.estimate_min)}
          onChange={set("low")}
        />
      ),
    },
    {
      id: "high",
      lock: locks.estimate_max,
      need: needed.estimate_max,
      label: t("work.elementsections.maxK"),
      control: (
        <input
          className="field tabular"
          inputMode="decimal"
          value={f.high}
          disabled={shut(locks.estimate_max)}
          onChange={set("high")}
        />
      ),
    },
    {
      id: "days",
      lock: locks.person_days,
      need: needed.person_days,
      label: t("work.elementsections.personDaysLabel"),
      control: (
        <input
          className="field tabular"
          inputMode="decimal"
          value={f.days}
          disabled={shut(locks.person_days)}
          onChange={set("days")}
        />
      ),
    },
  ];
  // Correggendo un dato solo si vede quello (la stima ha più valori); altrimenti i liberi e, sotto, i bloccati.
  const PARTS: Record<string, string[]> = { period: ["from", "to"], estimate: ["low", "high"] };
  const items = only ? all.filter((x) => (PARTS[only] ?? [only]).includes(x.id)) : all;
  const free = items.filter((x) => !x.lock || (only && can(x.lock)));
  const locked = items.filter((x) => !free.includes(x));
  // Minimo, massimo e giorni sono la stima dei costi: nel modulo stanno insieme, sotto il loro titolo.
  const STIMA = ["low", "high", "days"];
  // Dal trimestre e al trimestre sono la stima nel tempo: insieme anche loro, col loro titolo.
  const PERIODO = ["from", "to"];
  const fields = (list: Item[]) => (
    <>
      {list.filter((x) => !STIMA.includes(x.id) && !PERIODO.includes(x.id)).map(field)}
      {list.some((x) => PERIODO.includes(x.id)) && (
        <fieldset
          className="m-0 grid grid-cols-1 gap-3 border-0 border-t border-hair p-0 pt-3 sm:col-span-3 sm:grid-cols-3"
          data-testid="stima-nel-tempo"
        >
          <legend className="label float-left mb-1 w-full sm:col-span-3">{t("requestData.periodTitle")}</legend>
          {list.filter((x) => PERIODO.includes(x.id)).map(field)}
          {d.period_from_plan && (
            <p className="m-0 text-[12.5px] text-muted sm:col-span-3">{t("requestData.periodFromPlan")}</p>
          )}
        </fieldset>
      )}
      {list.some((x) => STIMA.includes(x.id)) && (
        <fieldset
          className="m-0 grid grid-cols-1 gap-3 border-0 border-t border-hair p-0 pt-3 sm:col-span-3 sm:grid-cols-3"
          data-testid="stima-dei-costi"
        >
          <legend className="label float-left mb-1 w-full sm:col-span-3">{t("summary.req.estimate")}</legend>
          {list.filter((x) => STIMA.includes(x.id)).map(field)}
        </fieldset>
      )}
    </>
  );
  const field = (x: Item) =>
    x.inline ? (
      <div key={x.id} className={`flex flex-col gap-1 ${x.wide ? "sm:col-span-3" : ""}`}>
        <label className="flex items-center gap-2">
          {x.control}
          <span>{x.label}</span>
          {shut(x.lock) && <Lucchetto className="text-muted" />}
        </label>
        {x.lock && shut(x.lock) && (
          <span className="text-[12px] text-muted">{t("requestData.lockedUntil", { until: x.lock.until })}</span>
        )}
      </div>
    ) : (
      <div key={x.id} className={`flex flex-col gap-1 ${x.wide ? "sm:col-span-3" : ""}`}>
        <label className="flex flex-col gap-1">
          <span className="label inline-flex items-center gap-1">
            {shut(x.lock) && <Lucchetto />}
            {x.label}
          </span>
          {x.control}
        </label>
        {x.lock && shut(x.lock) && (
          <span className="text-[12px] text-muted">{t("requestData.lockedUntil", { until: x.lock.until })}</span>
        )}
        {!shut(x.lock) && x.need && <NeedNote need={x.need} elementKey={refKey} compact />}
      </div>
    );
  return (
    <section ref={ref} className="flex flex-col gap-2" data-rimedio="estimate">
      <SectionTitle aside={<EditLink on={canEdit && !editing} onClick={() => open()} />}>
        {t("work.elementsections.demandData")}
      </SectionTitle>
      {detail.element.type === "business_request" && (
        <ProposalBlocksElement elementKey={refKey} typeKey={detail.element.type} typeName={detail.element.type_name} />
      )}
      {saved2 && !editing && (
        <p role="status" className="m-0 border-l-2 border-ok pl-3 text-[13px]" data-testid="dati-salvati">
          {t("summary.vista.salvato")}
        </p>
      )}
      {/* Mentre si modifica, l'elenco in sola lettura sparisce: i valori sono già nel modulo. */}
      {!show && (
        <DataRows
          rows={rows}
          elementKey={refKey}
          can={can}
          onCorrect={(one) => {
            save.reset();
            open(one);
          }}
        />
      )}
      {canEdit && !show && notes.map((n) => <LockNote key={n.lock.key} {...n} elementKey={refKey} compact />)}
      {show && (
        <form
          className="grid grid-cols-1 gap-3 sm:grid-cols-3"
          aria-label={t("requestData.edit")}
          onSubmit={(e) => {
            e.preventDefault();
            save.mutate();
          }}
        >
          {fields(free)}
          {only && (
            <p className="m-0 border-l-[3px] border-flag pl-3 text-[12.5px] sm:col-span-3">{t("correction.hint")}</p>
          )}
          {!only && free.length > 0 && (
            <p className="m-0 text-[12.5px] text-muted sm:col-span-3">{t("requestData.clearHint")}</p>
          )}
          {over > 0 && (
            <p
              role="alert"
              className="m-0 border-l-[3px] border-flag pl-3 text-[13px] font-semibold sm:col-span-3"
              data-testid="stima-oltre-approvato"
            >
              {t("requestData.over", { amount: euro(over), approved: euro(approved ?? 0) })}
            </p>
          )}
          {!only && (
            <label className="flex flex-col gap-1 sm:col-span-3">
              <span className="label">{needReason ? t("requestData.reasonRequired") : t("requestData.reason")}</span>
              <textarea className="field min-h-16" required={needReason} value={f.reason} onChange={set("reason")} />
            </label>
          )}
          <div className="flex gap-2 sm:col-span-3">
            <button className="btn btn-primary" disabled={save.isPending}>
              {t("work.elementsections.save")}
            </button>
            <button type="button" className="btn" onClick={() => setEditing(false)}>
              {t("work.elementsections.cancel")}
            </button>
          </div>
          <div className="sm:col-span-3">
            <BlockError error={save.error} elementKey={refKey} />
          </div>
          {locked.length > 0 && (
            <fieldset
              className="m-0 grid grid-cols-1 gap-3 border-0 border-t border-hair p-0 pt-3 sm:col-span-3 sm:grid-cols-3"
              data-testid="dati-bloccati"
            >
              <legend className="label float-left mb-1 flex w-full items-center gap-1.5 text-muted sm:col-span-3">
                <Lucchetto />
                {t("requestData.lockedTitle", { phase: locked[0].lock!.phase })}
              </legend>
              {fields(locked)}
              {canEdit && (
                <div className="flex flex-col gap-1 sm:col-span-3">
                  {notes.map((n) => (
                    <LockNote key={n.lock.key} {...n} elementKey={refKey} compact />
                  ))}
                </div>
              )}
            </fieldset>
          )}
        </form>
      )}
    </section>
  );
}

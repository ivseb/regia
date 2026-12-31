import { useState } from "react";
import { useMutation, useQuery } from "@tanstack/react-query";
import { budgetApi, type AllocationNode, type AreasResult, type BudgetPeriod, type OrgUnitNode } from "../../api";
import type { PeriodFunds } from "../../api/fundsApi";
import { MoneyInput } from "../../components/MoneyInput";
import { ErrorNote, SectionTitle, useExitWarning } from "../../components/ui";
import { useT } from "../../i18n/react";
import { amountText, parseAmount } from "../../lib/money";
import { AreaTable } from "./AreaTable";
import {
  areaChanges,
  areaRows,
  areaSums,
  bigCuts,
  fundAmounts,
  readPasted,
  savedTexts,
  type AreaRow,
  type AreaTexts,
} from "./areas-model";
import { Field, mny } from "./budget-ui";
import { Funds } from "./Funds";
import { ReleasePeriods } from "./ReleasePeriods";
import { useDecider } from "./TransferRules";

export type AreasSaved = AreasResult & { assigned: boolean };

/**
 * Finanza divide il budget tra le aree e, se ce ne sono, i fondi per i progetti. Prima dell'assegnazione è una bozza che nessun altro vede; ad anno iniziato le
 * stesse righe correggono gli importi.
 */
export function DivideYear({
  period,
  previous,
  units,
  nodes,
  funds,
  cur,
  oneYear,
  onSaved,
  onCancel,
}: {
  period: BudgetPeriod;
  previous?: BudgetPeriod;
  units: OrgUnitNode[];
  nodes: AllocationNode[];
  funds: PeriodFunds;
  cur: string;
  /** Il periodo è l'intero esercizio (altrimenti un trimestre, un mese…). */
  oneYear: boolean;
  onSaved: (r: AreasSaved) => void;
  onCancel?: () => void;
}) {
  const t = useT();
  const draft = period.status === "planning";
  const root = nodes.find((n) => n.kind === "root");
  const rows = areaRows(units, nodes);
  const start = savedTexts(rows);
  const [envelope, setEnvelope] = useState(root?.allocated_cents ? amountText(root.allocated_cents) : "");
  const [changed, setChanged] = useState<AreaTexts>({});
  const [split, setSplit] = useState(rows.some((r) => r.nature));
  const [picked, setPicked] = useState<Record<string, string>>({});
  const fundTexts = Object.fromEntries(
    funds.funds.map((f) => [f.id, f.amount_cents ? amountText(f.amount_cents) : ""]),
  );
  const texts: AreaTexts = { ...start, ...fundTexts, ...changed };
  const natures = Object.fromEntries(rows.map((r) => [r.unit, split ? (picked[r.unit] ?? r.nature) : ""]));
  const sums = areaSums(rows, texts);
  const inFunds = fundAmounts(funds.funds, texts);
  const changes = [...areaChanges(rows, sums, natures), ...inFunds.changes];
  const total = parseAmount(envelope);
  const envelopeChanged = (total ?? 0) !== (root?.allocated_cents ?? 0);
  const free = useExitWarning(changes.length > 0 || envelopeChanged);
  const left = (total ?? 0) - sums.total - inFunds.total;
  const areaOver = [...sums.left.values()].some((v) => v < 0);
  const wrong = sums.unreadable.length > 0 || inFunds.unreadable || total == null || left < 0 || areaOver;
  const settings = useQuery({ queryKey: ["budget", "settings"], queryFn: budgetApi.settings, enabled: !draft });
  const threshold = settings.data?.transfer_threshold_cents;
  const decider = useDecider();
  const cuts = draft
    ? []
    : bigCuts(
        [...rows, ...funds.funds.map((f) => ({ unit: f.id, name: f.name, saved: f.amount_cents }))],
        (id) => sums.amount.get(id) ?? parseAmount(texts[id] ?? "") ?? 0,
        threshold,
      );
  const save = useMutation({
    mutationFn: (assign: boolean) =>
      budgetApi.saveAreas(period.id, { envelope_cents: total ?? 0, areas: changes, assign, redivide: cuts.length > 0 }),
    onSuccess: (r, assign) => {
      free();
      setChanged({});
      setPicked({});
      onSaved({ ...r, assigned: assign });
    },
  });
  return (
    <form
      className="flex max-w-4xl flex-col gap-4"
      aria-label={t("budgetAreas.titleNone")}
      data-testid="dividi-anno"
      onSubmit={(e) => {
        e.preventDefault();
        save.mutate(draft);
      }}
    >
      <p className="m-0 max-w-[75ch] text-muted">{t(draft ? "budgetAreas.help.draft" : "budgetAreas.help.change")}</p>
      <div className="flex flex-wrap items-end gap-x-6 gap-y-3">
        <Field label={t(oneYear ? "budgetAreas.envelopeYear" : "budgetAreas.envelopePeriod")}>
          <MoneyInput className="w-44 text-[17px] font-bold" value={envelope} onValue={setEnvelope} />
        </Field>
        <label className="flex min-h-9 items-center gap-2 text-[13px]">
          <input type="checkbox" checked={split} onChange={(e) => setSplit(e.target.checked)} />
          {t("budgetAreas.split")}
        </label>
      </div>
      <div className="flex flex-col gap-2">
        <SectionTitle>{t("budgetFunds.units")}</SectionTitle>
        <p className="m-0 max-w-[75ch] text-muted">{t("budgetFunds.units.help")}</p>
      </div>
      <Fill rows={rows} funds={funds.funds} previous={previous} onFill={(x) => setChanged((c) => ({ ...c, ...x }))} />
      <AreaTable
        rows={rows}
        texts={texts}
        onTexts={(x) => setChanged((c) => ({ ...c, ...x }))}
        sums={sums}
        natures={split ? natures : null}
        onNature={(unit, nature) => setPicked((p) => ({ ...p, [unit]: nature }))}
        cur={cur}
        firstColumn={t("budgetAreas.col.area")}
      />
      <p className="m-0 flex justify-between gap-4 font-semibold" data-testid="totale-reparti">
        <span>{t("budgetFunds.units.total")}</span>
        <span className="tabular">{mny(sums.total, cur)}</span>
      </p>
      <Funds data={funds} cur={cur} texts={texts} onTexts={(x) => setChanged((c) => ({ ...c, ...x }))} />
      <ReleasePeriods plan={funds.release} canManage={funds.can_manage} />
      <div className="flex flex-wrap items-center justify-between gap-x-6 gap-y-3 border-t-2 border-rule pt-3">
        <p className="m-0" aria-live="polite" data-testid="non-assegnati">
          {total == null && envelope.trim() === "" ? (
            t("budgetAreas.foot.noEnvelope")
          ) : total == null ? null : areaOver ? (
            <span className="font-semibold text-danger">{t("budgetAreas.foot.areaOver")}</span>
          ) : (
            <>
              <strong className={`text-[20px] tabular ${left < 0 ? "text-danger" : ""}`}>
                {mny(Math.abs(left), cur)}
              </strong>{" "}
              {t(left < 0 ? "budgetAreas.foot.over" : left ? "budgetAreas.foot.left" : "budgetAreas.foot.none")}
            </>
          )}
        </p>
        <span className="flex flex-wrap gap-2">
          {onCancel && (
            <button type="button" className="btn" onClick={onCancel}>
              {t("common.cancel")}
            </button>
          )}
          {draft && (
            <button
              type="button"
              className="btn"
              disabled={wrong || save.isPending || (!changes.length && !envelopeChanged)}
              onClick={() => save.mutate(false)}
            >
              {t("budgetAreas.save")}
            </button>
          )}
          <button
            className="btn btn-primary"
            disabled={
              wrong ||
              save.isPending ||
              (!draft && !changes.length && !envelopeChanged) ||
              (cuts.length > 0 && !funds.unused)
            }
          >
            {t(
              draft
                ? "budgetAreas.assign"
                : cuts.length && funds.unused
                  ? "budgetAreas.redo.save"
                  : "budgetAreas.saveChange",
            )}
          </button>
        </span>
      </div>
      {cuts.length > 0 && !wrong && (
        <p role="status" className={`m-0 max-w-[75ch] ${funds.unused ? "" : "text-danger"}`} data-testid="tagli-grandi">
          {t(funds.unused ? "budgetAreas.redo.free" : "budgetAreas.redo.used", {
            threshold: mny(threshold, cur),
            who: decider,
            year: funds.release.year,
            names: cuts.join(", "),
          })}
        </p>
      )}
      <ErrorNote error={save.error} />
    </form>
  );
}

/** Due modi per non riscrivere tutto: incollare due colonne da un foglio e ripartire dagli importi del periodo prima. */
function Fill({
  rows,
  funds,
  previous,
  onFill,
}: {
  rows: AreaRow[];
  funds: PeriodFunds["funds"];
  previous?: BudgetPeriod;
  onFill: (texts: AreaTexts) => void;
}) {
  const t = useT();
  const [pasting, setPasting] = useState(false);
  const [text, setText] = useState("");
  const [note, setNote] = useState("");
  const before = useQuery({
    queryKey: ["budget", "tree", previous?.id ?? ""],
    queryFn: () => budgetApi.tree(previous!.id),
    enabled: !!previous,
  });
  const used = (before.data?.items ?? []).filter((n) => n.org_unit_id && !n.archived && n.allocated_cents > 0);
  return (
    <div className="flex flex-col gap-2">
      <div className="flex flex-wrap items-center gap-2">
        <button type="button" className="btn" aria-expanded={pasting} onClick={() => setPasting(!pasting)}>
          {t("budgetAreas.paste")}
        </button>
        {previous && used.length > 0 && (
          <button
            type="button"
            className="btn"
            onClick={() => {
              const inTable = new Set(rows.map((r) => r.unit));
              onFill(
                Object.fromEntries(
                  used
                    .filter((n) => inTable.has(n.org_unit_id!))
                    .map((n) => [n.org_unit_id!, amountText(n.allocated_cents)]),
                ),
              );
              setNote(t("budgetAreas.startFrom.done", { year: previous.name }));
            }}
          >
            {t("budgetAreas.startFrom", { year: previous.name })}
          </button>
        )}
        <span role="status" className="text-[13px]">
          {note}
        </span>
      </div>
      {pasting && (
        <div className="flex max-w-2xl flex-col gap-2 border-l-2 border-accent bg-side/50 px-4 py-3">
          <p className="m-0 text-[13px]">{t("budgetAreas.paste.help")}</p>
          <textarea
            className="field w-full font-mono"
            rows={5}
            aria-label={t("budgetAreas.paste.rows")}
            value={text}
            onChange={(e) => setText(e.target.value)}
          />
          <button
            type="button"
            className="btn btn-primary self-start"
            disabled={!text.trim()}
            onClick={() => {
              const { found, unknown } = readPasted(text, [
                ...rows,
                ...funds.map((f) => ({ unit: f.id, name: f.name })),
              ]);
              onFill(found);
              setNote(
                [
                  t("budgetAreas.paste.done", { count: Object.keys(found).length }),
                  unknown.length ? t("budgetAreas.paste.unknown", { names: unknown.join(", ") }) : "",
                ].join(" "),
              );
              if (!unknown.length) setPasting(false);
            }}
          >
            {t("budgetAreas.paste.go")}
          </button>
        </div>
      )}
    </div>
  );
}

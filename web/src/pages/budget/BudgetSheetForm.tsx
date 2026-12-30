import { useEffect, useRef, useState } from "react";
import { budgetSheetApi, type RequestSheet, type SheetArea, type SheetInput } from "../../api/budgetSheetApi";
import { ConfirmButton } from "../../components/adminUi";
import { takeRemedy } from "../../components/Remedy";
import { OptionSelect } from "../../components/select";
import { ErrorNote, useExitWarning, useSingleSubmission } from "../../components/ui";
import { Trans } from "../../i18n/Trans";
import { useT } from "../../i18n/react";
import { moneyExact, parseAmount } from "../../lib/money";
import { AreaMoney } from "./AreaMoney";
import { BudgetLinesForm } from "./BudgetLinesForm";
import { Field } from "./budget-ui";
import { NoAreaNote } from "./SheetNotes";
import { WaitingNote } from "./WaitingNote";
import { areaView, linesTotal, startLines, type AreaView } from "./sheet-model";

type Action = SheetInput["action"];

/** Il modulo: quanto costa, da dove vengono i soldi, e il passo che ha senso adesso. */
export function BudgetSheetForm({
  refKey,
  sheet,
  unit,
  project,
  onDone,
  onCancel,
}: {
  refKey: string;
  sheet: RequestSheet;
  unit?: string | null;
  project?: boolean;
  onDone: (next?: RequestSheet) => void;
  onCancel?: () => void;
}) {
  const t = useT();
  const cur = sheet.currency;
  const [lines, setLinesState] = useState(() => startLines(sheet));
  const [areaId, setAreaId] = useState(sheet.area_id);
  const [dirty, setDirty] = useState(false);
  const free = useExitWarning(dirty);
  const form = useRef<HTMLFormElement>(null);
  // Chi arriva da «Prepara il budget» trova il modulo in vista anche se la pagina si è disegnata dopo.
  useEffect(() => {
    if (takeRemedy("budget")) form.current?.scrollIntoView({ block: "center" });
  }, []);
  const area = sheet.areas.find((a) => a.id === areaId);
  const total = linesTotal(lines);
  const view = area && areaView(area, lines);
  const draft = sheet.budget?.status === "draft" ? sheet.budget : null;

  const save = useSingleSubmission({
    mutationFn: (action: Action) =>
      budgetSheetApi.save(refKey, {
        fiscal_year_id: sheet.fiscal_year_id,
        allocation_id: areaId || null,
        lines: lines.map((l) => ({
          id: l.id,
          cost_category_id: l.category,
          amount_cents: parseAmount(l.amount) ?? 0,
          note: l.note.trim() || undefined,
        })),
        action,
      }),
    onSuccess: (next) => {
      free();
      setDirty(false);
      // Le voci salvate hanno un loro id: ripartire da quelle evita di perdere mese e centro di costo al secondo giro.
      setLinesState(startLines(next));
      setAreaId(next.area_id);
      onDone(next);
    },
  });
  const remove = useSingleSubmission({
    mutationFn: () => budgetSheetApi.remove(refKey, sheet.fiscal_year_id),
    onSuccess: () => {
      free();
      setDirty(false);
      setLinesState(startLines({ ...sheet, budget: null }));
      onDone();
    },
  });
  const changed = () => {
    setDirty(true);
    save.reset();
  };
  return (
    <form
      ref={form}
      className="flex flex-col gap-4"
      aria-label={t("requestBudget.budgetOf", { year: sheet.fiscal_year })}
      data-rimedio="budget"
      onSubmit={(e) => e.preventDefault()}
    >
      {draft?.decision_note && (
        <p className="m-0 border-l-2 border-flag pl-3 text-[13.5px]">
          {t("requestBudget.sentBack", { note: draft.decision_note })}
        </p>
      )}
      {sheet.approved_cents != null && (
        <p className="m-0 text-[13.5px]">
          {t("requestBudget.reviseHelp", { amount: moneyExact(sheet.approved_cents, cur) })}
        </p>
      )}
      <BudgetLinesForm
        lines={lines}
        categories={sheet.categories}
        cur={cur}
        onLines={(next) => {
          setLinesState(next);
          changed();
        }}
      />
      <AreaChoice
        sheet={sheet}
        area={area}
        unit={unit}
        project={project}
        onArea={(id) => {
          setAreaId(id);
          changed();
        }}
      />
      {area && view && <AreaMoney area={area} view={view} cur={cur} project={project} />}
      {area && view && total.ready && <Verdict area={area} view={view} cur={cur} />}
      {sheet.waiting && <WaitingNote waiting={sheet.waiting} />}
      <div className="flex flex-wrap items-center gap-2">
        <MainAction
          waiting={!!sheet.waiting}
          area={area}
          view={total.ready ? view : undefined}
          cur={cur}
          disabled={!total.ready || save.isPending}
          onGo={save.mutate}
        />
        <button
          type="button"
          className="btn"
          disabled={!total.ready || save.isPending}
          onClick={() => save.mutate("save")}
        >
          {t(total.ready && view && view.toAsk > 0 ? "requestBudget.saveLater" : "requestBudget.save")}
        </button>
        {onCancel && (
          <button type="button" className="btn" onClick={onCancel}>
            {t("common.cancel")}
          </button>
        )}
        {draft && (
          <span className="ml-auto">
            <ConfirmButton
              label={t("requestBudget.delete")}
              confirm={t("requestBudget.deleteConfirm")}
              pending={remove.isPending}
              onConfirm={() => remove.mutate()}
            />
          </span>
        )}
      </div>
      <p className="m-0 min-h-5 text-[13px] font-semibold text-ok" aria-live="polite">
        {save.isSuccess && save.variables === "save" ? t("requestBudget.saved") : ""}
      </p>
      <ErrorNote error={save.error ?? remove.error} />
    </form>
  );
}

/** «Dal budget di …», con il perché; si cambia solo se c'è un'altra area da scegliere. */
function AreaChoice({
  sheet,
  area,
  unit,
  project,
  onArea,
}: {
  sheet: RequestSheet;
  area: SheetArea | undefined;
  unit?: string | null;
  project?: boolean;
  onArea: (id: string) => void;
}) {
  const t = useT();
  const [picking, setPicking] = useState(false);
  const periods = new Set(sheet.areas.map((a) => a.period_id)).size > 1;
  const name = (a: SheetArea) => (periods ? `${a.name} · ${a.period}` : a.name);
  const others = sheet.areas.some((a) => a.id !== area?.id);
  const why = !area?.proposed || !unit ? "fromChosen" : area.name === unit ? "fromUnit" : "fromAbove";
  return (
    <div className="flex flex-col gap-2">
      <h4 className="m-0 text-[14px] font-bold">{t("requestBudget.from")}</h4>
      {area && (
        <p className="m-0 text-[13.5px]">
          <Trans
            k={`requestBudget.${why}`}
            params={{ unit: unit ?? "" }}
            slots={{ area: <strong>{name(area)}</strong> }}
          />{" "}
          {others && !picking && (
            <button type="button" className="text-accent underline" onClick={() => setPicking(true)}>
              {t("requestBudget.change")}
            </button>
          )}
        </p>
      )}
      {!area && <NoAreaNote sheet={sheet} project={project} />}
      {others && (picking || !area) && (
        <Field label={t("requestBudget.area")} className="max-w-sm">
          <OptionSelect
            value={area?.id ?? ""}
            noneLabel={area ? undefined : t("requestBudget.chooseArea")}
            onChange={(id) => {
              if (!id) return;
              setPicking(false);
              onArea(id);
            }}
            options={sheet.areas.map((a) => ({ value: a.id, label: name(a) }))}
          />
        </Field>
      )}
    </div>
  );
}

/** Se i soldi ci sono, quanti ne mancano e quanti ne sono già stati chiesti. */
function Verdict({ area, view, cur }: { area: SheetArea; view: AreaView; cur: string }) {
  const t = useT();
  const eur = (v: number) => moneyExact(v, cur);
  if (view.left >= 0)
    return (
      <p className={`m-0 text-[13.5px] font-semibold ${view.crowded ? "text-flag" : "text-ok"}`} aria-live="polite">
        {view.crowded ? t("requestBudget.crowded", { amount: eur(area.pending_cents) }) : t("requestBudget.enough")}
      </p>
    );
  return (
    <div className="flex flex-col gap-1 text-[13.5px]" aria-live="polite">
      <p className="m-0">
        <strong>{t("requestBudget.short", { amount: eur(-view.left) })}</strong> {t("requestBudget.shortHelp")}
      </p>
      {area.asked_cents > 0 && (
        <p className="m-0">
          {area.ask_who
            ? t("requestBudget.asked", { amount: eur(area.asked_cents), who: area.ask_who })
            : t("requestBudget.askedFinance", { amount: eur(area.asked_cents) })}
        </p>
      )}
    </div>
  );
}

/** Il pulsante principale: mandare in approvazione, oppure chiedere ciò che manca all'area. */
function MainAction({
  waiting,
  area,
  view,
  cur,
  disabled,
  onGo,
}: {
  waiting: boolean;
  area: SheetArea | undefined;
  view: AreaView | undefined;
  cur: string;
  disabled: boolean;
  onGo: (action: Action) => void;
}) {
  const t = useT();
  if (!area || !view || view.left >= 0)
    return waiting ? null : (
      <button type="button" className="btn btn-primary" disabled={disabled} onClick={() => onGo("send")}>
        {t("requestBudget.send")}
      </button>
    );
  if (view.toAsk === 0) return null;
  const amount = moneyExact(view.toAsk, cur);
  return (
    <button type="button" className="btn btn-primary" disabled={disabled} onClick={() => onGo("ask")}>
      {area.ask_who ? t("requestBudget.ask", { amount, who: area.ask_who }) : t("requestBudget.askFinance", { amount })}
    </button>
  );
}

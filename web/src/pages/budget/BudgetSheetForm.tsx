import { useEffect, useRef, useState } from "react";
import type { BudgetWaiting } from "../../api";
import { budgetSheetApi, type RequestSheet, type SheetArea, type SheetInput } from "../../api/budgetSheetApi";
import { ConfirmButton } from "../../components/adminUi";
import { takeRemedy } from "../../components/Remedy";
import { ErrorNote, useExitWarning, useSingleSubmission } from "../../components/ui";
import { useT } from "../../i18n/react";
import { moneyExact, parseAmount } from "../../lib/money";
import { AreaMoney } from "./AreaMoney";
import { BudgetLinesForm } from "./BudgetLinesForm";
import { DecidedNote } from "./DecidedNote";
import { Payer } from "./Payer";
import { WaitingNote } from "./WaitingNote";
import { areaView, laterAmounts, linesTotal, proposedPayer, startLines, wonFund, type AreaView } from "./sheet-model";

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
  // Chi paga si propone da quanto costa, finché qualcuno non lo sceglie o non lo salva.
  const [picked, setPicked] = useState(sheet.budget?.allocation_id ?? "");
  const [dirty, setDirty] = useState(false);
  const free = useExitWarning(dirty);
  const form = useRef<HTMLFormElement>(null);
  // Chi arriva da «Prepara il budget» trova il modulo in vista anche se la pagina si è disegnata dopo.
  useEffect(() => {
    if (takeRemedy("budget")) form.current?.scrollIntoView({ block: "center" });
  }, []);
  const total = linesTotal(lines);
  const proposed = proposedPayer(sheet.areas, total.all || sheet.estimate_cents);
  const won = wonFund(sheet);
  const area = sheet.areas.find((a) => a.id === (picked || won?.id || proposed?.id));
  const view = area && areaView(area, lines);
  // La gara per un fondo ferma solo chi vuole i soldi di quel fondo.
  const waiting =
    sheet.waiting && (!sheet.waiting.fund_id || sheet.waiting.fund_id === area?.fund_id) ? sheet.waiting : null;
  const draft = sheet.budget?.status === "draft" ? sheet.budget : null;

  const save = useSingleSubmission({
    mutationFn: (action: Action) =>
      budgetSheetApi.save(refKey, {
        fiscal_year_id: sheet.fiscal_year_id,
        allocation_id: area?.id ?? null,
        lines: lines.map((l) => ({
          id: l.id,
          cost_category_id: l.category,
          amount_cents: parseAmount(l.amount) ?? 0,
          note: l.note.trim() || undefined,
          later: laterAmounts(l),
        })),
        action,
      }),
    onSuccess: (next) => {
      free();
      setDirty(false);
      // Le voci salvate hanno un loro id: ripartire da quelle evita di perdere mese e centro di costo al secondo giro.
      setLinesState(startLines(next));
      setPicked(next.budget?.allocation_id ?? "");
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
          {t(draft.last_outcome === "withdrawn" ? "requestBudget.withdrawn" : "requestBudget.sentBack", {
            note: draft.decision_note,
          })}
        </p>
      )}
      {sheet.approved_cents != null && (
        <p className="m-0 text-[13.5px]">
          {t("requestBudget.reviseHelp", { amount: moneyExact(sheet.approved_cents, cur) })}
        </p>
      )}
      {sheet.decided && <DecidedNote decided={sheet.decided} cents={total.all} cur={cur} writing />}
      <BudgetLinesForm
        lines={lines}
        categories={sheet.categories}
        cur={cur}
        year={sheet.fiscal_year}
        laterYears={sheet.later_years}
        onLines={(next) => {
          setLinesState(next);
          changed();
        }}
      />
      <Payer
        sheet={sheet}
        area={area}
        proposed={won ? undefined : proposed}
        unit={unit}
        project={project}
        onArea={(id) => {
          setPicked(id);
          changed();
        }}
      />
      {area && view && (
        <AreaMoney
          area={area}
          view={view}
          cur={cur}
          project={project}
          year={total.later.length ? sheet.fiscal_year : ""}
        />
      )}
      {area && view && total.ready && <Verdict area={area} view={view} cur={cur} waiting={waiting} />}
      {total.all > total.cents && (
        <p className="m-0 max-w-2xl text-[13.5px]" data-testid="anni-dopo">
          {t(total.later.length > 1 ? "requestBudget.laterMany" : "requestBudget.laterOne", {
            amount: moneyExact(total.all - total.cents, cur),
            year: sheet.later_years[0] ?? "",
          })}
        </p>
      )}
      {waiting && <WaitingNote waiting={waiting} fund={waiting.fund_id ? area?.name : undefined} />}
      <div className="flex flex-wrap items-center gap-2">
        <MainAction
          waiting={!!waiting}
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
          {t(total.ready && view && view.toAsk > 0 && !waiting ? "requestBudget.saveLater" : "requestBudget.save")}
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

/** Se i soldi ci sono, quanti ne mancano e quanti ne sono già stati chiesti. */
function Verdict({
  area,
  view,
  cur,
  waiting,
}: {
  area: SheetArea;
  view: AreaView;
  cur: string;
  waiting: BudgetWaiting | null;
}) {
  const t = useT();
  const eur = (v: number) => moneyExact(v, cur);
  const fund = area.kind === "fund";
  // In gara i soldi non sono di chi arriva prima: conta quanto chiedono tutti insieme.
  if (fund && waiting) {
    const crowded = waiting.others_cents > view.left;
    return (
      <p className={`m-0 text-[13.5px] font-semibold ${crowded ? "text-flag" : "text-ok"}`} aria-live="polite">
        {!crowded
          ? t("requestBudget.enoughFund")
          : waiting.others_cents
            ? t("requestBudget.raceCrowded", { amount: eur(waiting.others_cents) })
            : t("requestBudget.fundShort", { fund: area.name, amount: eur(-view.left) })}
      </p>
    );
  }
  if (view.left >= 0)
    return (
      <p className={`m-0 text-[13.5px] font-semibold ${view.crowded ? "text-flag" : "text-ok"}`} aria-live="polite">
        {view.crowded
          ? t("requestBudget.crowded", { amount: eur(area.pending_cents) })
          : t(fund ? "requestBudget.enoughFund" : "requestBudget.enough")}
      </p>
    );
  return (
    <div className="flex flex-col gap-1 text-[13.5px]" aria-live="polite">
      <p className="m-0">
        <strong>
          {fund
            ? t("requestBudget.fundShort", { fund: area.name, amount: eur(-view.left) })
            : t("requestBudget.short", { amount: eur(-view.left) })}
        </strong>{" "}
        {t("requestBudget.shortHelp")}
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
  if (view.toAsk === 0 || waiting) return null;
  const amount = moneyExact(view.toAsk, cur);
  return (
    <button type="button" className="btn btn-primary" disabled={disabled} onClick={() => onGo("ask")}>
      {area.ask_who ? t("requestBudget.ask", { amount, who: area.ask_who }) : t("requestBudget.askFinance", { amount })}
    </button>
  );
}

import { api, financeApi, type FinOverview } from "../../api";
import { useEffect, useRef } from "react";
import { useQuery } from "@tanstack/react-query";
import { useT } from "../../i18n/react";
import { ErrorNote, euroRange, useModuleDraft, useSingleSubmission } from "../../components/ui";
import { BudgetSource, NO_NODE } from "../budget/BudgetSource";
import { amountText } from "../../lib/money";
import { ElementPick } from "../budget/ElementPick";
import { Field, useInvalidate } from "./finance-parts";
import { type EditLine, fromEdit, sourceLines } from "./budget-lines";
import { LinesEditor } from "./BudgetLines";

type NewBudgetDraft = { open: boolean; element: string; lines: EditLine[]; allocId: string };

export function NewBudget({
  ov,
  fyID,
  richiesta,
  startOpen,
  onCreated,
}: {
  ov: FinOverview;
  fyID: string;
  richiesta?: string;
  startOpen?: boolean;
  onCreated: (id: string, error?: unknown) => void;
}) {
  const t = useT();
  // Il modulo aperto, l'elemento e le righe restano cambiando scheda; uscendo dalla pagina con
  // righe scritte si chiede conferma (useBozzaModulo).
  const bozza = useModuleDraft<NewBudgetDraft>(
    { open: false, element: richiesta ?? "", lines: [], allocId: "" },
    `nuovo-budget.${fyID}.${richiesta ?? ""}`,
    {
      modified: (d) =>
        d.open &&
        (d.lines.length > 1 ||
          d.lines.some((l) => l.amount.trim() !== "" || l.note.trim() !== "") ||
          d.element !== (richiesta ?? "") ||
          d.allocId !== ""),
    },
  );
  const { open, element, lines, allocId } = bozza.draft;
  const setOpen = (v: boolean) => (v ? bozza.patch({ open: true }) : bozza.discard());
  const setElement = (v: string) => bozza.patch({ element: v });
  const setLines = (v: EditLine[]) => bozza.patch({ lines: v });
  const setAllocId = (v: string) => bozza.patch({ allocId: v });
  const invalidate = useInvalidate();
  const pers = ov.categories.find((c) => c.code === "PERS")?.id ?? ov.categories[0]?.id ?? "";
  const start = () => {
    if (open) return;
    bozza.patch({
      open: true,
      lines: [{ cost_category_id: pers, funding_source_id: "", period: "", amount: "", note: "" }],
    });
  };
  useEffect(() => {
    if (startOpen) start();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [startOpen]);
  // La stima della richiesta: si mostra e diventa la prima riga (la stima massima), una volta per richiesta.
  const el = useQuery({
    queryKey: ["element", element],
    queryFn: () => api.element(element),
    enabled: open && !!element,
    retry: false,
  });
  const dm = el.data?.demand;
  const estimate = dm?.estimate_high_cents ?? dm?.estimate_low_cents ?? null;
  const prefilled = useRef("");
  useEffect(() => {
    if (!open || estimate == null || prefilled.current === element) return;
    prefilled.current = element;
    if (lines.length === 1 && lines[0].amount.trim() === "") setLines([{ ...lines[0], amount: amountText(estimate) }]);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [open, estimate, element]);
  // «Crea e invia»: la bozza nasce e va subito in approvazione, un passo invece di due.
  const create = useSingleSubmission({
    mutationFn: async (send: boolean) => {
      const b = await financeApi.createBudget({
        element,
        fiscal_year_id: fyID,
        kind: "requested",
        lines: lines.map(fromEdit),
        allocation_id: allocId === "" ? null : allocId === NO_NODE ? "" : allocId,
      });
      if (!send) return b;
      try {
        return await financeApi.submitBudget(b.id);
      } catch (e) {
        // La bozza c'è: si apre il dettaglio con l'errore dell'invio, senza crearne un'altra.
        invalidate();
        bozza.discard();
        onCreated(b.id, e);
        throw e;
      }
    },
    onSuccess: (b) => {
      invalidate();
      bozza.discard();
      onCreated(b.id);
    },
  });
  if (!open)
    return (
      <button className="btn self-start" onClick={start}>
        {t("budget.fin.newBudget")}
      </button>
    );
  const fy = ov.fiscal_years.find((f) => f.id === fyID);
  return (
    <form
      className="flex flex-col gap-3 border-t-2 border-rule pt-3"
      data-testid="nuovo-budget"
      onSubmit={(e) => {
        e.preventDefault();
        create.mutate(false);
      }}
    >
      <h3 className="label m-0">{t("budget.fin.newProposedBudget")}</h3>
      {richiesta && (
        <p className="m-0 text-[12.5px] text-muted">{t("selectors.budget.guida", { fy: fy?.name ?? "" })}</p>
      )}
      <Field label={t("selectors.budget.elemento")}>
        <ElementPick
          className="field max-w-md"
          required
          value={element}
          onChange={(v) => {
            setElement(v);
            setAllocId("");
          }}
          aria-label={t("selectors.budget.elemento")}
          data-testid="budget-elemento"
        />
      </Field>
      {dm && (
        <p className="m-0 flex flex-col gap-0.5 border-l-2 border-accent pl-3 text-[13px]" data-testid="budget-stima">
          {estimate != null ? (
            <>
              <span className="font-semibold">
                {t("budget.whoDecides.estimate", { range: euroRange(dm.estimate_low_cents, dm.estimate_high_cents) })}
              </span>
              <span className="text-[12.5px] text-muted">{t("budget.whoDecides.estimateUsed")}</span>
            </>
          ) : (
            <span className="text-muted">{t("budget.whoDecides.noEstimate")}</span>
          )}
        </p>
      )}
      <BudgetSource
        cur={ov.settings.base_currency}
        canWrite
        kind="requested"
        lines={sourceLines(lines)}
        element={element}
        fiscalYear={fyID}
        value={allocId}
        onChange={setAllocId}
      />
      <LinesEditor ov={ov} lines={lines} setLines={setLines} />
      <div className="flex flex-wrap gap-2">
        <button
          type="button"
          className="btn btn-primary"
          disabled={create.isPending || !element || lines.length === 0}
          onClick={() => create.mutate(true)}
        >
          {t("selectors.budget.createAndSend")}
        </button>
        <button className="btn" disabled={create.isPending || !element}>
          {t("budget.fin.createDraft")}
        </button>
        <button type="button" className="btn" onClick={() => setOpen(false)}>
          {t("budget.fin.annulla")}
        </button>
      </div>
      <ErrorNote error={create.error} />
    </form>
  );
}

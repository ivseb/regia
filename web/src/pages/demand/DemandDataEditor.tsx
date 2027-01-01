import type { ReactNode } from "react";
import type { DemandPatch } from "../../api/demandApi";
import { BlockError, Lucchetto } from "../../components/Blocks";
import { useDrivers } from "../../components/drivers";
import { euro } from "../../components/ui";
import { useT } from "../../i18n/react";
import { useLocalDay } from "../../lib/useLocalDay";
import { DemandDataFields } from "./DemandDataFields";
import {
  demandChanges,
  demandFields,
  estimateReview,
  fieldKey,
  type CanCorrect,
  type DemandDataView,
  type DemandDraft,
  type DemandForm,
} from "./demandDataModel";
import { quarterOptions } from "./quarters";

type Props = {
  demand: DemandDataView;
  elementKey: string;
  draft: DemandDraft;
  change: (patch: Partial<DemandForm>) => void;
  canCorrect: CanCorrect;
  notes: ReactNode;
  pending: boolean;
  error: unknown;
  save: (patch: DemandPatch) => void;
  cancel: () => void;
};

export function DemandDataEditor({
  demand,
  elementKey,
  draft,
  change,
  canCorrect,
  notes,
  pending,
  error,
  save,
  cancel,
}: Props) {
  const t = useT();
  const drivers = useDrivers();
  const today = useLocalDay();
  const quarters = quarterOptions(today, [demand.period_from, demand.period_to]);
  const { only } = draft;
  const { editable, locked } = demandFields(demand, only, canCorrect);
  const phase = locked.length ? demand.locks?.[fieldKey[locked[0]]]?.phase : undefined;
  const { approved, over, needReason } = estimateReview(demand, draft);
  const controls = { demand, elementKey, form: draft, change, drivers, quarters };
  return (
    <form
      className="grid grid-cols-1 gap-3 sm:grid-cols-3"
      aria-label={t("requestData.edit")}
      onSubmit={(e) => {
        e.preventDefault();
        save(demandChanges(demand, draft));
      }}
    >
      <DemandDataFields {...controls} fields={editable} locked={false} />
      {only && (
        <p className="m-0 border-l-[3px] border-flag pl-3 text-[12.5px] sm:col-span-3">{t("correction.hint")}</p>
      )}
      {!only && editable.length > 0 && (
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
      {/* Nella correzione di un dato bloccato il dialogo chiede il motivo e spiega gli effetti. */}
      {!only && (
        <label className="flex flex-col gap-1 sm:col-span-3">
          <span className="label">{needReason ? t("requestData.reasonRequired") : t("requestData.reason")}</span>
          <textarea
            className="field min-h-16"
            required={needReason}
            value={draft.reason}
            onChange={(e) => change({ reason: e.target.value })}
          />
        </label>
      )}
      <div className="flex gap-2 sm:col-span-3">
        <button className="btn btn-primary" disabled={pending}>
          {t("work.elementsections.save")}
        </button>
        <button type="button" className="btn" onClick={cancel}>
          {t("work.elementsections.cancel")}
        </button>
      </div>
      <div className="sm:col-span-3">
        <BlockError error={error} elementKey={elementKey} />
      </div>
      {phase !== undefined && (
        <fieldset
          className="m-0 grid grid-cols-1 gap-3 border-0 border-t border-hair p-0 pt-3 sm:col-span-3 sm:grid-cols-3"
          data-testid="dati-bloccati"
        >
          <legend className="label float-left mb-1 flex w-full items-center gap-1.5 text-muted sm:col-span-3">
            <Lucchetto />
            {t("requestData.lockedTitle", { phase })}
          </legend>
          <DemandDataFields {...controls} fields={locked} locked />
          {notes && <div className="flex flex-col gap-1 sm:col-span-3">{notes}</div>}
        </fieldset>
      )}
    </form>
  );
}

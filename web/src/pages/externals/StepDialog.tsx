// Le decisioni su un servizio esterno, ognuna con che cosa succede dopo.
import { useState, type FormEvent } from "react";
import { Dialog } from "../../components/work-ui";
import { EntitySelect, Select } from "../../components/select";
import { ErrorNote } from "../../components/ui";
import { useT } from "../../i18n/react";
import type { External, StepInput } from "../../api/externalsApi";
import { Labelled } from "../reach/parts";
import { useExternalActions, useExternals } from "./data";

export type Step = StepInput["step"];

export function StepDialog({
  x,
  step,
  onClose,
  onDone,
}: {
  x: External;
  step: Step;
  onClose: () => void;
  onDone?: (x: External) => void;
}) {
  const t = useT();
  const { step: run } = useExternalActions(x.id);
  const [note, setNote] = useState("");
  const [to, setTo] = useState(step === "ask" ? x.owner_id : "");
  const [into, setInto] = useState("");
  const others = (useExternals(undefined, step === "merge").data?.items ?? []).filter(
    (o) => o.id !== x.id && o.state !== "ours",
  );
  const ready = step === "ask" ? !!to : step === "merge" ? !!into : step === "accept" ? !!note.trim() : true;
  const submit = (e: FormEvent) => {
    e.preventDefault();
    run.mutate(
      { step, note: note.trim(), to, into },
      {
        onSuccess: (saved) => {
          onDone?.(saved);
          onClose();
        },
      },
    );
  };
  return (
    <Dialog title={t(`externals.step.${step}.title`, { name: x.name })} onClose={onClose}>
      <form className="flex flex-col gap-4" onSubmit={submit}>
        <p className="m-0 text-muted">{t(`externals.step.${step}.text`)}</p>
        {step === "ask" && (
          <Labelled label={t("externals.step.to")}>
            <EntitySelect kind="member" noneLabel={t("externals.edit.choose")} value={to} onChange={setTo} />
          </Labelled>
        )}
        {step === "merge" && (
          <Labelled label={t("externals.step.into")}>
            <Select className="field" value={into} onChange={(e) => setInto(e.target.value)}>
              <option value="">{t("externals.edit.choose")}</option>
              {others.map((o) => (
                <option key={o.id} value={o.id}>
                  {o.name}
                </option>
              ))}
            </Select>
          </Labelled>
        )}
        {step !== "merge" && (
          <label className="flex flex-col gap-1">
            <span className="label">{t(step === "accept" ? "externals.step.why" : "externals.step.note")}</span>
            <textarea
              className="field"
              rows={3}
              maxLength={2000}
              value={note}
              onChange={(e) => setNote(e.target.value)}
            />
          </label>
        )}
        <ErrorNote error={run.error} />
        <div className="flex flex-wrap gap-2">
          <button type="submit" className="btn btn-primary" disabled={!ready || run.isPending}>
            {t(`externals.step.${step}.do`)}
          </button>
          <button type="button" className="btn btn-quiet" onClick={onClose}>
            {t("externals.step.cancel")}
          </button>
        </div>
      </form>
    </Dialog>
  );
}

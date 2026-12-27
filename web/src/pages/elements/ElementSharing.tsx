// Unità responsabile e condivisioni di un elemento (internal/modules/assignments/shares.go): chi lavora
// sull'unità lo vede e lo modifica, le unità con cui è condiviso lo vedono o collaborano, e così ciò che
// contiene. Decide chi scrive per l'organizzazione o per l'unità responsabile; il server ricontrolla.
import { useState, type ComponentType, type ReactNode } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { assignmentsApi, type ShareLevel } from "../../api/assignmentsApi";
import { EntitySelect } from "../../components/select";
import { ErrorNote } from "../../components/ui";
import { useT } from "../../i18n/react";
import { ViewersAt } from "./ViewersAt";

type SectionProps = { title: string; open?: boolean; aside?: ReactNode; children: ReactNode };

export function ElementSharing({ refKey, Section }: { refKey: string; Section: ComponentType<SectionProps> }) {
  const t = useT();
  const key = ["sharing", refKey];
  const q = useQuery({ queryKey: key, queryFn: () => assignmentsApi.sharing(refKey) });
  const qc = useQueryClient();
  const done = () => qc.invalidateQueries({ queryKey: key });
  const remove = useMutation({ mutationFn: (unit: string) => assignmentsApi.unshare(refKey, unit), onSuccess: done });
  const [form, setForm] = useState<"" | "share" | "unit">("");
  const d = q.data;
  if (!d || (!d.unit_id && !d.shares.length && !d.inherited.length && !d.requesting && !d.can_manage)) return null;
  return (
    <Section
      title={t("assignments.sharing.title")}
      open={false}
      aside={<span className="font-mono text-[11.5px] text-muted tabular">{d.shares.length || ""}</span>}
    >
      <p className="m-0 text-[13px]">
        <span className="text-muted">{t("assignments.sharing.owner")}: </span>
        {d.unit_name || t("assignments.sharing.noOwner")}
        {d.can_manage && form !== "unit" && (
          <button type="button" className="ml-2 text-[12.5px] underline" onClick={() => setForm("unit")}>
            {t("assignments.sharing.changeOwner")}
          </button>
        )}
      </p>
      {form === "unit" && <UnitForm refKey={refKey} onDone={() => (setForm(""), done())} />}
      {d.shares.length > 0 && (
        <ul className="m-0 flex list-none flex-col gap-1.5 p-0 text-[13px]" aria-label={t("assignments.sharing.list")}>
          {d.shares.map((s) => (
            <li key={s.unit_id} className="flex flex-col">
              <span>
                {s.unit_name} · {t(`assignments.sharing.level.${s.level}`)}
                {d.can_manage && (
                  <button
                    type="button"
                    className="ml-2 text-[12.5px] underline"
                    disabled={remove.isPending}
                    onClick={() => remove.mutate(s.unit_id)}
                    aria-label={t("assignments.sharing.removeOf", { unit: s.unit_name })}
                  >
                    {t("assignments.sharing.remove")}
                  </button>
                )}
              </span>
              {s.reason && <span className="text-[12px] text-muted">{s.reason}</span>}
            </li>
          ))}
        </ul>
      )}
      {d.requesting && (
        <p className="m-0 text-[12.5px] text-muted">{t("assignments.sharing.requesting", { unit: d.requesting })}</p>
      )}
      {d.inherited.length > 0 && (
        <p className="m-0 text-[12.5px] text-muted">
          {t("assignments.sharing.inherited", { units: d.inherited.join(", ") })}
        </p>
      )}
      <ErrorNote error={remove.error} />
      {d.can_manage &&
        (form === "share" ? (
          <ShareForm refKey={refKey} onDone={() => (setForm(""), done())} />
        ) : (
          <button type="button" className="btn self-start px-2 py-0.5 text-[12.5px]" onClick={() => setForm("share")}>
            {t("assignments.sharing.add")}
          </button>
        ))}
      <ViewersAt refKey={refKey} />
    </Section>
  );
}

function ShareForm({ refKey, onDone }: { refKey: string; onDone: () => void }) {
  const t = useT();
  const [unit, setUnit] = useState("");
  const [level, setLevel] = useState<ShareLevel>("read");
  const [reason, setReason] = useState("");
  const save = useMutation({ mutationFn: () => assignmentsApi.share(refKey, unit, level, reason), onSuccess: onDone });
  return (
    <form
      className="flex flex-col gap-2 text-[13px]"
      onSubmit={(e) => {
        e.preventDefault();
        save.mutate();
      }}
    >
      <EntitySelect kind="unit" value={unit} onChange={setUnit} aria-label={t("assignments.sharing.unit")} />
      <fieldset className="m-0 flex flex-wrap gap-3 border-0 p-0">
        <legend className="sr-only">{t("assignments.sharing.levelLabel")}</legend>
        {(["read", "collaborate"] as const).map((l) => (
          <label key={l} className="flex min-h-11 items-center gap-1.5 md:min-h-0">
            <input type="radio" name="share-level" checked={level === l} onChange={() => setLevel(l)} />
            {t(`assignments.sharing.level.${l}`)}
          </label>
        ))}
      </fieldset>
      <Reason value={reason} onChange={setReason} />
      <ErrorNote error={save.error} />
      <Buttons disabled={save.isPending || !unit || !reason.trim()} onCancel={onDone} />
    </form>
  );
}

function UnitForm({ refKey, onDone }: { refKey: string; onDone: () => void }) {
  const t = useT();
  const [unit, setUnit] = useState("");
  const [reason, setReason] = useState("");
  const save = useMutation({ mutationFn: () => assignmentsApi.setUnit(refKey, unit, reason), onSuccess: onDone });
  return (
    <form
      className="flex flex-col gap-2 text-[13px]"
      onSubmit={(e) => {
        e.preventDefault();
        save.mutate();
      }}
    >
      <EntitySelect kind="unit" value={unit} onChange={setUnit} aria-label={t("assignments.sharing.owner")} />
      <span className="text-[12px] text-muted">{t("assignments.sharing.ownerHint")}</span>
      <Reason value={reason} onChange={setReason} />
      <ErrorNote error={save.error} />
      <Buttons disabled={save.isPending || !unit || !reason.trim()} onCancel={onDone} />
    </form>
  );
}

function Reason({ value, onChange }: { value: string; onChange: (v: string) => void }) {
  const t = useT();
  return (
    <label className="flex flex-col gap-1">
      {t("assignments.reason")}
      <textarea className="field min-h-16" value={value} onChange={(e) => onChange(e.target.value)} />
    </label>
  );
}

function Buttons({ disabled, onCancel }: { disabled: boolean; onCancel: () => void }) {
  const t = useT();
  return (
    <div className="flex gap-2">
      <button className="btn btn-primary min-h-11 md:min-h-0" disabled={disabled}>
        {t("assignments.sharing.save")}
      </button>
      <button type="button" className="btn min-h-11 md:min-h-0" onClick={onCancel}>
        {t("common.cancel")}
      </button>
    </div>
  );
}

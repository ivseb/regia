// Tipo e consegna di un ciclo importato: ciò che serve per farlo firmare dal business e riconoscere dal gate di rilascio.
// Nome, date ed esiti restano quelli dello strumento di origine.
import { useState } from "react";
import { useQueryClient } from "@tanstack/react-query";
import { EntitySelect } from "../../components/select";
import { ErrorNote, useSingleSubmission } from "../../components/ui";
import { Dialog } from "../../components/work-ui";
import { useT } from "../../i18n/react";
import { testingApi, type CycleInput, type CycleView } from "../../api/testingApi";
import { KindProjectFields } from "./Acceptance";

export function ImportedCycleDialog({ cycle, onClose }: { cycle: CycleView; onClose: () => void }) {
  const t = useT();
  const qc = useQueryClient();
  const [f, setF] = useState<CycleInput>({
    kind: cycle.kind ?? "",
    project: cycle.project?.id ?? "",
    application: cycle.application?.id ?? "",
    version: cycle.version,
    change_number: cycle.change_number,
  });
  const set = (k: keyof CycleInput, v: string) => setF((x) => ({ ...x, [k]: v }));
  const m = useSingleSubmission({
    mutationFn: () => testingApi.updateCycle(cycle.id, f),
    onSuccess: (r) => {
      qc.setQueryData(["testing", "cycle", cycle.id], r);
      void qc.invalidateQueries({ queryKey: ["testing", "cycles"] });
      onClose();
    },
  });
  const text = (k: "version" | "change_number", label: string, max: number) => (
    <label className="flex flex-col gap-1">
      <span className="label">{label}</span>
      <input className="field" maxLength={max} value={f[k] ?? ""} onChange={(e) => set(k, e.target.value)} />
    </label>
  );
  return (
    <Dialog title={t("test.imported.title")} onClose={onClose} wide>
      <form
        className="flex flex-col gap-3"
        onSubmit={(e) => {
          e.preventDefault();
          m.mutate();
        }}
      >
        <p className="m-0 text-[12.5px] text-muted">{t("test.imported.hint")}</p>
        <KindProjectFields f={f} set={set} cycle={cycle} />
        <label className="flex flex-col gap-1">
          <span className="label">{t("testing.case.application")}</span>
          <EntitySelect
            kind="application"
            className="field"
            noneLabel={t("testing.case.noApplication")}
            hints={cycle.application ? { [cycle.application.id]: cycle.application.title } : undefined}
            value={f.application ?? ""}
            onChange={(v) => set("application", v)}
          />
        </label>
        <div className="grid gap-3 md:grid-cols-2">
          {text("version", t("testing.cycle.version"), 200)}
          {text("change_number", t("testing.cycle.change"), 120)}
        </div>
        <ErrorNote error={m.error} />
        <div className="flex gap-2">
          <button className="btn btn-primary min-h-[44px]" disabled={m.isPending}>
            {t("testing.common.save")}
          </button>
          <button type="button" className="btn min-h-[44px]" onClick={onClose}>
            {t("testing.common.cancel")}
          </button>
        </div>
      </form>
    </Dialog>
  );
}

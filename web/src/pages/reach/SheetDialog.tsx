// «Compila da un foglio»: si scarica ciò che Regia sa già, si riempie, si ricarica. Prima di scrivere si vede che cosa
// cambia e quali righe non si possono usare.
import { useRef, useState, type ChangeEvent } from "react";
import { useMutation } from "@tanstack/react-query";
import { downloadText } from "../../configHub/csvModels";
import { environmentName } from "../../components/environments";
import { ErrorNote } from "../../components/ui";
import { Dialog } from "../../components/work-ui";
import { useT } from "../../i18n/react";
import { decodeCsv, isWorkbook } from "../../lib/csv";
import { COLUMNS, readSheet, sheetText, type Labels } from "../../lib/reachSheet";
import { reachApi, type SheetChange, type SheetPlan, type SheetProblem, type SheetRow } from "../../api/reachApi";
import { LongList } from "../posture/LongList";
import { useReload } from "./data";
import { EXPOSURES, names, reachText } from "./parts";

function useLabels(): Labels {
  const t = useT();
  return {
    columns: Object.fromEntries(COLUMNS.map((c) => [c, t(`reach.f.col.${c}`)])) as Labels["columns"],
    exposures: Object.fromEntries(EXPOSURES.map((e) => [e, reachText(e)])) as Labels["exposures"],
  };
}

export function SheetDialog({ onSaved, onClose }: { onSaved: (n: number) => void; onClose: () => void }) {
  const t = useT();
  const labels = useLabels();
  const reload = useReload();
  const [rows, setRows] = useState<SheetRow[]>([]);
  const file = useRef<HTMLInputElement>(null);
  const [chosen, setChosen] = useState("");
  const [refused, setRefused] = useState<"workbook" | "columns" | null>(null);
  const download = useMutation({
    mutationFn: reachApi.sheet,
    onSuccess: (d) => downloadText(t("reach.f.file"), sheetText(d.items, labels)),
  });
  const read = useMutation({ mutationFn: (x: SheetRow[]) => reachApi.fillSheet(x, false) });
  const save = useMutation({
    mutationFn: () => reachApi.fillSheet(rows, true),
    onSuccess: (r) => {
      onSaved(r.changes.length);
      reload();
      onClose();
    },
  });
  const pick = async (e: ChangeEvent<HTMLInputElement>) => {
    const f = e.target.files?.[0];
    // Lo stesso file, corretto e scelto di nuovo, si deve rileggere.
    e.target.value = "";
    if (!f) return;
    setChosen(f.name);
    read.reset();
    save.reset();
    const bytes = await f.arrayBuffer();
    const found = isWorkbook(bytes) ? null : readSheet(decodeCsv(bytes), labels);
    setRefused(found?.length ? null : isWorkbook(bytes) ? "workbook" : "columns");
    setRows(found ?? []);
    if (found?.length) read.mutate(found);
  };
  return (
    <Dialog wide title={t("reach.f.title")} onClose={onClose}>
      <div className="flex min-w-0 flex-col gap-5" data-testid="reach-sheet">
        <div className="flex flex-col items-start gap-2">
          <p className="m-0 max-w-2xl">{t("reach.f.fill")}</p>
          <button type="button" className="btn" disabled={download.isPending} onClick={() => download.mutate()}>
            {t("reach.f.download")}
          </button>
          <details>
            <summary className="cursor-pointer text-muted">{t("reach.f.how")}</summary>
            <div className="flex max-w-2xl flex-col gap-2 pt-2 text-muted">
              <span>{t("reach.f.words", { column: labels.columns.exposure })}</span>
              <ul className="m-0 pl-5">
                {EXPOSURES.map((e) => (
                  <li key={e}>{reachText(e)}</li>
                ))}
              </ul>
              <span>{t("reach.f.own")}</span>
            </div>
          </details>
          <ErrorNote error={download.error} />
        </div>
        <div className="flex flex-col items-start gap-1">
          <input
            ref={file}
            type="file"
            accept=".csv,text/csv"
            className="hidden"
            aria-label={t("reach.f.uploadFile")}
            onChange={pick}
          />
          <button type="button" className="btn" disabled={read.isPending} onClick={() => file.current?.click()}>
            {t("reach.f.upload")}
          </button>
          <span className="text-[13px] text-muted">{chosen || t("reach.f.csv")}</span>
        </div>
        {refused && (
          <p role="alert" className="m-0 text-danger">
            {t(`reach.f.refused.${refused}`)}
          </p>
        )}
        <ErrorNote error={read.error ?? save.error} />
        {read.data && <Preview plan={read.data} busy={save.isPending} onSave={() => save.mutate()} />}
      </div>
    </Dialog>
  );
}

function Preview({ plan, busy, onSave }: { plan: SheetPlan; busy: boolean; onSave: () => void }) {
  const t = useT();
  const n = plan.changes.length;
  return (
    <div className="flex min-w-0 flex-col gap-4 border-t border-hair pt-4" data-testid="reach-sheet-preview">
      <strong role="status">{n ? t("reach.f.changes", { count: n }) : t("reach.f.nothing")}</strong>
      {n > 0 && (
        <LongList
          items={plan.changes}
          name={(c) => `${c.application} ${c.service} ${c.address}`}
          render={(c) => <Change key={`${c.row} ${c.service}`} c={c} />}
        />
      )}
      {plan.new_platforms.length > 0 && (
        <p className="m-0">
          {t("reach.f.newPlatforms", { count: plan.new_platforms.length, names: names(plan.new_platforms) })}
        </p>
      )}
      {plan.same > 0 && <p className="m-0 text-muted">{t("reach.f.same", { count: plan.same })}</p>}
      {plan.problems.length > 0 && (
        <details open className="border-l-2 border-flag pl-3">
          <summary className="cursor-pointer font-semibold">
            {t("reach.f.problems", { count: plan.problems.length })}
          </summary>
          <LongList items={plan.problems} name={(p) => p.name} render={(p) => <Problem key={p.row} p={p} />} />
        </details>
      )}
      {n > 0 && (
        <button type="button" className="btn btn-primary self-start" disabled={busy} onClick={onSave}>
          {t("reach.f.save", { count: n })}
        </button>
      )}
    </div>
  );
}

function Change({ c }: { c: SheetChange }) {
  const t = useT();
  const step = (from: string, to: string) => (from ? t("reach.f.step", { from, to }) : to);
  const what = [
    c.exposure_to && step(c.exposure_from && reachText(c.exposure_from), reachText(c.exposure_to)),
    c.platform_to && step(c.platform_from, c.platform_to),
    c.address_to,
  ].filter(Boolean);
  return (
    <li className="py-1.5 [overflow-wrap:anywhere]">
      <strong>{c.application}</strong>{" "}
      <span className="text-muted">
        {[c.service !== c.application && c.service, environmentName(c.environment)].filter(Boolean).join(" · ")}
      </span>
      <br />
      {what.join(" · ")}
    </li>
  );
}

function Problem({ p }: { p: SheetProblem }) {
  const t = useT();
  return (
    <li className="py-1.5 [overflow-wrap:anywhere]">
      {[t("reach.f.row", { row: p.row }), p.name].filter(Boolean).join(", ")}:{" "}
      {t(`reach.f.problem.${p.code}`, { detail: p.detail })}
    </li>
  );
}

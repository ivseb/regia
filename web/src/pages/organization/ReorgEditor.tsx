import { useState } from "react";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { reorgApi, type Reorg, type ReorgMove } from "../../api/reorgApi";
import { EntitySelect, OptionSelect } from "../../components/select";
import { ErrorNote } from "../../components/ui";
import { useT } from "../../i18n/react";
import { Dialog } from "../../components/work-ui";

type Props = { reorg?: Reorg; onClose: () => void; onSaved: (id: string) => void };

const emptyMove = (): ReorgMove => ({ unit_id: "", new_parent_id: null, close: false });

// Bozza di riorganizzazione: titolo, data di efficacia e spostamenti. Si salva come bozza; l'anteprima e la
// programmazione stanno nella pagina.
export function ReorgEditor({ reorg, onClose, onSaved }: Props) {
  const t = useT();
  const qc = useQueryClient();
  const [title, setTitle] = useState(reorg?.title ?? "");
  const [note, setNote] = useState(reorg?.note ?? "");
  const [date, setDate] = useState(reorg?.effective_on ?? "");
  const [moves, setMoves] = useState<ReorgMove[]>(reorg?.moves.length ? reorg.moves : [emptyMove()]);
  const save = useMutation({
    mutationFn: () => {
      const input = { title: title.trim(), note: note.trim(), effective_on: date, moves };
      return reorg ? reorgApi.update(reorg.id, input) : reorgApi.create(input);
    },
    onSuccess: (r) => {
      qc.invalidateQueries({ queryKey: ["reorgs"] });
      onSaved(r.id);
    },
  });
  const setMove = (i: number, m: Partial<ReorgMove>) =>
    setMoves((ms) => ms.map((x, j) => (j === i ? { ...x, ...m } : x)));
  const ready = title.trim() && date && moves.every((m) => m.unit_id && (m.close || m.new_parent_id !== undefined));
  return (
    <Dialog wide title={reorg ? reorg.title : t("reorg.new")} onClose={onClose}>
      <form
        className="grid gap-3"
        onSubmit={(e) => {
          e.preventDefault();
          save.mutate();
        }}
      >
        <label className="grid gap-1 text-sm">
          {t("reorg.titleField")}
          <input className="field" value={title} onChange={(e) => setTitle(e.target.value)} />
        </label>
        <label className="grid gap-1 text-sm">
          {t("reorg.effectiveOn")}
          <input className="field" type="date" value={date} onChange={(e) => setDate(e.target.value)} />
          <span className="text-xs text-muted">{t("reorg.effectiveOnHint")}</span>
        </label>
        <fieldset className="grid gap-2 text-sm">
          <legend>{t("reorg.moves")}</legend>
          {moves.map((m, i) => (
            <div
              key={i}
              className="grid gap-2 rounded-lg border border-hair p-2 sm:grid-cols-[1fr_auto_1fr_auto] sm:items-center"
            >
              <EntitySelect
                kind="unit"
                value={m.unit_id}
                onChange={(v) => setMove(i, { unit_id: v })}
                aria-label={t("reorg.unit")}
              />
              <OptionSelect
                aria-label={t("reorg.action")}
                options={[
                  { value: "move", label: t("reorg.moveUnder") },
                  { value: "close", label: t("reorg.close") },
                ]}
                value={m.close ? "close" : "move"}
                onChange={(v) => setMove(i, { close: v === "close", new_parent_id: null })}
              />
              {m.close ? (
                <span className="text-xs text-muted">{t("reorg.closeHint")}</span>
              ) : (
                <EntitySelect
                  kind="unit"
                  value={m.new_parent_id ?? ""}
                  onChange={(v) => setMove(i, { new_parent_id: v || null })}
                  aria-label={t("reorg.newParent")}
                />
              )}
              <button
                type="button"
                className="btn min-h-11"
                disabled={moves.length === 1}
                onClick={() => setMoves((ms) => ms.filter((_, j) => j !== i))}
              >
                {t("reorg.removeMove")}
              </button>
            </div>
          ))}
          <button
            type="button"
            className="btn min-h-11 justify-self-start"
            onClick={() => setMoves((ms) => [...ms, emptyMove()])}
          >
            {t("reorg.addMove")}
          </button>
        </fieldset>
        <label className="grid gap-1 text-sm">
          {t("reorg.note")}
          <textarea className="field min-h-20" value={note} onChange={(e) => setNote(e.target.value)} />
        </label>
        <ErrorNote error={save.error} />
        <div className="flex gap-2">
          <button className="btn btn-primary min-h-11" disabled={save.isPending || !ready}>
            {t("reorg.saveDraft")}
          </button>
          <button type="button" className="btn min-h-11" onClick={onClose}>
            {t("common.cancel")}
          </button>
        </div>
      </form>
    </Dialog>
  );
}

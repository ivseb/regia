import type { DocumentPart } from "../../api/discoveryDocumentApi";
import { EntryConflict } from "./EntryConflict";
import type { Desk } from "./model";
import { isConflict, useEntryDraft, useN, useSaveEntry } from "./notebook";
import { readGrid, writeGrid, type Grid } from "./paperGrid";
import { documentChange, partTitle, usePaper } from "./requestDocument";
import { SaveError } from "./SaveError";

function GridEditor({ grid, change }: { grid: Grid; change: (g: Grid) => void }) {
  const t = usePaper();
  const set = (row: number, col: number, value: string) =>
    change({ ...grid, rows: grid.rows.map((r, i) => (i === row ? r.map((c, j) => (j === col ? value : c)) : r)) });
  return (
    <>
      {grid.rows.map((r, i) => (
        <fieldset key={i} className="ds-inset dn-cells">
          <legend className="sr-only">{t("row", { number: i + 1 })}</legend>
          {grid.heads.map((h, j) => (
            <label key={j}>
              {h}
              <textarea
                className="field"
                rows={2}
                maxLength={400}
                value={r[j]}
                onChange={(ev) => set(i, j, ev.target.value)}
              />
            </label>
          ))}
          <button
            type="button"
            className="ds-link ds-fit"
            aria-label={t("row.removeNumber", { number: i + 1 })}
            onClick={() => change({ ...grid, rows: grid.rows.filter((_, x) => x !== i) })}
          >
            {t("row.remove")}
          </button>
        </fieldset>
      ))}
      <button
        type="button"
        className="ds-link ds-fit"
        onClick={() => change({ ...grid, rows: [...grid.rows, grid.heads.map(() => "")] })}
      >
        {t("row.add")}
      </button>
    </>
  );
}

const empty: DocumentPart = { key: "", title: "", text: "", cites: [] };

/** Il testo di una parte, o di una parte nuova. Una tabella si corregge casella per casella. */
export function PaperEditor({ d, part = empty, close }: { d: Desk; part?: DocumentPart; close: () => void }) {
  const t = usePaper();
  const n = useN();
  const save = useSaveEntry(d);
  const own = !part.key || !!part.title;
  const saved = { title: part.title ?? "", text: part.text, grid: readGrid(part.text), base: part.text };
  const draft = useEntryDraft(["discovery", d.view.space.id, "paper", part.key || "new"].join(":"), saved, 0);
  const v = draft.value;
  const { grid } = v;
  const text = grid ? writeGrid(grid) : v.text;
  const changed = v.base !== part.text;
  const leave = () => {
    draft.discard();
    close();
  };
  const store = () =>
    save.mutate(documentChange("part", { key: part.key, title: own ? v.title : "", text, before: v.base }), {
      onSuccess: leave,
    });
  return (
    <form
      className="ds-stack"
      onSubmit={(ev) => {
        ev.preventDefault();
        store();
      }}
    >
      {own && (
        <label>
          {t("title")}
          <input
            className="field"
            required
            maxLength={120}
            value={v.title}
            onChange={(ev) => draft.change({ ...v, title: ev.target.value })}
          />
        </label>
      )}
      {grid ? (
        <GridEditor grid={grid} change={(g) => draft.change({ ...v, grid: g })} />
      ) : (
        <label>
          {t("text")}
          <textarea
            className="field"
            required
            rows={Math.min(18, Math.max(5, v.text.split("\n").length + 2))}
            maxLength={6000}
            value={v.text}
            onChange={(ev) => draft.change({ ...v, text: ev.target.value })}
          />
          <small>{t("text.hint")}</small>
        </label>
      )}
      {changed && !save.busy ? (
        <EntryConflict text={part.text} keep={() => draft.change({ ...v, base: part.text })} take={leave} />
      ) : (
        !(isConflict(save.error) && changed) && <SaveError error={save.error} />
      )}
      <div className="ds-flex">
        <button className="btn btn-primary" disabled={save.busy || changed || !text.trim()}>
          {n("save")}
        </button>
        <button type="button" className="btn" onClick={leave}>
          {n("cancel")}
        </button>
        {part.key && (
          <button
            type="button"
            className="ds-link"
            disabled={save.busy}
            aria-label={t("dropPart", { title: partTitle(t, part) })}
            onClick={() => save.mutate(documentChange("drop", { piece: "part:" + part.key }), { onSuccess: leave })}
          >
            {t("drop")}
          </button>
        )}
      </div>
    </form>
  );
}

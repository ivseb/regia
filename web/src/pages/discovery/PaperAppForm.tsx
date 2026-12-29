import { useState } from "react";
import type { DocumentApp, DocumentEffect } from "../../api/discoveryDocumentApi";
import { EntitySelect } from "../../components/select";
import type { Desk } from "./model";
import { useN, useSaveEntry } from "./notebook";
import { documentChange, usePaper } from "./requestDocument";
import { SaveError } from "./SaveError";

const effects: DocumentEffect[] = ["new", "change", "same", "unsure"];

/** Che cosa succede a un'applicazione. Una che ha un altro nome nei testi si può legare a quella del catalogo. */
export function PaperAppForm({ d, app, close }: { d: Desk; app?: DocumentApp; close: () => void }) {
  const t = usePaper();
  const n = useN();
  const save = useSaveEntry(d);
  const [v, set] = useState({
    id: app?.id ?? "",
    name: app?.name ?? "",
    effect: app?.effect ?? "change",
    note: app?.note ?? "",
    said: app?.said ?? "",
  });
  return (
    <form
      className="ds-inset ds-stack"
      onSubmit={(ev) => {
        ev.preventDefault();
        save.mutate(
          documentChange("app", {
            piece: app?.piece,
            app: { ...v, own: app?.own || v.said.trim() !== (app?.said ?? "") },
          }),
          { onSuccess: close },
        );
      }}
    >
      {app?.id && <strong>{app.name}</strong>}
      {!app?.id && d.view.architecture && (
        <label>
          {t("app.registered")}
          <EntitySelect
            kind="element"
            types={["application"]}
            noneLabel={t("app.notRegistered")}
            value={v.id}
            onChange={(id) => set({ ...v, id })}
          />
        </label>
      )}
      {!v.id && (
        <label>
          {t("app.name")}
          <input
            className="field"
            required
            maxLength={120}
            value={v.name}
            onChange={(ev) => set({ ...v, name: ev.target.value })}
          />
        </label>
      )}
      <fieldset className="ds-stack dn-tight">
        <legend>{t("app.effect")}</legend>
        <div className="ds-flex">
          {effects.map((e) => (
            <label key={e} className="ds-check">
              <input
                type="radio"
                name={"effect-" + (app?.piece ?? "new")}
                checked={v.effect === e}
                onChange={() => set({ ...v, effect: e })}
              />
              {t(`effect.${e}`)}
            </label>
          ))}
        </div>
      </fieldset>
      <label>
        {t("app.note")}
        <textarea
          className="field"
          rows={2}
          maxLength={600}
          value={v.note}
          onChange={(ev) => set({ ...v, note: ev.target.value })}
        />
      </label>
      <label>
        {t("app.said")}
        <textarea
          className="field"
          rows={3}
          maxLength={1000}
          value={v.said}
          onChange={(ev) => set({ ...v, said: ev.target.value })}
        />
      </label>
      <SaveError error={save.error} />
      <div className="ds-flex">
        <button className="btn btn-primary" disabled={save.busy || (!v.id && !v.name.trim())}>
          {n("save")}
        </button>
        <button type="button" className="btn" onClick={close}>
          {n("cancel")}
        </button>
      </div>
    </form>
  );
}

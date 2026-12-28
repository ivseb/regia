import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { reportApi } from "../../api/reportApi";
import { EntitySelect } from "../../components/select";
import type { Desk } from "./model";
import { useN, useSaveEntry } from "./notebook";
import { documentChange, usePaper } from "./requestDocument";
import { SaveError } from "./SaveError";

/** La bozza che viene dal documento, se c'è, e la richiesta a cui è già legata. */
export function paperRequest(d: Desk) {
  const draft = d.view.records.find((r) => r.content.document);
  return { draft, link: d.view.links.find((l) => l.id === draft?.id) };
}

/** Dove va il documento: una richiesta nuova, o una che c'è già e che si arricchisce. */
export function PaperRequest({ d, close }: { d: Desk; close: () => void }) {
  const t = usePaper();
  const n = useN();
  const save = useSaveEntry(d);
  const [existing, choose] = useState(false);
  const [request, pick] = useState("");
  // Le richieste che ci somigliano si cercano dal nome della Discovery: chi scrive può non sapere che ce n'è già una.
  const { title } = d.view.space;
  const similar = useQuery({
    queryKey: ["portal", "similar", title],
    queryFn: () => reportApi.similar(title),
    staleTime: 30_000,
    retry: false,
  });
  const found = similar.data?.items.slice(0, 4) ?? [];
  const attach = d.publish && d.view.demand;
  return (
    <form
      className="ds-inset ds-stack"
      data-testid="paper-request"
      onSubmit={(ev) => {
        ev.preventDefault();
        save.mutate(documentChange("request", { request: existing ? request : "" }), {
          onSuccess: (r) => d.go("requests", r.id),
        });
      }}
    >
      <h2>{t("request.where")}</h2>
      <label className="ds-check">
        <input type="radio" name="paper-where" checked={!existing} onChange={() => choose(false)} />
        <span>
          {t("request.new")}
          <small>{t("request.newHint")}</small>
        </span>
      </label>
      <label className="ds-check">
        <input type="radio" name="paper-where" checked={existing} disabled={!attach} onChange={() => choose(true)} />
        <span>
          {t("request.existing")}
          <small>{t(attach ? "request.existingHint" : "request.existingNo")}</small>
        </span>
      </label>
      {attach && !!found.length && (
        <div role="group" aria-label={t("request.similar")}>
          <strong>{t("request.similar")}</strong>
          {found.map((r) => (
            <button
              type="button"
              key={r.key}
              className="ds-trigger dn-row"
              aria-pressed={existing && request === r.key}
              onClick={() => {
                choose(true);
                pick(r.key);
              }}
            >
              <span>
                {r.key} · {r.title}
              </span>
              {existing && request === r.key && <span className="ds-pill ds-ok">{t("request.chosen")}</span>}
            </button>
          ))}
        </div>
      )}
      {existing && (
        <label>
          {t(found.length ? "request.another" : "request.which")}
          <EntitySelect
            kind="element"
            types={["business_request"]}
            value={found.some((r) => r.key === request) ? "" : request}
            onChange={pick}
          />
        </label>
      )}
      <SaveError error={save.error} />
      <div className="ds-flex">
        <button className="btn btn-primary" disabled={save.busy || (existing && !request)}>
          {t("request.prepare")}
        </button>
        <button type="button" className="btn" onClick={close}>
          {n("cancel")}
        </button>
      </div>
    </form>
  );
}

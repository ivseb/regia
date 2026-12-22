import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { Select } from "../../components/select";
import { ErrorNote, Loading } from "../../components/ui";
import { send, useD, type Connection, type Desk, type Proposal } from "./model";
import { RequestText } from "./RequestText";

type Plan = {
  content: Proposal;
  existing: { key: string; title: string; app: string }[];
  check: string;
  revision: number;
  project: string;
};
/** Il confronto fra le attività della bozza e i work package del progetto, prima di trasferirle. */
export function RequestTransfer({ d, l, close }: { d: Desk; l: Connection; close: () => void }) {
  const t = useD();
  const [mapping, map] = useState<Record<string, string>>({});
  const [confirm, accept] = useState(false);
  const preview = useQuery({
    queryKey: ["discovery", d.tenant, d.member, d.view.space.id, "preview", l.id, l.version, l.project],
    queryFn: () => send<Plan>(d, { action: "preview", id: l.id, version: l.version }),
    retry: false,
    gcTime: 0,
    refetchOnWindowFocus: false,
  });
  const p = preview.data;
  if (!p)
    return (
      <div className="ds-stack">
        {preview.isPending && <Loading />}
        <ErrorNote error={preview.error} />
        <button className="btn ds-fit" onClick={close}>
          {t("close")}
        </button>
      </div>
    );
  const tasks = p.content.tasks ?? [];
  return (
    <div className="ds-inset ds-stack">
      <h3>
        {l.project} · {t("revision")} {l.version}
      </h3>
      <p>{t("reconcile")}</p>
      <RequestText c={p.content} />
      {tasks.map((v) => {
        const existing = p.existing.filter((w) => !v.app || w.app === v.app);
        const match = existing.some(
          (w) => w.title.trim().toLowerCase() === v.title.trim().toLowerCase() || (!!v.app && w.app === v.app),
        );
        return (
          <label key={v.title}>
            {v.title}
            <Select
              className="field"
              value={mapping[v.title] ?? ""}
              onChange={(ev) => {
                accept(false);
                map({ ...mapping, [v.title]: ev.target.value });
              }}
            >
              <option value="">—</option>
              {!match && <option value="create">{t("createTask")}</option>}
              {existing.map((w) => (
                <option key={w.key} value={w.key}>
                  {w.key} · {w.title}
                </option>
              ))}
              <option value="skip">{t("skip")}</option>
            </Select>
          </label>
        );
      })}
      <label className="ds-check">
        <input type="checkbox" checked={confirm} onChange={(e) => accept(e.target.checked)} />
        {t("verified")}
      </label>
      <div className="ds-flex">
        <button
          className="btn btn-primary"
          disabled={d.busy || !confirm || tasks.some((w) => !Object.hasOwn(mapping, w.title) || !mapping[w.title])}
          onClick={() =>
            d.save(
              {
                action: "transfer",
                id: l.id,
                version: l.version,
                project: l.project,
                mapping,
                text: p.check,
                consent: confirm,
              },
              close,
            )
          }
        >
          {t("transfer")}
        </button>
        <button className="btn" onClick={close}>
          {t("cancel")}
        </button>
      </div>
    </div>
  );
}

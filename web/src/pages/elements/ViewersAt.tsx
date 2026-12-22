// «Chi poteva vedere questo oggetto in quella data?» per chi amministra o rivede gli accessi
// (internal/modules/reorg/history.go): la risposta viene dalla storia di incarichi, appartenenze e albero.
import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { reorgApi, type ViewerReason } from "../../api/reorgApi";
import { useMe } from "../../shell";
import { ErrorNote } from "../../components/ui";
import { useT } from "../../i18n/react";

export function ViewersAt({ refKey }: { refKey: string }) {
  const t = useT();
  const perms = useMe().data?.active_tenant?.permissions ?? [];
  const [open, setOpen] = useState(false);
  const [day, setDay] = useState(() => new Date().toISOString().slice(0, 10));
  const res = useQuery({
    queryKey: ["viewers-at", refKey, day],
    queryFn: () => reorgApi.viewersAt(refKey, day),
    enabled: open && day !== "",
  });
  if (!perms.some((p) => p === "*" || p === "tenant.admin" || p === "access.review")) return null;
  if (!open) {
    return (
      <button type="button" className="self-start text-[12.5px] underline" onClick={() => setOpen(true)}>
        {t("reorg.viewers.open")}
      </button>
    );
  }
  const d = res.data;
  return (
    <div className="flex flex-col gap-2 text-[13px]">
      <label className="flex flex-wrap items-center gap-2">
        {t("reorg.viewers.on")}
        <input className="field" type="date" value={day} onChange={(e) => setDay(e.target.value)} />
      </label>
      <ErrorNote error={res.error} />
      {d && (
        <>
          {d.unit && <p className="m-0 text-muted">{t("reorg.viewers.unit", { unit: d.unit })}</p>}
          {d.open_to_internal && <p className="m-0">{t("reorg.viewers.openUnit")}</p>}
          {d.confidential && <p className="m-0 text-muted">{t("reorg.viewers.confidential")}</p>}
          <ul className="m-0 flex list-none flex-col gap-1 p-0" aria-label={t("reorg.viewers.list")}>
            {d.viewers.map((v) => (
              <li key={v.member_id}>
                {v.name}
                <span className="text-muted"> · {v.reasons.map((r) => reason(t, r)).join(", ")}</span>
              </li>
            ))}
          </ul>
          <p className="m-0 text-[12px] text-muted">{t("reorg.viewers.limits")}</p>
        </>
      )}
    </div>
  );
}

function reason(t: ReturnType<typeof useT>, r: ViewerReason) {
  return t(`reorg.viewers.reason.${r.kind}`, { unit: r.unit ?? "", role: r.role ?? "" });
}

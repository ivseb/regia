import { useQuery } from "@tanstack/react-query";
import { reorgApi, type PersonChange } from "../../api/reorgApi";
import { ErrorNote } from "../../components/ui";
import { useT } from "../../i18n/react";

// Chi guadagna e chi perde la lettura o la scrittura del lavoro delle unità toccate, prima di programmare.
export function ReorgPreview({ id }: { id: string }) {
  const t = useT();
  const preview = useQuery({ queryKey: ["reorgs", id, "preview"], queryFn: () => reorgApi.preview(id) });
  if (preview.error) return <ErrorNote error={preview.error} />;
  const p = preview.data;
  if (!p) return null;
  return (
    <section aria-label={t("reorg.preview")} className="grid gap-2 rounded-lg bg-sel/40 p-3 text-sm">
      <h2 className="font-semibold">{t("reorg.preview")}</h2>
      <p>{t("reorg.previewObjects", { count: p.elements })}</p>
      {p.open_steps > 0 && <p>{t("reorg.previewSteps", { count: p.open_steps })}</p>}
      {p.people.length === 0 ? (
        <p className="text-muted">{t("reorg.previewNobody")}</p>
      ) : (
        <table className="w-full text-left">
          <thead>
            <tr className="text-xs text-muted">
              <th className="py-1 pr-2 font-normal">{t("reorg.person")}</th>
              <th className="py-1 pr-2 font-normal">{t("reorg.gains")}</th>
              <th className="py-1 font-normal">{t("reorg.loses")}</th>
            </tr>
          </thead>
          <tbody>
            {p.people.map((c) => (
              <tr key={c.member_id} className="border-t border-hair align-top">
                <td className="py-1 pr-2">{c.name}</td>
                <td className="py-1 pr-2">{describe(t, c, "gains")}</td>
                <td className="py-1">{describe(t, c, "loses")}</td>
              </tr>
            ))}
          </tbody>
        </table>
      )}
    </section>
  );
}

function describe(t: ReturnType<typeof useT>, c: PersonChange, side: "gains" | "loses") {
  const read = side === "gains" ? c.gains_read : c.loses_read;
  const write = side === "gains" ? c.gains_write : c.loses_write;
  const parts: string[] = [];
  if (write.length) parts.push(t("reorg.writes", { units: write.join(", ") }));
  const onlyRead = read.filter((u) => !write.includes(u));
  if (onlyRead.length) parts.push(t("reorg.reads", { units: onlyRead.join(", ") }));
  return parts.join(" · ") || "—";
}

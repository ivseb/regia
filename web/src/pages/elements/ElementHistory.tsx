import { useQuery } from "@tanstack/react-query";
import { api, type ElementDetail } from "../../api";
import { SectionTitle, ago } from "../../components/ui";
import { useT } from "../../i18n/react";
import { describe } from "./describeActivity";

/** Nomi dei campi personalizzati per la storia ("ha modificato Canale"). */
export function fieldNamesOf(detail: ElementDetail | undefined): Record<string, string> {
  return Object.fromEntries((detail?.custom_fields ?? []).map((f) => [f.key, f.name]));
}

export function History({ id, fieldNames }: { id: string; fieldNames?: Record<string, string> }) {
  const t = useT();
  const hist = useQuery({ queryKey: ["activity", id], queryFn: () => api.activity(id) });
  if (!hist.data) return null;
  const items = [...hist.data.items].reverse();
  return (
    <section className="flex flex-col gap-2">
      <SectionTitle>{t("work.elementsections.history")}</SectionTitle>
      <ol className="m-0 flex list-none flex-col gap-1.5 p-0">
        {items.map((a) => (
          <li key={a.id} className="grid grid-cols-[88px_minmax(0,1fr)] gap-2 text-[12.5px]">
            <span className="text-muted tabular">{ago(a.created_at)}</span>
            <span>
              <span className="font-semibold">{a.actor_name}</span>{" "}
              {describe(t, a.kind, a.field_key, a.added, a.removed, fieldNames, a)}
            </span>
          </li>
        ))}
      </ol>
    </section>
  );
}

// Nella coda «Da verificare»: dove ci sono più requisiti pronti insieme si verificano in una volta, dalla scheda
// «Requisiti» della richiesta o del progetto.
import { Link } from "@tanstack/react-router";
import type { VerifyItem } from "../../api";
import { useT } from "../../i18n/react";

export function VerifyTogether({ items }: { items: VerifyItem[] }) {
  const t = useT();
  const origins = new Map<string, { title: string; count: number }>();
  for (const it of items)
    origins.set(it.request_key, { title: it.request_title, count: (origins.get(it.request_key)?.count ?? 0) + 1 });
  const many = [...origins].filter(([, o]) => o.count > 1);
  if (many.length === 0) return null;
  return (
    <div className="flex flex-col gap-1 text-[13px]" data-testid="verifica-insieme">
      <span>{t("governance.requirements.verify_together")}</span>
      <ul className="m-0 flex list-none flex-col gap-0.5 p-0">
        {many.map(([key, o]) => (
          <li key={key}>
            <Link to="/e/$key" params={{ key }} search={{ tab: "requirements" }} className="text-accent">
              {key} {o.title}
            </Link>{" "}
            <span className="text-muted tabular">({o.count})</span>
          </li>
        ))}
      </ul>
    </div>
  );
}

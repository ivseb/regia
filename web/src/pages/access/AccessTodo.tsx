// Blocco di «Da fare»: le voci delle campagne di revisione degli accessi che aspettano me.
import { Link } from "@tanstack/react-router";
import { useQuery } from "@tanstack/react-query";
import { useT } from "../../i18n/react";
import { accessApi } from "../../accessApi";

export function AccessTodo() {
  const t = useT();
  const mine = useQuery({ queryKey: ["access", "mine"], queryFn: accessApi.mine, staleTime: 30_000 });
  const items = (mine.data?.items ?? []).filter((i) => i.decision === "pending");
  if (items.length === 0) return null;
  const campaigns = new Map<number, { title: string; n: number }>();
  for (const i of items) {
    const c = campaigns.get(i.campaign_number) ?? { title: i.campaign_title, n: 0 };
    c.n++;
    campaigns.set(i.campaign_number, c);
  }
  return (
    <section id="revisioni-accessi" aria-labelledby="revisioni-accessi-t" className="flex scroll-mt-16 flex-col gap-2">
      <h2 id="revisioni-accessi-t" className="m-0 flex items-baseline gap-2 border-b-2 border-rule pb-1.5 text-[17px] font-bold">
        {t("accessi.todo.title")}
        <span className="font-mono text-[12px] font-normal text-muted tabular">{items.length}</span>
      </h2>
      <p className="m-0 text-[12.5px] text-muted">{t("accessi.todo.hint")} {t("accordatura.c.dafare.accessiAParte")}</p>
      <ul className="m-0 flex list-none flex-col p-0">
        {[...campaigns.entries()].map(([n, c]) => (
          <li key={n} className="flex flex-wrap items-baseline gap-x-3 gap-y-1 border-b border-hair py-3">
            <span className="min-w-0 flex-1">{t("accessi.todo.row", { title: c.title, count: c.n })}</span>
            <Link to="/revisioni-accessi" className="btn no-underline">{t("accessi.todo.open")}</Link>
          </li>
        ))}
      </ul>
    </section>
  );
}

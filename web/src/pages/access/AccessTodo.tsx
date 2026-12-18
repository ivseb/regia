// Blocco di «Da fare»: le voci delle campagne di revisione degli accessi che aspettano me.
import { Link } from "@tanstack/react-router";
import { useQuery } from "@tanstack/react-query";
import { useT } from "../../i18n/react";
import { accessApi } from "../../accessApi";
import { Card, CardRow, Section } from "../DaFareParti";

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
    <Section
      id="revisioni-accessi"
      title={t("accessi.todo.title")}
      count={items.length}
      hint={`${t("accessi.todo.hint")} ${t("accordatura.c.dafare.accessiAParte")}`}
    >
      {[...campaigns.entries()].map(([n, c]) => (
        <Card key={n}>
          <CardRow
            main={<span className="text-[15px]">{t("accessi.todo.row", { title: c.title, count: c.n })}</span>}
            actions={
              <Link to="/revisioni-accessi" className="btn no-underline">
                {t("accessi.todo.open")}
              </Link>
            }
          />
        </Card>
      ))}
    </Section>
  );
}

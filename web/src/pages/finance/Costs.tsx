import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { financeApi, type FinOverview } from "../../api";
import { useT } from "../../i18n/react";
import { Collapsible } from "../../components/Collapsible";
import { ErrorNote } from "../../components/ui";
import { allCosts } from "./allCosts";
import { CostForm } from "./CostForm";
import { CostSearch, CostTable } from "./CostList";
import { ImportTab } from "./ImportCosts";
import { OpenOrders } from "./OpenOrders";

// Scheda «Costi»: si registra una fattura o un ordine, si vede che cosa resta da fatturare e che cosa è stato speso senza
// un ordine. Le fatture scalano il loro ordine, così gli stessi soldi non si contano due volte.

type Doing = "invoice" | "order" | "import";

export function CostsTab({ ov, richiesta }: { ov: FinOverview; richiesta?: string }) {
  const t = useT();
  const [doing, setDoing] = useState<Doing>("invoice");
  const orders = useQuery({
    queryKey: ["finance", "costs", "open-orders", richiesta ?? ""],
    queryFn: () => allCosts(financeApi.costs, { view: "open_orders", element: richiesta }),
  });
  return (
    <>
      {ov.can_write && (
        <section
          className="flex max-w-5xl flex-col gap-4"
          aria-label={t("costs.register")}
          data-testid="costi-registra"
        >
          <div className="flex flex-wrap gap-2" role="group" aria-label={t("costs.register")}>
            {(["invoice", "order", "import"] as const).map((k) => (
              <button
                key={k}
                type="button"
                aria-pressed={doing === k}
                className={`btn ${doing === k ? "border-accent bg-sel font-semibold" : ""}`}
                onClick={() => setDoing(k)}
              >
                {t(`costs.do.${k}`)}
              </button>
            ))}
          </div>
          {doing === "import" ? (
            <ImportTab ov={ov} />
          ) : (
            !orders.isPending && (
              <CostForm key={doing} ov={ov} kind={doing} orders={orders.data ?? []} work={richiesta} />
            )
          )}
        </section>
      )}
      <ErrorNote error={orders.error} />
      {!!orders.data?.length && <OpenOrders ov={ov} orders={orders.data} />}
      <CostTable ov={ov} title={t("costs.noOrder")} filter={{ view: "no_order", element: richiesta }} hideEmpty />
      <Collapsible title={t("costs.search")} testId="costi-cerca">
        <CostSearch ov={ov} richiesta={richiesta} />
      </Collapsible>
    </>
  );
}

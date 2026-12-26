// «Codice e rilasci»: da dove viene il codice, che versione gira e come arrivano i rilasci.
import { Suspense, lazy } from "react";
import type { ElementDetail } from "../../../api";
import { Loading } from "../../../components/ui";
import { ApplicationConditions } from "../../programs/MyConditions";
import { ApplicationContext } from "../ApplicationContext";

const ProductionPanel = lazy(() => import("../../devsecops/Devsecops").then((m) => ({ default: m.ProductionPanel })));
const DoraCard = lazy(() => import("../../risk/Dora").then((m) => ({ default: m.DoraCard })));
const SonarAppSection = lazy(() =>
  import("../../devsecops/SonarQuality").then((m) => ({ default: m.SonarAppSection })),
);
const ServiceNowAppSection = lazy(() =>
  import("../../devsecops/ServiceNowRecords").then((m) => ({ default: m.ServiceNowAppSection })),
);

export function CodeTab({ detail }: { detail: ElementDetail }) {
  const el = detail.element;
  return (
    <Suspense fallback={<Loading className="text-muted" />}>
      <ApplicationContext app={detail.application!} />
      <ApplicationConditions application={el.id} />
      <ProductionPanel refKey={el.key || el.id} />
      <DoraCard scope="application" subject={el.id} />
      <SonarAppSection applicationId={el.id} />
      <ServiceNowAppSection applicationId={el.id} />
    </Suspense>
  );
}

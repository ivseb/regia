// La prima scheda di un'applicazione, nell'ordine in cui la si vuole conoscere: che cosa fa, con che tecnologie gira, la
// documentazione, con chi parla, che cosa c'è da sistemare, chi ne risponde e quanto conta.
import { Suspense, lazy, type ReactNode } from "react";
import type { ElementDetail } from "../../../api";
import { canWriteEA } from "../../../api/eaApi";
import { moduleOn } from "../../../modules";
import { useMe } from "../../../shell";
import type { SummaryTab } from "../../demand/summaryParts";
import { LinkedDocuments } from "../../knowledge/KnowledgeSections";
import { Facts } from "./Facts";
import { Talks } from "./Talks";
import { Technologies } from "./Technologies";
import { Todo } from "./Todo";
import { useAround, useProfile } from "./data";

const MergedInto = lazy(() => import("../../devsecops/GatherProduct").then((m) => ({ default: m.MergedInto })));

export function ApplicationCard({
  detail,
  about,
  onTab,
}: {
  detail: ElementDetail;
  /** «Che cosa fa»: la descrizione, che si modifica come in ogni altro elemento. */
  about: ReactNode;
  onTab: (t: SummaryTab) => void;
}) {
  const key = detail.element.key || detail.element.id;
  const me = useMe().data;
  const profile = useProfile(key).data;
  const around = useAround(key).data;
  const canWrite = canWriteEA(me?.active_tenant?.permissions ?? []);
  return (
    <div className="flex min-w-0 flex-col gap-7">
      {detail.application?.joined_into && (
        <Suspense fallback={null}>
          <MergedInto app={detail.application} />
        </Suspense>
      )}
      {about}
      {profile && <Technologies profile={profile} canWrite={canWrite} />}
      {moduleOn(me, "knowledge") && <LinkedDocuments refKey={key} open card />}
      {profile && <Talks profile={profile} canWrite={canWrite} />}
      {around && <Todo s={around} name={detail.element.title} onTab={onTab} />}
      <Facts detail={detail} profile={profile} />
    </div>
  );
}

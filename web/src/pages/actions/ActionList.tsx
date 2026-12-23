// Un elenco di azioni con le schede per decidere: la pagina, la scheda di un'applicazione e «Le mie applicazioni» usano questo.
import { useCallback, useState } from "react";
import { useMe } from "../../shell";
import { useT } from "../../i18n/react";
import type { Closure, Waiver } from "../../api/postureApi";
import type { Entry } from "../../lib/actions";
import { ClosureDialog } from "../posture/ClosureDialog";
import type { Decisions } from "../posture/useDecisions";
import { WaiverDialog } from "../posture/WaiverDialog";
import { ActionRow } from "./ActionRow";

type Props = { items: Entry[]; now: string; d: Decisions; secures: boolean; named?: boolean; first?: number };

export function ActionList({ items, now, d, secures, named, first = 8 }: Props) {
  const t = useT();
  const perms = useMe().data?.active_tenant?.permissions ?? [];
  const admin = perms.includes("*") || perms.includes("tenant.admin");
  const [waiver, setWaiver] = useState<Waiver | null>(null);
  const [closure, setClosure] = useState<Closure | null>(null);
  const [all, setAll] = useState(false);
  const closeWaiver = useCallback(() => setWaiver(null), []);
  const closeClosure = useCallback(() => setClosure(null), []);
  const shown = all ? items : items.slice(0, first);
  return (
    <>
      <ul className="m-0 list-none p-0">
        {shown.map((e) => (
          <ActionRow
            key={e.id}
            e={e}
            now={now}
            d={d}
            secures={secures}
            admin={admin}
            named={named}
            onWaiver={setWaiver}
            onClosure={setClosure}
          />
        ))}
      </ul>
      {shown.length < items.length && (
        <button type="button" className="btn btn-quiet mt-2 self-start" onClick={() => setAll(true)}>
          {t("actions.more", { count: items.length - shown.length })}
        </button>
      )}
      {waiver && <WaiverDialog w={waiver} d={d} onClose={closeWaiver} />}
      {closure && <ClosureDialog c={closure} d={d} onClose={closeClosure} />}
    </>
  );
}

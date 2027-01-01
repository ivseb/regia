import { EntitySelect } from "../../components/select";
import { useMeetingApi } from "../../api/cabSessionApi";
import { useState } from "react";
import type { MeetingDetail } from "../../api";
import { ErrorNote, useSingleSubmission } from "../../components/ui";
import { moneyExact } from "../../lib/money";
import { useT } from "../../i18n/react";

export function Proposals({ m, onDone }: { m: MeetingDetail; onDone: (m: MeetingDetail) => void }) {
  const t = useT();
  const portfolioApi = useMeetingApi();
  const [ref, setRef] = useState("");
  // dopo l'aggiunta si dice se i membri sono stati avvisati e quanti.
  const [added, setAdded] = useState<string | null>(null);
  const add = useSingleSubmission({
    mutationFn: (key: string) => portfolioApi.addItem(m.id, key),
    onSuccess: (d) => {
      setRef("");
      setAdded(
        d.status === "convened"
          ? (d.notified ?? 0) > 0
            ? t("committee.agenda.addedNotified", { count: d.notified ?? 0 })
            : t("committee.agenda.addedNobody")
          : t("committee.agenda.addedLater"),
      );
      onDone(d);
    },
  });
  return (
    <div className="flex flex-col gap-2 pt-2">
      {m.proposals.length > 0 && (
        <>
          <span className="label text-muted">{t("work.governance.waitingDecision")}</span>
          <ul className="m-0 flex list-none flex-col p-0">
            {m.proposals.map((p) => (
              <li key={p.element_id} className="flex items-center gap-3 border-b border-hair py-1.5 text-[13px]">
                <span className="font-mono text-[12px] text-accent">{p.key}</span>
                <span className="min-w-0 flex-1 break-words">
                  {p.title}
                  {p.type && p.type !== "business_request" && (
                    <span className="ml-2 text-[11.5px] text-muted">{p.type_name}</span>
                  )}
                  {(p.fields ?? []).length > 0 && (
                    <span className="block text-[12px] text-muted">
                      {(p.fields ?? []).map((f) => `${f.name}: ${f.value}`).join(" · ")}
                    </span>
                  )}
                </span>
                {p.type === "business_request" || !p.type ? (
                  <span className="font-mono text-[12px] tabular">{moneyExact(p.amount_cents)}</span>
                ) : null}
                <button className="btn py-1" disabled={add.isPending} onClick={() => add.mutate(p.key)}>
                  {t("work.governance.add")}
                </button>
              </li>
            ))}
          </ul>
        </>
      )}
      <form
        className="flex min-w-0 flex-col gap-2 sm:flex-row"
        onSubmit={(e) => {
          e.preventDefault();
          if (ref.trim()) add.mutate(ref.trim());
        }}
      >
        {/* Il punto per nome: richieste e progetti, senza digitare la chiave. */}
        <EntitySelect
          kind="element"
          types={["business_request", "project"]}
          memory="punto-seduta"
          className="field max-w-sm"
          placeholder={t("selectors.seduta.cerca")}
          aria-label={t("selectors.seduta.punto")}
          value={ref}
          onChange={setRef}
          data-testid="punto-seduta"
        />
        <button className="btn shrink-0" disabled={add.isPending || !ref.trim()}>
          {t("work.governance.addItem")}
        </button>
      </form>
      {added && !add.error && (
        <p role="status" className="m-0 text-[13px] font-semibold text-ok" data-testid="punto-aggiunto">
          {added}
        </p>
      )}
      <ErrorNote error={add.error} />
    </div>
  );
}

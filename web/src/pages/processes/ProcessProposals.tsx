// Proposte di aggiornamento del processo di partenza (engine/proposals.go). I pacchetti di partenza hanno
// imparato a tornare indietro: le organizzazioni che esistono già lo ricevono come proposta, mai imposta.
// Chi può configurare il processo la vede sull'elemento che ne ha bisogno e la applica con un clic;
// gli altri sanno a chi chiederla. Come «Riprendi» nel percorso della richiesta (RequestPathVersions.tsx).
import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useT } from "../../i18n/react";
import { useStateName } from "../../lib/stateLabels";
import { backApi, type ProcessProposal } from "../../api/goBackApi";
import { ConfirmButton, MutError } from "../../components/adminUi";

export function ProcessProposals({ refKey, phase }: { refKey: string; phase: string }) {
  // La fase nella chiave: dopo un passaggio la proposta giusta è un'altra.
  const q = useQuery({
    queryKey: ["element", refKey, "proposte", phase],
    queryFn: () => backApi.proposals(refKey),
    retry: false,
  });
  const [done, setDone] = useState<{ p: ProcessProposal; version: number; moved: number }[]>([]);
  const list = q.data ?? [];
  if (list.length === 0 && done.length === 0) return null;
  return (
    <div className="flex max-w-3xl flex-col gap-2">
      {done.map((d) => (
        <Fatto key={d.p.key} {...d} />
      ))}
      {list
        .filter((p) => !done.some((d) => d.p.key === p.key))
        .map((p) => (
          <Proposta
            key={p.key}
            refKey={refKey}
            p={p}
            onDone={(version, moved) => setDone((x) => [...x, { p, version, moved }])}
          />
        ))}
    </div>
  );
}

function Fatto({ p, version, moved }: { p: ProcessProposal; version: number; moved: number }) {
  const t = useT();
  return (
    <div role="status" className="border-l-2 border-accent pl-3 text-[13px]" data-testid="proposta-fatta">
      {t("proposals.done", { label: p.label, process: p.process_name, version, count: moved })}
    </div>
  );
}

function Proposta({
  refKey,
  p,
  onDone,
}: {
  refKey: string;
  p: ProcessProposal;
  onDone: (version: number, moved: number) => void;
}) {
  const t = useT();
  const qc = useQueryClient();
  const stateName = useStateName();
  const apply = useMutation({
    mutationFn: () => backApi.applyProposal(refKey, p.key),
    onSuccess: (r) => {
      onDone(r.version, r.moved);
      void qc.invalidateQueries({ queryKey: ["element"] });
    },
  });
  const v = { process: p.process_name, label: p.label, to: stateName(p.to), phase: stateName(p.phase) };
  return (
    <div
      role="note"
      className="flex min-w-0 flex-col gap-1.5 border-l-2 border-flag pl-3 text-[13px]"
      data-testid={`proposta-${p.key}`}
    >
      <span className="font-semibold">{t(`proposals.${p.key}.title`, v)}</span>
      <span className="text-muted">{t(`proposals.${p.key}.body`, v)}</span>
      {p.can_enable ? (
        <>
          <span className="text-muted">{p.ready ? t("proposals.ready", v) : t("proposals.effect", v)}</span>
          <div>
            <ConfirmButton
              label={p.ready ? t("proposals.move") : t("proposals.apply")}
              confirm={p.ready ? t("proposals.moveConfirm", v) : t("proposals.applyConfirm", v)}
              pending={apply.isPending}
              onConfirm={() => apply.mutate()}
            />
          </div>
          <MutError errors={[apply.error]} />
        </>
      ) : (
        <span className="text-muted">
          {p.owners.length ? t("proposals.askOwner", { who: p.owners.join(", ") }) : t("proposals.ask")}
        </span>
      )}
    </div>
  );
}

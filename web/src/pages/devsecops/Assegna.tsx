// «Assegna» un rilievo o un intervento dai pannelli DevSecOps: team o persona, con la stessa chiamata
// dell'elenco delle vulnerabilità (POST /devsecops/vuln/bulk, azione «assign»).
import { useState, type ReactNode } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { tr } from "../../i18n/core";
import { Select } from "../../select";
import { useMe } from "../../shell";
import { ErrorNote } from "../../ui";
import { vulnApi } from "../../vulnApi";
import { Dialog } from "../work-ui";

type Esito = { changed: number; skipped: number; notes: string[]; reserved?: number };

/** Come canAct del server (vulnlife.go): chi lavora sugli elementi e chi fa sicurezza. */
export function usePuoAgire(): boolean {
  const perms = useMe().data?.active_tenant?.permissions ?? [];
  return ["*", "element.write", "devsecops.vuln", "tenant.admin"].some((p) => perms.includes(p));
}

export function AssegnaRilievo({
  id,
  ids,
  primary,
  altrimenti = null,
}: {
  id?: string;
  ids?: string[];
  primary?: boolean;
  altrimenti?: ReactNode;
}) {
  const qc = useQueryClient();
  const puo = usePuoAgire();
  const [open, setOpen] = useState(false);
  const [done, setDone] = useState<Esito | null>(null);
  if (!puo) return <>{altrimenti}</>;
  if (done)
    return (
      <span role="status" className="text-[13.5px]">
        {done.changed > 0 ? tr("pannelli.az.assegnata") : done.notes.join(" ") || tr("pannelli.az.non_assegnata")}
      </span>
    );
  return (
    <>
      <button
        type="button"
        className={`btn py-1.5 ${primary ? "btn-primary" : ""}`}
        onClick={() => setOpen(true)}
        data-testid="azione-assegna"
      >
        {tr("governance.vulnerabilities.assegna")}
      </button>
      {open && (
        <AssignDialog
          ids={ids ?? (id ? [id] : [])}
          onClose={() => setOpen(false)}
          onDone={(r) => {
            setOpen(false);
            setDone(r);
            qc.invalidateQueries({ queryKey: ["vuln"] });
            qc.invalidateQueries({ queryKey: ["pannelli"] });
          }}
        />
      )}
    </>
  );
}

export function AssignDialog({
  ids,
  onClose,
  onDone,
}: {
  ids: string[];
  onClose: () => void;
  onDone: (r: Esito) => void;
}) {
  const cfg = useQuery({ queryKey: ["vuln-config"], queryFn: vulnApi.config });
  const [team, setTeam] = useState("");
  const [who, setWho] = useState("");
  const m = useMutation({
    mutationFn: () => vulnApi.bulk({ ids, action: "assign", team, assignee: who }),
    onSuccess: onDone,
  });
  return (
    <Dialog title={tr("governance.vulnerabilities.assegna_n", { count: ids.length })} onClose={onClose}>
      <form
        className="flex flex-col gap-3 text-left text-[13.5px] whitespace-normal"
        onSubmit={(e) => {
          e.preventDefault();
          m.mutate();
        }}
      >
        <label className="flex flex-col gap-1">
          <span className="label">{tr("governance.requirements.team")}</span>
          <Select className="field" value={team} onChange={(e) => setTeam(e.target.value)}>
            <option value="">{tr("governance.vulnerabilities.non_cambiare")}</option>
            <option value="auto">
              {tr("governance.vulnerabilities.quello_proprietario_dell_applicazione_automatico")}
            </option>
            {cfg.data?.teams.map((t) => (
              <option key={t.id} value={t.id}>
                {t.name}
              </option>
            ))}
          </Select>
        </label>
        <label className="flex flex-col gap-1">
          <span className="label">{tr("governance.vulnerabilities.persona")}</span>
          <Select className="field" value={who} onChange={(e) => setWho(e.target.value)}>
            <option value="">{tr("governance.vulnerabilities.non_cambiare")}</option>
            {cfg.data?.members.map((t) => (
              <option key={t.id} value={t.id}>
                {t.name}
              </option>
            ))}
          </Select>
          <span className="text-[12px] text-muted">
            {tr("governance.vulnerabilities.una_vulnerabilita_aperta_a_cui")}
          </span>
        </label>
        <ErrorNote error={m.error} />
        <div className="flex gap-2">
          <button className="btn btn-primary" disabled={m.isPending || (!team && !who)}>
            {tr("governance.vulnerabilities.assegna_3")}
          </button>
          <button type="button" className="btn" onClick={onClose}>
            {tr("governance.compliance.annulla")}
          </button>
        </div>
      </form>
    </Dialog>
  );
}

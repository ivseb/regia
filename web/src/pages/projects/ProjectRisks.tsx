// Riquadro «Rischi» della Panoramica: i rischi del progetto e delle sue richieste, con il comando per
// collegarne uno che c'è, crearne uno nuovo (già legato al progetto) e toglierlo. Chi ha i permessi dei rischi
// fa tutto; il project manager collega ai propri progetti e toglie solo i collegamenti che ha messo lui.
import { useState } from "react";
import { Link } from "@tanstack/react-router";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useT } from "../../i18n/react";
import { EntitySelect } from "../../components/select";
import { riskApi } from "../../api/riskApi";
import { projectKeys, type ItemRef } from "../../api/projectsApi";
import { ErrorNote } from "../../components/ui";
import { useMe } from "../../shell";
import { ItemLink } from "./shared";
import { ConfirmStep } from "../../components/ConfirmStep";

/** Chi può collegare e togliere tutti i rischi: lo stesso permesso del server (`risk.admin`, o l'amministratore). */
export function useCanManageRisks(): boolean {
  const perms = useMe().data?.active_tenant?.permissions ?? [];
  return perms.includes("*") || perms.includes("tenant.admin") || perms.includes("risk.admin");
}

/** «Collega un rischio che c'è» (ricerca) e «Nuovo rischio» (porta alla creazione con il progetto già scelto). */
export function RiskAdd({ refKey }: { refKey: string }) {
  const t = useT();
  // «Nuovo rischio» solo a chi può segnalarne uno (gli stessi permessi della pagina Rischi).
  const perms = useMe().data?.active_tenant?.permissions ?? [];
  const canCreate = ["*", "tenant.admin", "risk.admin", "element.write", "risk.report"].some((p) => perms.includes(p));
  const qc = useQueryClient();
  const [open, setOpen] = useState(false);
  const [pick, setPick] = useState("");
  const link = useMutation({
    mutationFn: (risk: string) => riskApi.linkRisk(risk, refKey),
    onSuccess: async () => {
      setPick("");
      setOpen(false);
      await qc.invalidateQueries({ queryKey: projectKeys.overview(refKey) });
      // Collegato a una parte del progetto: si aggiorna il suo cruscotto.
      await qc.invalidateQueries({ queryKey: ["plan-item-part-board"] });
    },
  });
  return (
    <div className="flex flex-col gap-2" data-testid="rischi-aggiungi">
      <div className="flex flex-wrap items-center gap-2">
        <button
          type="button"
          className="btn touch-44"
          aria-expanded={open}
          onClick={() => setOpen((v) => !v)}
          data-testid="rischi-collega"
        >
          {t("projects.manageables.risk.link")}
        </button>
        {canCreate && (
          <Link
            to="/risks"
            search={{ tab: "risks", report: true, element: refKey }}
            className="btn touch-44 no-underline"
            data-testid="rischi-nuovo"
          >
            {t("projects.manageables.risk.new")}
          </Link>
        )}
      </div>
      {open && (
        <form
          className="flex flex-wrap items-end gap-2"
          onSubmit={(e) => {
            e.preventDefault();
            if (pick) link.mutate(pick);
          }}
        >
          <EntitySelect
            kind="risk"
            className="field max-w-sm"
            aria-label={t("projects.manageables.risk.search")}
            placeholder={t("projects.manageables.risk.search")}
            value={pick}
            onChange={setPick}
            data-testid="rischi-cerca"
          />
          <button className="btn btn-primary touch-44" disabled={!pick || link.isPending}>
            {t("projects.manageables.risk.attach")}
          </button>
        </form>
      )}
      <ErrorNote error={link.error} />
    </div>
  );
}

/** Contenuto del riquadro quando ci sono rischi (o quando è vuoto ma chi guarda può aggiungerne). */
export function RisksList({
  refKey,
  risks,
  canManage,
  canLink,
}: {
  refKey: string;
  risks: ItemRef[];
  canManage: boolean;
  canLink: boolean;
}) {
  const t = useT();
  const qc = useQueryClient();
  const unlink = useMutation({
    mutationFn: (r: ItemRef) => riskApi.unlinkRisk(r.key, r.via || refKey),
    onSuccess: () => qc.invalidateQueries({ queryKey: projectKeys.overview(refKey) }),
  });
  return (
    <div className="flex flex-col gap-2">
      {risks.length > 0 && (
        <ul className="m-0 list-none p-0">
          {risks.map((r) => (
            <li key={r.id} className="flex flex-wrap items-center justify-between gap-2 border-b border-hair py-1">
              <ItemLink itemKey={r.key} title={r.title} noAccess={r.no_access} />
              {(canManage || (canLink && r.own_link)) && (
                <ConfirmStep
                  primary={false}
                  label={t("projects.manageables.risk.remove")}
                  question={t(
                    r.via && r.via !== refKey
                      ? "projects.manageables.risk.removeAskRequest"
                      : "projects.manageables.risk.removeAsk",
                    { key: r.key, via: r.via ?? refKey },
                  )}
                  confirmLabel={t("projects.manageables.risk.removeYes")}
                  onConfirm={() => unlink.mutate(r)}
                  disabled={unlink.isPending}
                  testId={`rischio-togli-${r.key}`}
                />
              )}
            </li>
          ))}
        </ul>
      )}
      <ErrorNote error={unlink.error} />
      {canLink && <RiskAdd refKey={refKey} />}
    </div>
  );
}

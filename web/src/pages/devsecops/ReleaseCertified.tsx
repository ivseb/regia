// La certificazione di un rilascio: per quali versioni vale, quali non copre più, e il pulsante per certificarne una.
import { useNavigate } from "@tanstack/react-router";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { tr } from "../../i18n/core";
import { panelsApi, type Componente, type Rilascio } from "../../api/panelsApi";
import { ErrorNote } from "../../components/ui";
import { giorno } from "./parts";
import { few } from "./releaseWords";

export function CertifyVersion({ c }: { c: Componente }) {
  const qc = useQueryClient();
  const navigate = useNavigate();
  const m = useMutation({
    mutationFn: () => panelsApi.certify(c.release_id),
    onSuccess: (r) => {
      qc.invalidateQueries({ queryKey: ["pannelli"] });
      const numero = (r as { change?: { number?: string } }).change?.number;
      if (numero) navigate({ to: "/change/$number/certification", params: { number: numero } });
    },
  });
  return (
    <span className="flex flex-col items-start gap-1">
      <button
        type="button"
        className="btn py-1.5"
        disabled={m.isPending}
        onClick={() => m.mutate()}
        data-testid="certifica-versione"
      >
        {tr("panels.rel.certify", { service: c.service, version: c.to })}
      </button>
      <ErrorNote error={m.error} />
    </span>
  );
}

/** «Certificato il 10 dicembre per sinistri-api 4.12.0»: vale per quelle versioni; se oggi ce ne sono altre lo dice. */
export function Certified({ g }: { g: Rilascio }) {
  const versioni = (g.certified ?? []).map((x) => (x.planned ? x.version : `${x.service} ${x.version}`));
  const stale = g.cert_stale ?? [];
  const by = g.certified_by ? tr("panels.rel.certified_by", { by: g.certified_by }) : "";
  return (
    <div className="flex flex-col gap-0.5" data-testid="rilascio-certificato">
      <p className={`m-0 font-semibold ${stale.length ? "" : "text-ok"}`}>
        {versioni.length
          ? tr("panels.rel.certified_for", { day: giorno(g.certified_at), by, versions: few(versioni) })
          : tr("panels.rel.certificate", { day: giorno(g.certified_at), by })}
      </p>
      {stale.length > 0 && (
        <p className="m-0 text-flag">{tr("panels.rel.certificate_does_not_cover", { names: few(stale) })}</p>
      )}
    </div>
  );
}

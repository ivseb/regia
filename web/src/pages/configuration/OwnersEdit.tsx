// Il riquadro «Lo gestisce» in modifica, per chi amministra: toglie un responsabile dell'oggetto o ne aggiunge uno,
// senza lasciare la scheda in cui si configura. Gli incarichi sono quelli della persona: li scrive il server.
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { ownersApi, type ConfigArea, type ConfigKind, type ConfigOwner } from "../../api/ownersApi";
import { useT } from "../../i18n/react";
import { ConfirmButton, MutError } from "../../components/adminUi";
import { OwnerAddForm } from "./OwnersAddForm";
import { ownerText } from "../../components/OwnersUi";

export function OwnerEditor({
  area,
  kind,
  objectKey,
  owners,
}: {
  area: ConfigArea;
  kind: ConfigKind;
  objectKey: string;
  owners: ConfigOwner[];
}) {
  const t = useT();
  const qc = useQueryClient();
  const refresh = () => {
    void qc.invalidateQueries({ queryKey: ["config-owners"] });
    void qc.invalidateQueries({ queryKey: ["me"] });
  };
  const remove = useMutation({ mutationFn: (id: string) => ownersApi.remove(id), onSuccess: refresh });
  return (
    <div className="flex flex-col gap-3 border border-hair p-3" data-testid="lo-gestisce-modifica">
      <ul className="m-0 flex list-none flex-col p-0">
        {owners
          .filter((o) => !o.implicit)
          .map((o) => (
            <li key={o.id} className="flex flex-wrap items-center gap-x-3 gap-y-1 py-1">
              <span className="min-w-0 flex-1 [overflow-wrap:anywhere]">
                {ownerText(t, o)}
                {o.kind === "" && <span className="ml-2 text-[12px] text-muted">{t("owners.whole")}</span>}
              </span>
              <ConfirmButton
                label={t("owners.remove")}
                confirm={t("owners.removeConfirm")}
                danger
                pending={remove.isPending}
                title={t("owners.remove.aria", { name: o.group ?? o.member ?? o.unit ?? "", what: objectKey })}
                onConfirm={() => remove.mutate(o.id)}
              />
            </li>
          ))}
      </ul>
      <MutError errors={[remove.error]} />
      <OwnerAddForm area={area} fixed={{ kind, key: objectKey }} onAdded={refresh} />
    </div>
  );
}

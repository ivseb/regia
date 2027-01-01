// «Archivia» un'unità: prima si vede che cosa contiene. Se ha unità attive sotto il server la rifiuta, quindi al posto
// della conferma si dice quali sono.
import { useQuery } from "@tanstack/react-query";
import { orgApi, type OrgUnitNode } from "../../api";
import { ConfirmStep } from "../../components/ConfirmStep";
import { ErrorNote } from "../../components/ui";
import { useT } from "../../i18n/react";
import { mny, useCurrency } from "../budget/budget-ui";
import { archiveBlock, archiveUnitEffects } from "./unitEffects";

export function ArchiveUnit({
  unit,
  pending,
  onArchive,
}: {
  unit: OrgUnitNode;
  pending: boolean;
  onArchive: () => void;
}) {
  const t = useT();
  const currency = useCurrency();
  // Sotto la chiave «org» si rilegge a ogni modifica dell'organigramma.
  const contents = useQuery({
    queryKey: ["org", "contents", unit.id],
    queryFn: () => orgApi.contents(unit.id),
    staleTime: 0,
  });
  const block = contents.data ? archiveBlock(contents.data) : "";
  if (block)
    return (
      <p className="m-0 basis-full text-[13px] text-muted" data-testid="unita-archivia-no">
        {block}
      </p>
    );
  return (
    <>
      <ConfirmStep
        label={t("budget.org.archive")}
        question={t("organization.unitEffects.archive.question", { name: unit.name })}
        confirmLabel={t("budget.org.archive")}
        effects={contents.data ? archiveUnitEffects(unit, contents.data, (c) => mny(c, currency)) : []}
        disabled={pending || !contents.data}
        primary={false}
        className="min-h-11"
        onConfirm={onArchive}
        testId="unita-archivia"
      />
      <ErrorNote error={contents.error} />
    </>
  );
}

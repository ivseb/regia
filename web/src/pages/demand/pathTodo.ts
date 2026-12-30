// Che cosa c'è da fare su una richiesta, a parole: uguale nella sua pagina e nella vista breve.
import type { PcTodo } from "../../api/requestPathApi";
import { lookup } from "../../i18n/core";
import type { useT } from "../../i18n/react";

export function todoText(t: ReturnType<typeof useT>, d: PcTodo): string {
  const anon = !d.who && (d.kind === "wait_review" || d.kind === "wait_team") ? "Anon" : "";
  if (d.kind === "unblock" && d.missing?.length)
    return t("path.richiesta.todo.unblockMissing", { detail: d.detail ?? "", what: d.missing.join(", ") });
  return (
    lookup(`path.richiesta.todo.${d.kind}${anon}`, {
      detail: d.detail ?? "",
      who: d.who ?? "",
      key: d.key ?? "",
      count: d.count ?? 0,
    }) ?? t("path.richiesta.todo.nothing")
  );
}

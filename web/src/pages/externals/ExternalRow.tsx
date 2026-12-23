// La riga di un servizio esterno: che cos'è, che cosa fare, che dati vede, chi lo usa.
import { useState } from "react";
import { Link } from "@tanstack/react-router";
import { useT } from "../../i18n/react";
import type { External } from "../../api/externalsApi";
import { asking, canWriteAway } from "../../lib/externals";
import { EditDialog } from "./EditDialog";
import { StepDialog } from "./StepDialog";
import { dataText, followText, gapsText, usedText, wayText } from "./words";

export function ExternalRow({ x, manages, registry }: { x: External; manages: boolean; registry: boolean }) {
  const t = useT();
  const follow = followText(x);
  const known = x.state !== "new";
  return (
    <li
      data-testid={`external-${x.name}`}
      className="grid grid-cols-1 gap-x-6 gap-y-2 border-t border-hair py-3 first:border-t-0 md:grid-cols-[minmax(0,1.2fr)_minmax(0,1.5fr)_minmax(0,1.2fr)_12.5rem]"
    >
      <span className="min-w-0 [overflow-wrap:anywhere]">
        <Link to="/external-services/$id" params={{ id: x.id }} className="nome font-bold">
          {x.name}
        </Link>
        {(x.purpose || x.provider) && (
          <span className="block text-[13px]">{x.purpose || t("externals.by", { name: x.provider })}</span>
        )}
        <span className="block text-[12.5px] text-muted">
          {wayText(x)}
          {known && x.owner && `. ${t("externals.owner", { name: x.owner })}`}
        </span>
      </span>
      <span className="min-w-0 [overflow-wrap:anywhere]">
        {x.state === "new" && <b>{t("externals.todo.describe")}</b>}
        {x.state === "fix" && <b>{gapsText(x)}</b>}
        {x.state === "ok" && <span>{t("externals.fine")}</span>}
        {x.state === "ours" && <span>{t("externals.oursNote")}</span>}
        {follow && <span className="block text-[13px] text-muted">{follow}</span>}
      </span>
      <span className="min-w-0 text-[13.5px] [overflow-wrap:anywhere]">
        <span className="block">{t("externals.used.by", { list: usedText(x) })}</span>
        {known && x.state !== "ours" && <span className="block text-muted">{dataText(x)}</span>}
      </span>
      <Main x={x} manages={manages} registry={registry} />
    </li>
  );
}

/** Il passo che serve adesso, uno solo; gli altri stanno nel dettaglio. */
function Main({ x, manages, registry }: { x: External; manages: boolean; registry: boolean }) {
  const t = useT();
  const [open, setOpen] = useState<"" | "edit" | "ask">("");
  const waiting = x.state === "new" || x.state === "fix";
  // Se qualcun altro lo sta già completando, la riga dice chi: il pulsante non serve.
  const busy = asking(x) && !x.ask?.to_you;
  const ask = manages && waiting && !busy && !!x.owner_id && canWriteAway(x) && !x.yours;
  const edit = x.edits && !busy && (x.state === "new" || (x.state === "fix" && canWriteAway(x)));
  return (
    <span className="flex flex-wrap items-start gap-2 md:justify-end">
      {ask ? (
        <button type="button" className="btn" onClick={() => setOpen("ask")}>
          {t("externals.step.ask.owner")}
        </button>
      ) : edit ? (
        <button type="button" className="btn" onClick={() => setOpen("edit")}>
          {t(x.state === "new" ? "externals.todo.describeDo" : "externals.todo.complete")}
        </button>
      ) : x.edits && !busy && x.state === "fix" ? (
        <Link to="/external-services/$id" params={{ id: x.id }} className="btn no-underline">
          {t("externals.todo.decide")}
        </Link>
      ) : null}
      {open === "edit" && <EditDialog x={x} registry={registry} onClose={() => setOpen("")} />}
      {open === "ask" && <StepDialog x={x} step="ask" onClose={() => setOpen("")} />}
    </span>
  );
}

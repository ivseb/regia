// Un servizio esterno (/external-services/$id): che cosa fare, che cosa sappiamo, chi lo usa.
import { useState, type ReactNode } from "react";
import { Link } from "@tanstack/react-router";
import { ErrorNote, Loading } from "../../components/ui";
import { useT } from "../../i18n/react";
import type { External, Externals } from "../../api/externalsApi";
import { asking, canAccept, canWriteAway, openGaps } from "../../lib/externals";
import { Sezione, giorno } from "../devsecops/parts";
import { useExternals } from "./data";
import { EditDialog } from "./EditDialog";
import { Frame } from "./Frame";
import { StepDialog, type Step } from "./StepDialog";
import { UsedBy } from "./UsedBy";
import { agreementText, dataText, followText } from "./words";

export function ExternalPage({ id }: { id: string }) {
  const t = useT();
  const q = useExternals();
  // Dopo un'unione questo servizio non c'è più: si passa a quello che resta.
  const [moved, setMoved] = useState("");
  const x = q.data?.items.find((i) => i.id === (moved || id));
  return (
    <Frame
      title={x?.name ?? t("externals.title")}
      actions={
        <Link to="/external-services" className="btn btn-quiet no-underline">
          {t("externals.all")}
        </Link>
      }
    >
      <ErrorNote error={q.error} />
      {q.isPending && <Loading rows={6} />}
      {q.data && !x && <p className="m-0">{t("externals.missing")}</p>}
      {q.data && x && <Detail x={x} f={q.data} onMoved={setMoved} />}
    </Frame>
  );
}

function Detail({ x, f, onMoved }: { x: External; f: Externals; onMoved: (id: string) => void }) {
  const t = useT();
  const [open, setOpen] = useState<"" | "edit" | Step>("");
  return (
    <>
      <p className="m-0 max-w-[80ch] text-[17px]">
        {x.purpose && <b>{x.purpose}. </b>}
        {t(`externals.wayLong.${x.way || "unknown"}`)}
        {x.provider && `. ${t("externals.by", { name: x.provider })}`}.
      </p>
      <Todo x={x} manages={f.manages} open={setOpen} />
      <Known x={x} onEdit={() => setOpen("edit")} />
      <UsedBy x={x} manages={f.manages} />
      <History x={x} open={setOpen} />
      {open === "edit" && <EditDialog x={x} registry={f.registry} onClose={() => setOpen("")} />}
      {open !== "" && open !== "edit" && (
        <StepDialog x={x} step={open} onClose={() => setOpen("")} onDone={(s) => s.id !== x.id && onMoved(s.id)} />
      )}
    </>
  );
}

type Opener = (what: "edit" | Step) => void;

/** Ogni cosa che manca con il perché conta, e sotto ciò che si può fare. */
function Todo({ x, manages, open }: { x: External; manages: boolean; open: Opener }) {
  const t = useT();
  const follow = followText(x);
  const gaps = openGaps(x);
  const waiting = x.state === "new" || x.state === "fix";
  const buttons: ReactNode[] = [];
  const button = (key: "edit" | Step, label: string, main?: boolean) =>
    buttons.push(
      <button key={key} type="button" className={`btn ${main ? "btn-primary" : ""}`} onClick={() => open(key)}>
        {label}
      </button>,
    );
  if (x.edits && x.state === "new") button("edit", t("externals.todo.describeDo"), true);
  if (x.edits && x.state === "fix" && canWriteAway(x)) button("edit", t("externals.todo.complete"), true);
  if (manages && waiting && !gaps.includes("back"))
    button("ask", t(asking(x) ? "externals.step.ask.again" : "externals.step.ask.open"));
  if (x.edits && gaps.includes("back")) button("restore", t("externals.step.restore.open"), true);
  if (manages && x.state === "fix" && canAccept(x)) button("accept", t("externals.step.accept.open"));
  if (x.edits && x.state === "new") {
    button("merge", t("externals.step.merge.open"));
    if (x.addresses.length > 0) button("ours", t("externals.step.ours.open"));
  }
  return (
    <Sezione title={t(waiting ? "externals.d.todo" : "externals.d.state")} testid="external-todo">
      {x.state === "new" && <p className="mt-3 mb-0 max-w-[80ch]">{t("externals.todo.describeWhy")}</p>}
      {gaps.length > 0 && (
        <ul className="m-0 mt-1 list-none p-0">
          {gaps.map((g) => (
            <li key={g} className="border-b border-hair py-2.5">
              <b>{t(`externals.gap.${g}`)}</b>
              <span className="block max-w-[80ch] text-[13.5px] text-muted">{t(`externals.gapWhy.${g}`)}</span>
            </li>
          ))}
        </ul>
      )}
      {x.state === "ok" && <p className="mt-3 mb-0">{t("externals.fine")}</p>}
      {x.state === "ours" && <p className="mt-3 mb-0">{t("externals.oursNote")}</p>}
      {follow && <p className="mt-3 mb-0">{follow}</p>}
      {asking(x) && x.ask?.message && <p className="m-0 text-muted">«{x.ask.message}»</p>}
      {buttons.length > 0 && <div className="mt-4 flex flex-wrap gap-2">{buttons}</div>}
    </Sezione>
  );
}

function Known({ x, onEdit }: { x: External; onEdit: () => void }) {
  const t = useT();
  if (x.state === "new" || x.state === "ours") return x.addresses.length > 0 ? <Addresses x={x} /> : null;
  const a = x.agreement;
  const rows: [string, ReactNode][] = [
    [t("externals.edit.level"), dataText(x)],
    [t("externals.edit.owner"), x.owner || t("externals.edit.nobody")],
    [
      t("externals.edit.deal"),
      <>
        {agreementText(x)}
        {a.provider_id && (
          <span className="block text-[13px] text-muted">
            {t(a.from_registry ? "externals.deal.registry" : "externals.deal.registryEmpty")}{" "}
            <Link to="/risks" search={{ tab: "providers" }}>
              {a.provider}
            </Link>
          </span>
        )}
      </>,
    ],
    [t("externals.edit.people"), x.people],
    [t("externals.edit.addresses"), x.addresses.join(", ")],
  ];
  return (
    <Sezione title={t("externals.d.known")} testid="external-known">
      <dl className="m-0 mt-3 grid grid-cols-1 gap-x-6 gap-y-3 sm:grid-cols-2 lg:grid-cols-3">
        {rows
          .filter(([, v]) => v)
          .map(([k, v]) => (
            <div key={k} className="min-w-0 border-b border-hair pb-2">
              <dt className="text-[12.5px] text-muted">{k}</dt>
              <dd className="m-0 min-w-0 [overflow-wrap:anywhere]">{v}</dd>
            </div>
          ))}
      </dl>
      {x.accepted?.text && (
        <p className="mt-3 mb-0 max-w-[80ch] text-[13.5px]">
          {t("externals.accepted", {
            list: x.gaps
              .filter((g) => g.accepted)
              .map((g) => t(`externals.gap.${g.code}`))
              .join(" "),
            by: x.accepted.by,
            day: giorno(x.accepted.at),
          })}{" "}
          «{x.accepted.text}»
        </p>
      )}
      {x.edits && (
        <button type="button" className="btn mt-3 self-start" onClick={onEdit}>
          {t("externals.d.edit")}
        </button>
      )}
    </Sezione>
  );
}

function Addresses({ x }: { x: External }) {
  const t = useT();
  return (
    <p className="m-0">
      {t("externals.edit.addresses")}: <span className="font-mono text-[13.5px]">{x.addresses.join(", ")}</span>
    </p>
  );
}

/** Toglierlo e riprenderlo: in fondo, perché capita di rado. */
function History({ x, open }: { x: External; open: Opener }) {
  const t = useT();
  const gone = x.state === "retired" || x.state === "ours";
  const back = openGaps(x).includes("back");
  if (x.state === "new" || (!x.edits && !gone && !back)) return null;
  return (
    <div className="flex flex-col items-start gap-2 border-t border-hair pt-4">
      {(gone || back) && x.status && (
        <p className="m-0 text-[13.5px] text-muted">
          {t(x.state === "ours" ? "externals.oursBy" : "externals.retired.by", {
            by: x.status.by,
            day: giorno(x.status.at),
          })}
          {x.status.text && ` «${x.status.text}»`}
        </p>
      )}
      {x.edits && gone && (
        <button type="button" className="btn" onClick={() => open("restore")}>
          {t(x.state === "ours" ? "externals.step.restore.notOurs" : "externals.step.restore.open")}
        </button>
      )}
      {x.edits && !gone && (
        <span className="flex flex-wrap gap-2">
          <button type="button" className="btn" onClick={() => open("retire")}>
            {t(back ? "externals.step.retire.again" : "externals.step.retire.open")}
          </button>
          <button type="button" className="btn" onClick={() => open("merge")}>
            {t("externals.step.merge.open")}
          </button>
        </span>
      )}
    </div>
  );
}

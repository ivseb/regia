import { useN } from "./notebook";
import type { Desk } from "./model";

/** La prima volta: da dove cominciare, con il modo più veloce davanti agli altri. */
export function Begin({ d }: { d: Desk }) {
  const t = useN();
  return (
    <section className="ds-focus ds-stack" data-testid="discovery-begin">
      <h2>{t("begin")}</h2>
      <p>{t(d.view.assistant.can_read ? "begin.hint" : "begin.hintNoAi")}</p>
      <div className="ds-flex">
        <button type="button" className="btn btn-primary" onClick={() => d.add({ kind: "file" })}>
          {t("begin.files")}
        </button>
        <button type="button" className="btn" onClick={() => d.add({ kind: "text" })}>
          {t("add.text")}
        </button>
        <button type="button" className="btn" onClick={() => d.add({ kind: "meeting" })}>
          {t("add.meeting")}
        </button>
      </div>
    </section>
  );
}

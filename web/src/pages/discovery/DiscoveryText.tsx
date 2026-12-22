import { Markdown } from "../../components/markdown";

// Il testo resta modificabile nel formato originale. Le citazioni interattive
// vengono costruite separatamente dai riferimenti autorizzati del server.
export function DiscoveryText({ text }: { text: string }) {
  return (
    <div className="min-w-0 [overflow-wrap:anywhere]" data-testid="discovery-text">
      <Markdown text={text} links={false} />
    </div>
  );
}

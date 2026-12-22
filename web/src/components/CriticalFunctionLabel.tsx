// Etichetta delle applicazioni con funzione critica: «DORA» se la norma vale per l'organizzazione,
// altrimenti «Funzione critica» (web/src/lib/regulations.ts).
import { useRegulations } from "../lib/regulations";

export function CriticalFunctionLabel({ className = "", title }: { className?: string; title?: string }) {
  const norme = useRegulations();
  return (
    <span className={`border border-flag px-1 text-[10.5px] font-semibold text-flag ${className}`} title={title}>
      {norme.criticalLabel()}
    </span>
  );
}

// Etichetta delle applicazioni con funzione critica: «DORA» se la norma vale per l'organizzazione,
// altrimenti «Funzione critica» (web/src/norme.ts).
import { useNorme } from "./norme";

export function EtichettaCritica({ className = "", title }: { className?: string; title?: string }) {
  const norme = useNorme();
  return (
    <span className={`border border-flag px-1 text-[10.5px] font-semibold text-flag ${className}`} title={title}>
      {norme.etichettaCritica()}
    </span>
  );
}

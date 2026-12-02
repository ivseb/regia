// Errori della modifica dell'applicazione e dei tipi di dati (verifica di usabilità, B2 e G32).
import type { Source } from "../types";

export default {
  "errors.validation.architecture.data_kind": "«{value}» non è un tipo di dati previsto: scegli tra personali, particolari, giudiziari, finanziari, credenziali, nessuno.",
  "errors.validation.architecture.data_none_alone": "«Nessuno di questi» non va insieme agli altri tipi di dati.",
  "errors.validation.architecture.data_company_only": "«Solo dati aziendali» precisa i dati finanziari o le credenziali: scegline almeno uno.",
  "errors.validation.architecture.name_ambiguous": "Più applicazioni si chiamano «{name}»: indica il codice nella riga.",
} satisfies Source;

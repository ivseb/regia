import { createContext } from "react";

// The shell hosts a local assistant. Page data and draft callbacks stay with
// the authorised page. Closing the panel unmounts the local conversation.
export const AssistantScope = createContext<{
  register: (key: string) => void;
  host: HTMLDivElement | null;
  open: () => void;
  close: () => void;
  /** Apre la chat generale su questi elementi (chiavi o identificativi). */
  discuss: (items: string[]) => void;
} | null>(null);

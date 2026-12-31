import { createContext } from "svelte";
import type { SetupStatus } from "./api/types.gen";

// The banner, Status and Players use the same setup information as Settings.
export const [getReconnect, setReconnect] = createContext<{
  readonly setup: SetupStatus | null;
  refresh: () => void;
}>();

export interface SetupSession {
  accessible: boolean;
  account: string;
  loading: boolean;
  studio: string;
  setup: SetupStatus | null;
  showingAccount: boolean;
}

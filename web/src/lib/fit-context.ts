// How a chapter asks the chapters section to cut its file: the section owns the files
// waiting to be looked over, and a chapter deep inside it only says which file and which
// chapter the new ones replace.
export const FIT = Symbol("builder-fit");

export interface FitContext {
  /** Whether this server can cut a file at all. */
  offered(): boolean;
  /** Keeps file in Studio files and offers to cut it in place of the chapter with that key. */
  cut(file: File, replaces: number): void;
}

// Puts a connected title's details into the draft: its title and description as text,
// and its cover as the card's own cover, blended into the card and kept here.
import type { ServiceItem, TitleCover } from "./api/types.gen";
import { BuilderError } from "./builder";
import { errorLabel } from "./builder-labels";
import { FIRST_BACKGROUND } from "./cover-editor.svelte";
import { firstLayer } from "./cover-layers";
import { keepCover, readSource } from "./cover-store";
import { m } from "./paraglide/messages.js";
import type { CardDetails } from "./service-details";
import { keepFile } from "./studio-media";

const TITLES_MAX = 30; // the server's limit
const DESCRIPTION_MAX = 4000; // the server's limit, in characters

// DetailsHost is the draft the details go into.
export interface DetailsHost {
  title: string;
  description: string;
  cover: string;
  readonly limits: { title_max: number };
  changed(): void;
}

export class DraftDetails {
  busy = $state(false); // the title's cover is on its way; the card waits for it
  error = $state(""); // why the title's cover could not be used
  titles = $state<TitleCover[]>([]); // covers of the connected titles on the card, offered for its own
  image = $state(""); // shows the card's own cover, "" when it has none
  #visit = 0;

  constructor(readonly host: DetailsHost) {}

  async use(details: CardDetails, item: ServiceItem): Promise<void> {
    if (details.title) {
      this.host.title = cut(details.title, this.host.limits.title_max);
      this.host.changed();
    }
    await Promise.all([
      this.#describe(details.description),
      details.cover ? this.#cover(details.cover, item.title) : undefined,
    ]);
  }

  // added remembers the cover of a connected title that went onto the card.
  added(item: ServiceItem): void {
    if (
      !item.cover_url ||
      this.titles.length >= TITLES_MAX ||
      this.titles.some((known) => known.image === item.cover_url)
    )
      return;
    this.titles.push({ title: cut(item.title, 500), image: item.cover_url });
    this.host.changed();
  }

  // forget drops a cover still on its way, once the parent chose another or left the draft.
  forget(): void {
    this.#visit++;
    this.busy = false;
    this.error = "";
  }

  // made notes the picture of a cover the parent made themselves.
  made(image: string): void {
    this.forget();
    this.image = image;
  }

  // #describe waits for the description; words the parent typed meanwhile stay.
  async #describe(text: Promise<string> | undefined): Promise<void> {
    if (!text) return;
    const before = this.host.description,
      description = cut(await text.catch(() => ""), DESCRIPTION_MAX);
    if (!description || this.host.description !== before) return;
    this.host.description = description;
    this.host.changed();
  }

  async #cover(url: string, title: string): Promise<void> {
    const mine = ++this.#visit;
    this.busy = true;
    this.error = "";
    try {
      const response = await fetch(url, { credentials: "same-origin" });
      if (!response.ok) throw new BuilderError("request_failed");
      const blob = await response.blob(),
        source = await readSource(blob);
      const kept = await keepCover({
        layers: [firstLayer(source)],
        background: FIRST_BACKGROUND,
        texts: [],
        mark: undefined,
      });
      if (mine !== this.#visit) return;
      this.host.cover = kept.cover;
      this.image = kept.image;
      this.host.changed();
      void keepFile(blob, "cover", title); // Your files, when they are on
    } catch (e) {
      if (mine === this.#visit)
        this.error =
          e instanceof BuilderError && e.code !== "request_failed"
            ? errorLabel(e.code)
            : m.builder_cover_service_failed();
    } finally {
      if (mine === this.#visit) this.busy = false;
    }
  }
}

function cut(text: string, max: number): string {
  return [...text].slice(0, max).join("");
}

// One open MYO draft. The page is the source of truth while it is open: every change
// is saved after a short pause, and the server's answer only brings the new revision, the
// plan and the problems. Uploads are the UploadQueue's work.
import type {
  BuilderAudio,
  BuilderDraftView,
  BuilderIcon,
  BuilderLibraryCard,
  BuilderLibraryTrack,
  BuilderLimits,
  BuilderWebIconCheck,
  Draft,
  Item,
} from "./api/types.gen";
import { trackItem } from "./builder-library";
import { BuilderError, createDraft, fileStem, saveDraft } from "./builder";
import { setRowWebIcon, verifyStreamRow, verifyWebIconRow } from "./builder-session-checks";
import { UploadQueue } from "./builder-uploads.svelte";
import { DraftDetails } from "./builder-details.svelte";
import {
  addCopied,
  CopyQueue,
  progress,
  type CopiedTitle,
  type CopyProgress,
} from "./builder-copies.svelte";
import {
  addTrackFiles,
  addTrackStream,
  canAddTracks,
  chapterOf,
  moveTrack,
  removeTrack,
  chapterTrack,
  streamOf,
  type Row,
  type TrackHost,
} from "./builder-tracks";
import { isWebAddress } from "./icon-picker";
import { AddressError, expand, fromAddress, type Picked } from "./picked";
import type { PickedStream } from "./service-picker";

const SAVE_DELAY = 800;
const CHECK_DELAY = 900;

export type { Row };

export class BuilderSession {
  id = $state(0);
  revision = $state(0);
  title = $state("");
  description = $state("");
  cover = $state(""); // a ready-made cover's name, one kept here, "" for random (new) or unchanged (edit)
  loudnorm = $state(false);
  rows = $state<Row[]>([]);
  view = $state<BuilderDraftView | null>(null);
  saveError = $state("");
  // iconImages are the images of icons picked since the last save, by reference; the draft
  // view lists the rest.
  iconImages = $state<Record<string, string>>({});
  // details takes the title, description and cover of a connected title.
  readonly details = new DraftDetails(this);
  autoAdd = $state(false); // the server adds a new card once its audio is ready
  #nextKey = 1;
  #timer: ReturnType<typeof setTimeout> | undefined;
  #saving: Promise<void> = Promise.resolve();
  #closed = false;
  #uploads = new UploadQueue({
    rows: () => this.#all(),
    changed: () => this.changed(),
    loudnorm: () => this.loudnorm,
  });
  #copies = new CopyQueue({ rows: () => this.#all(), changed: () => this.changed() });

  // numerals are Yoto's numeral icons: a chapter with no icon shows its number.
  constructor(
    readonly limits: BuilderLimits,
    view?: BuilderDraftView,
    readonly numerals: readonly BuilderIcon[] = [],
  ) {
    if (!view) return;
    this.#adopt(view);
    this.title = view.draft.title;
    this.description = view.draft.description ?? "";
    this.cover = view.draft.cover ?? "";
    this.details.image = view.cover_image;
    this.details.titles = view.draft.title_covers ?? [];
    this.loudnorm = view.draft.loudnorm;
    this.autoAdd = view.draft.auto_add === true && view.edit_card_id === "";
    this.rows = view.draft.items.map((item) => this.#row(item));
    for (const row of this.rows)
      row.tracks = (row.item.tracks ?? []).map((_, i) => this.#row(chapterTrack(row, i)));
    for (const row of this.#all()) {
      if (row.item.upload && !row.item.audio)
        this.#uploads.follow(row.key, row.item.upload, row.item.title);
      if (row.item.stream?.url) void this.checkStream(row.key, false);
      if (row.item.web_icon) void this.checkWebIcon(row.key, false);
    }
    this.#copies.followAll();
  }

  get uploading(): boolean {
    return this.#uploads.uploading;
  }

  // copying counts the pieces copied from connected services; addCopied starts copying a
  // title and adds its chapters, or a chapter's tracks given its key.
  get copying(): CopyProgress {
    return progress(this.#all());
  }
  async addCopied(title: CopiedTitle, key?: number): Promise<boolean> {
    const added = await addCopied(this.#tracks, title, key);
    this.#copies.followAll();
    return added;
  }

  // editing is the published card this draft edits, or "" for a new card.
  get editing(): string {
    return this.view?.edit_card_id ?? "";
  }

  // ready is whether the cards can be made now: saved, nothing uploading and no problem.
  get ready(): boolean {
    return (
      this.id !== 0 &&
      !this.uploading &&
      !this.details.busy &&
      this.saveError === "" &&
      this.view !== null &&
      this.view.problems.length === 0 &&
      this.#all().every((row) => row.progress === null && !row.failure)
    );
  }

  draft(): Draft {
    const draft: Draft = {
      title: this.title,
      loudnorm: this.loudnorm,
      items: this.rows.map((row) => $state.snapshot(row.item)),
    };
    if (this.description.trim()) draft.description = this.description;
    if (this.cover) draft.cover = this.cover;
    if (this.details.titles.length) draft.title_covers = $state.snapshot(this.details.titles);
    if (this.autoAdd && !this.editing) draft.auto_add = true;
    return draft;
  }

  // changed saves after a short pause, so typing a title is one save, not one per letter.
  changed(): void {
    if (this.#closed || this.saveError === "draft_changed") return;
    clearTimeout(this.#timer);
    this.#timer = setTimeout(() => void this.flush(), SAVE_DELAY);
  }

  // flush saves now, after any save already running.
  flush(): Promise<void> {
    clearTimeout(this.#timer);
    this.#timer = undefined;
    this.#saving = this.#saving.then(() => this.#save());
    return this.#saving;
  }

  async #save(): Promise<void> {
    if (this.saveError === "draft_changed") return;
    const draft = this.draft();
    if (this.id === 0 && draft.title.trim() === "" && draft.items.length === 0) return;
    try {
      this.#adopt(
        this.id === 0 ? await createDraft(draft) : await saveDraft(this.id, this.revision, draft),
      );
      this.saveError = "";
    } catch (e) {
      this.saveError = e instanceof BuilderError ? e.code : "request_failed";
    }
  }

  #adopt(view: BuilderDraftView): void {
    this.id = view.id;
    this.revision = view.revision;
    this.view = view;
  }

  #row(item: Item, file?: Picked): Row {
    const row: Row = {
      key: this.#nextKey++,
      item,
      progress: null,
      failure: "",
      check: null,
      checking: false,
      webCheck: null,
      tracks: [],
    };
    if (file) {
      row.file = row.own = file;
      row.stem = item.title;
    }
    return row;
  }

  #find(key: number): Row | undefined {
    return this.#all().find((row) => row.key === key);
  }

  // #all is every chapter row and every track row.
  #all(): Row[] {
    return this.rows.flatMap((row) => [row, ...row.tracks]);
  }

  // The chapter's own tracks: builder-tracks.ts does the work on these rows.
  #tracks: TrackHost = {
    rows: () => this.rows,
    limits: () => this.limits,
    row: (item, file) => this.#row(item, file),
    changed: () => this.changed(),
    pump: () => void this.#uploads.pump(),
  };
  chapterOf(key: number): Row | undefined {
    return chapterOf(this.rows, key);
  }
  canAddTracks(row: Row): boolean {
    return canAddTracks(row);
  }
  addTrackFiles(key: number, files: File[]): Promise<string[]> {
    return addTrackFiles(this.#tracks, key, files);
  }
  addTrackStream(key: number, picked?: PickedStream): void {
    const added = addTrackStream(this.#tracks, key, picked);
    if (added) void this.checkStream(added.key, false);
  }
  removeTrack(key: number): void {
    removeTrack(this.#tracks, key);
  }
  moveTrack(key: number, by: -1 | 1): void {
    moveTrack(this.#tracks, key, by);
  }

  // addFiles adds one chapter per audio file, in name order, opening any zip. It
  // answers the names it could not take: not audio, too big, or past the draft's size.
  async addFiles(files: File[]): Promise<string[]> {
    const { picked, refused } = await expand(files);
    return this.#add(picked, refused);
  }

  // addAddress downloads an audio file or zip from a web address and adds it like a picked
  // file. It answers why it could not, or "" and the names it refused.
  async addAddress(
    address: string,
    progress?: (fraction: number) => void,
  ): Promise<{ error: string; refused: string[] }> {
    try {
      const picked = await fromAddress(address, this.limits.card_bytes, progress);
      return { error: "", refused: this.#add(picked, []) };
    } catch (e) {
      return { error: e instanceof AddressError ? e.message : "address_blocked", refused: [] };
    }
  }

  #add(picked: Picked[], refused: string[]): string[] {
    for (const file of picked) {
      if (
        file.size > this.limits.upload_bytes ||
        file.type === "" ||
        this.rows.length >= this.limits.max_items
      ) {
        refused.push(file.name);
        continue;
      }
      this.rows.push(this.#row({ title: fileStem(file.name) }, file));
    }
    this.changed();
    void this.#uploads.pump();
    return refused;
  }

  addAudio(audio: BuilderAudio): void {
    this.rows.push(this.#row({ title: audio.title, audio: { ...audio.audio } }));
    this.changed();
  }

  // addLibraryTrack adds one track of one of the household's cards as a chapter, with its
  // title and icon. The label starts as the new chapter's number.
  addLibraryTrack(track: BuilderLibraryTrack): void {
    const item = trackItem(track);
    if (!item || this.rows.length >= this.limits.max_items) return;
    const row = this.#row(item);
    this.rows.push(row);
    this.changed();
    if (item.stream) void this.checkStream(row.key, false);
  }

  // addCard adds every usable track of a card, in card order.
  addCard(card: BuilderLibraryCard): void {
    for (const track of card.tracks) this.addLibraryTrack(track);
  }

  // addStream adds a stream chapter: an empty one to type an address into, or one with an
  // address, and for a title picked from a connected service its title and format.
  addStream(url = "", title = "", format = ""): void {
    const row = this.#row({ title, stream: streamOf({ title, url, format }) });
    this.rows.push(row);
    this.changed();
    if (url) void this.checkStream(row.key, false);
  }

  // streamChanged saves the new address and checks it once typing pauses.
  streamChanged(key: number): void {
    const row = this.#find(key);
    if (!row?.item.stream) return;
    delete row.item.stream.format;
    row.check = null;
    this.changed();
    clearTimeout(row.checkTimer);
    row.checkTimer = setTimeout(() => void this.checkStream(key, false), CHECK_DELAY);
  }

  // checkStream asks the server to fetch the stream as a player would. A format the
  // player plays goes on the card; anything else leaves the legacy default.
  checkStream(key: number, fresh: boolean): Promise<void> {
    return verifyStreamRow(
      (k) => this.#find(k),
      key,
      fresh,
      () => this.changed(),
    );
  }

  // defaultIcon is the numeral chapter n shows when no icon is picked, or "".
  defaultIcon(n: number): string {
    return this.numerals[n - 1]?.url ?? "";
  }

  // iconImage is a static icon's image on this server, or "".
  iconImage(ref: string | undefined): string {
    if (!ref) return "";
    return this.iconImages[ref] ?? this.view?.icons.find((i) => i.icon === ref)?.url ?? "";
  }

  // setIcon sets or clears the static icon of one chapter, or of all of them. A web icon is
  // left alone: the parent is reminded of it, never surprised by its removal.
  setIcon(key: number, ref: string | undefined, image: string, all: boolean): void {
    if (ref && image) this.iconImages[ref] = image;
    for (const row of all ? this.rows : this.#all().filter((r) => r.key === key)) {
      if (ref) row.item.icon = ref;
      else delete row.item.icon;
    }
    this.changed();
  }

  // setWebIcon sets or clears the web icon's address of one chapter, or of all of them, and
  // checks it as a player would fetch it.
  setWebIcon(
    key: number,
    url: string | undefined,
    check: BuilderWebIconCheck | null,
    all: boolean,
  ): void {
    if (url !== undefined && !isWebAddress(url)) return;
    setRowWebIcon(all ? this.rows : this.#all().filter((r) => r.key === key), url, check);
    this.changed();
  }

  // checkWebIcon asks the server what a web icon's address answers now.
  checkWebIcon(key: number, fresh: boolean): Promise<void> {
    return verifyWebIconRow((k) => this.#find(k), key, fresh);
  }

  remove(key: number): void {
    this.rows = this.rows.filter((row) => row.key !== key);
    this.changed();
  }

  move(index: number, by: -1 | 1): void {
    const target = index + by,
      a = this.rows[index],
      b = this.rows[target];
    if (!a || !b) return;
    this.rows[index] = b;
    this.rows[target] = a;
    this.changed();
  }

  retry(key: number): void {
    if (this.#find(key)?.item.copy?.job && !this.#find(key)?.item.audio)
      void this.#copies.retry(key);
    else this.#uploads.retry(key);
  }

  // close saves what is still waiting and stops following uploads; the server keeps waiting
  // for their transcodes.
  close(): void {
    if (this.#timer !== undefined) void this.flush();
    this.#closed = true;
    for (const row of this.#all()) clearTimeout(row.checkTimer);
    this.#uploads.close();
    this.#copies.close();
    this.details.forget();
  }
}

<script lang="ts">
  import { go } from "../navigation";
  // Picks a title from a connected service and hands its address to the draft as a
  // stream chapter or track. With several services the parent chooses one first. Browsing
  // only reads lists and pictures through this server: no stream is fetched or played here.
  // Once a title is in the draft, the usual stream check and save take over.
  import { onMount } from "svelte";
  import type {
    BuilderLimits,
    ServiceConnection,
    ServiceItem,
    ServiceItems,
    ServiceSource,
  } from "../api/types.gen";
  import { BuilderError } from "../builder";
  import type { CopiedTitle } from "../builder-copies.svelte";
  import { failureLabel } from "../builder-labels";
  import {
    getItems,
    getServices,
    getSources,
    getStreams,
    ServiceError,
  } from "../connected-services";
  import { m } from "../paraglide/messages.js";
  import { reasonLabel } from "../service-labels";
  import {
    ANYONE,
    PAGE,
    WHOLE,
    asksFirst,
    layoutFor,
    listFor,
    listenerToSend,
    pickedStreams,
    type ItemSort,
    type PickedStream,
  } from "../service-picker";
  import { asksDetails, type CardDetails, type DetailsTarget } from "../service-details";
  import Sheet from "./Sheet.svelte";
  import ServiceListenerChoice from "./ServiceListenerChoice.svelte";
  import ServicePickerCatalog from "./ServicePickerCatalog.svelte";
  import ServicePickerChooser from "./ServicePickerChooser.svelte";

  // onpick puts the streams into the draft and answers whether there was room for them.
  // details, when given, is the card a title's own title, description and cover may go to.
  // copy, when given, offers to copy a title the service lets be copied: oncopy starts
  // it and answers whether there was room, or throws the server's code; into says the title
  // goes into one chapter as its tracks.
  // ontitle hears of each title whose sound went onto the card.
  let {
    titleMax,
    onpick,
    ontitle,
    onclose,
    copy,
    details,
  }: {
    titleMax: number;
    onpick: (streams: PickedStream[]) => boolean;
    ontitle: (item: ServiceItem) => void;
    onclose: () => void;
    details?: DetailsTarget | undefined;
    copy?:
      | {
          limits: BuilderLimits;
          loudnorm: boolean;
          oncopy: (title: CopiedTitle) => Promise<boolean>;
          into?: boolean;
        }
      | undefined;
  } = $props();
  let sheet = $state<Sheet>();
  let services = $state<ServiceConnection[] | null>(null),
    service = $state<ServiceConnection | null>(null);
  let sources = $state<ServiceSource[]>([]),
    all = $state<ServiceItems | null>(null),
    ofSource = $state<Record<string, ServiceItems>>({});
  let failed = $state(false),
    loadError = $state(""),
    loading = $state(false);
  let source = $state(""),
    kind = $state(""),
    query = $state(""),
    sort = $state<ItemSort>("newest");
  let more = $state({ view: "", rows: PAGE }); // "Show more" counts for one view of the list only
  let asking = $state<ServiceItem | null>(null),
    adding = $state(""),
    added = $state(""),
    addError = $state("");
  let live = true,
    visit = 0;

  // One source's titles come from the whole list, or from a list of their own when the
  // whole one was cut short.
  const current = $derived(
    all && listFor(all, source) === "source" ? (ofSource[source] ?? null) : all,
  );

  function reason(e: unknown): string {
    return e instanceof ServiceError && e.reason
      ? reasonLabel(e.reason)
      : m.services_picker_failed();
  }

  async function open(next: ServiceConnection) {
    const mine = ++visit;
    service = next;
    sources = [];
    all = null;
    ofSource = {};
    loadError = "";
    source = "";
    kind = "";
    query = "";
    asking = null;
    added = "";
    addError = "";
    loading = true;
    try {
      const [named, list] = await Promise.all([getSources(next.id), getItems(next.id)]);
      if (mine === visit && live) {
        sources = named;
        all = list;
      }
    } catch (e) {
      if (mine === visit && live) loadError = reason(e);
    } finally {
      if (mine === visit) loading = false;
    }
  }

  // chooseSource follows a source chip; a source of a list that was cut short is read on its own.
  async function chooseSource(next: string) {
    source = next;
    kind = "";
    loadError = "";
    if (!service || !all || listFor(all, next) !== "source" || ofSource[next]) return;
    const mine = visit;
    loading = true;
    try {
      const list = await getItems(service.id, next);
      if (mine === visit && live) ofSource[next] = list;
    } catch (e) {
      if (mine === visit && live) loadError = reason(e);
    } finally {
      if (mine === visit) loading = false;
    }
  }

  // copyable: the parent may choose to copy a title when the draft takes copies, the key may
  // copy and the title says it may be copied.
  function copyable(item: ServiceItem): boolean {
    return copy !== undefined && service?.copies === true && item.files;
  }

  function pick(item: ServiceItem) {
    added = "";
    addError = "";
    if (asksFirst(item) || copyable(item) || asksDetails(item, details)) asking = item;
    else void add(item, ANYONE, WHOLE);
  }

  // fill hands the chosen details to the card, after the title's sound went in or without it.
  function fill(item: ServiceItem, chosen: CardDetails) {
    if (chosen.title || chosen.description || chosen.cover) details?.onuse(chosen, item);
  }

  function fillOnly(item: ServiceItem, chosen: CardDetails) {
    fill(item, chosen);
    added = m.services_details_filled({ title: item.title });
    addError = "";
    asking = null;
  }

  // copyTitle starts copying a title onto the draft's chapters.
  async function copyTitle(item: ServiceItem, title: CopiedTitle, chosen: CardDetails) {
    if (!copy || adding) return;
    adding = item.id;
    addError = "";
    try {
      if (await copy.oncopy(title)) {
        ontitle(item);
        fill(item, chosen);
        added = m.copy_started({ title: item.title });
        asking = null;
      } else addError = m.services_no_room();
    } catch (e) {
      addError = e instanceof BuilderError ? failureLabel(e.code) : m.services_add_failed();
    } finally {
      adding = "";
    }
  }

  // add asks the service for the title's address, or one for each chapter, for the chosen
  // listener or for none, and hands them to the draft.
  async function add(
    item: ServiceItem,
    listener: string,
    layout: string,
    chosen: CardDetails = {},
  ) {
    if (!service || adding) return;
    adding = item.id;
    addError = "";
    try {
      const streams = await getStreams(
        service.id,
        item.id,
        listenerToSend(item, listener),
        layoutFor(item, layout),
      );
      if (!live) return;
      if (onpick(pickedStreams(item, streams, titleMax))) {
        ontitle(item);
        fill(item, chosen);
        added = m.services_added({ title: item.title });
        asking = null;
      } else addError = m.services_no_room();
    } catch (e) {
      addError =
        e instanceof ServiceError && e.reason ? reasonLabel(e.reason) : m.services_add_failed();
    } finally {
      adding = "";
    }
  }

  onMount(() => {
    void getServices().then(
      (list) => {
        if (!live) return;
        services = list.services;
        const only = list.services.length === 1 ? list.services[0] : undefined;
        if (only) void open(only);
      },
      () => {
        failed = true;
      },
    );
    return () => {
      live = false;
    };
  });
</script>

<Sheet
  bind:this={sheet}
  title={m.builder_add_service()}
  size="wide"
  {onclose}
  footer={added || addError ? status : undefined}
>
  <div class="picker">
    {#if !service}
      <ServicePickerChooser
        {services}
        {failed}
        onchoose={(s) => void open(s)}
        onsettings={() => {
          go("/settings/services");
          sheet?.close();
        }}
      />
    {:else if asking}
      {@const item = asking}
      <ServiceListenerChoice
        service={service.id}
        {item}
        pending={adding !== ""}
        {details}
        onfill={(chosen) => fillOnly(item, chosen)}
        onadd={(listener, layout, chosen) => void add(item, listener, layout, chosen)}
        onback={() => (asking = null)}
        copy={copy && copyable(item)
          ? {
              limits: copy.limits,
              loudnorm: copy.loudnorm,
              onadd: (title, chosen) => void copyTitle(item, title, chosen),
              into: copy.into ?? false,
              reports: service.reports ? service : undefined,
            }
          : undefined}
      />
    {:else}
      <ServicePickerCatalog
        {service}
        multiple={(services?.length ?? 0) > 1}
        {sources}
        {all}
        {current}
        {source}
        bind:kind
        bind:query
        bind:sort
        bind:more
        {loading}
        {loadError}
        {adding}
        onback={() => {
          visit++;
          service = null;
        }}
        onreload={() => {
          if (service) void open(service);
        }}
        onsource={(id) => void chooseSource(id)}
        onpick={pick}
      />
    {/if}
  </div>
</Sheet>

<!-- Only a sheet with something to say gets a footer bar. -->
{#snippet status()}
  <div class="footer">
    {#if added}<span class="added" role="status">{added}</span>{/if}
    {#if addError}<span class="error" role="alert">{addError}</span>{/if}
  </div>
{/snippet}

<style>
  .picker {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: 0.75rem;
  }
  .footer {
    display: grid;
    gap: 0.35rem;
  }
  .added {
    color: var(--status-ok);
    font-size: 0.85rem;
    font-weight: 600;
  }
  .error {
    color: var(--status-error);
    font-size: 0.85rem;
  }
</style>

<script lang="ts">
  // "Who is this for?": asked when a title of a connected service lists a listener,
  // one or several. Each listener is named as the service names them; the last choice sends no
  // listener, so the service decides who is listening each time a player plays the card.
  // The first listener is chosen to begin with. A title that offers an address for each
  // chapter also asks whether it goes in as one track or one for each chapter.
  // One track is chosen to begin with. A title the service lets be copied first asks How it
  // plays: Copy the audio (chosen to begin with) or Stream from the home server.
  // For a whole card it also offers the title's own title, description and cover.
  import { untrack } from "svelte";
  import type { BuilderLimits, ServiceConnection, ServiceItem } from "../api/types.gen";
  import type { CopiedTitle } from "../builder-copies.svelte";
  import { getItemDetail } from "../connected-services";
  import { m } from "../paraglide/messages.js";
  import { lengthLabel } from "../service-labels";
  import {
    asksDetails,
    chosenDetails,
    firstDetails,
    type CardDetails,
    type DetailsTarget,
  } from "../service-details";
  import { ANYONE, EACH, WHOLE, asksListener, firstChoice, offersParts } from "../service-picker";
  import Button from "./Button.svelte";
  import ServiceCardDetails from "./ServiceCardDetails.svelte";
  import ServiceCopyChoice from "./ServiceCopyChoice.svelte";

  // copy is set when the title may be copied: the draft's limits and loudness, what adds it,
  // whether it goes into one chapter as tracks, and the service when it takes listening reports.
  let {
    service,
    item,
    pending,
    onadd,
    onback,
    copy,
    details,
    onfill,
  }: {
    service: number;
    item: ServiceItem;
    pending: boolean;
    onadd: (listener: string, layout: string, chosen: CardDetails) => void;
    onback: () => void;
    details?: DetailsTarget | undefined;
    onfill?: (chosen: CardDetails) => void;
    copy?:
      | {
          limits: BuilderLimits;
          loudnorm: boolean;
          onadd: (title: CopiedTitle, chosen: CardDetails) => void;
          into?: boolean;
          reports?: ServiceConnection | undefined;
        }
      | undefined;
  } = $props();
  const id = $props.id();
  let chosen = $state(untrack(() => firstChoice(item)));
  let layout = $state(WHOLE);
  let how = $state(untrack(() => (copy ? "copy" : "stream")));
  let want = $state(untrack(() => firstDetails(item, details)));
  const length = $derived(lengthLabel(item));

  // The title's description helps a parent be sure of the title, and may go on the card; the
  // question does not wait for it. null is still being read, "" is none or no answer.
  const reading = untrack(() =>
    getItemDetail(service, item.id).then(
      (detail) => detail.description,
      () => "",
    ),
  );
  let description = $state<string | null>(null);
  void reading.then((text) => {
    description = text;
  });
  const chosenNow = () => chosenDetails(item, want, reading);
</script>

<div class="who">
  <div>
    <Button
      variant="quiet"
      icon="previous"
      label={m.services_listener_back()}
      disabled={pending}
      onclick={onback}
    />
  </div>
  <div class="about">
    {#if item.cover_url}<img
        src={item.cover_url}
        alt=""
        onerror={(e) => {
          if (e.currentTarget instanceof HTMLElement) e.currentTarget.hidden = true;
        }}
      />{/if}
    <strong>{item.title}</strong>
    {#if item.authors.length}<span class="meta">{item.authors.join(", ")}</span>{/if}
    {#if length}<span class="meta">{length}</span>{/if}
    {#if description}<p class="description">{description}</p>{/if}
  </div>
  {#if details && onfill && asksDetails(item, details)}
    <ServiceCardDetails
      {item}
      {description}
      has={details.has}
      bind:want
      {pending}
      ononly={() => onfill(chosenNow())}
    />
  {/if}
  {#if copy}<fieldset disabled={pending}>
      <legend>{m.copy_how_title()}</legend>
      <label class="choice">
        <input type="radio" name={id + "-how"} value="copy" bind:group={how} />
        <span class="anyone">
          <span>{m.copy_how_copy()}</span><span class="meta">{m.copy_how_copy_help()}</span>
        </span>
      </label>
      <label class="choice">
        <input type="radio" name={id + "-how"} value="stream" bind:group={how} />
        <span class="anyone">
          <span>{m.copy_how_stream()}</span><span class="meta">{m.copy_how_stream_help()}</span>
        </span>
      </label>
    </fieldset>{/if}
  {#if copy && how === "copy"}
    <ServiceCopyChoice
      {service}
      {item}
      limits={copy.limits}
      loudnorm={copy.loudnorm}
      {pending}
      onadd={(title) => copy.onadd(title, chosenNow())}
      into={copy.into ?? false}
      reports={copy.reports}
    />
  {:else}
    {#if asksListener(item)}<fieldset disabled={pending}>
        <legend>{m.services_listener_title()}</legend>
        <p class="meta">{m.services_listener_help()}</p>
        {#each item.listeners as listener (listener.id)}
          <label class="choice">
            <input type="radio" name={id + "-who"} value={listener.id} bind:group={chosen} />
            <span>{listener.label}</span>
          </label>
        {/each}
        <label class="choice">
          <input type="radio" name={id + "-who"} value={ANYONE} bind:group={chosen} />
          <span class="anyone">
            <span>{m.services_listener_anyone()}</span><span class="meta">
              {m.services_listener_anyone_help()}
            </span>
          </span>
        </label>
      </fieldset>{/if}
    {#if offersParts(item)}<fieldset disabled={pending}>
        <legend>{m.services_layout_title()}</legend>
        <label class="choice">
          <input type="radio" name={id + "-layout"} value={WHOLE} bind:group={layout} />
          <span>{m.services_layout_whole()}</span>
        </label>
        <label class="choice">
          <input type="radio" name={id + "-layout"} value={EACH} bind:group={layout} />
          <span class="anyone">
            <span>{m.services_layout_each()}</span><span class="meta">
              {m.services_layout_each_help()}
            </span>
          </span>
        </label>
      </fieldset>{/if}
    <div>
      <Button
        variant="primary"
        icon="plus"
        label={m.services_listener_add()}
        {pending}
        onclick={() => onadd(chosen, layout, chosenNow())}
      />
    </div>
  {/if}
</div>

<style>
  .who {
    display: grid;
    gap: 0.9rem;
  }
  .about {
    display: grid;
    gap: 0.15rem;
  }
  .about img {
    width: 5rem;
    height: auto;
    margin-bottom: 0.35rem;
    border-radius: var(--radius-sm);
  }
  .about strong {
    font-family: var(--font-heading);
    font-size: 1.05rem;
    overflow-wrap: anywhere;
  }
  .meta {
    color: var(--text-secondary);
    font-size: 0.85rem;
  }
  .description {
    display: -webkit-box;
    -webkit-line-clamp: 4;
    line-clamp: 4;
    -webkit-box-orient: vertical;
    overflow: hidden;
    margin-top: 0.35rem;
    color: var(--text-secondary);
    font-size: 0.85rem;
    white-space: pre-line;
  }
  fieldset {
    display: grid;
    gap: 0.15rem;
    min-width: 0;
    border: 0;
    padding: 0;
    margin: 0;
  }
  legend {
    padding: 0;
    font-family: var(--font-heading);
    font-size: 1.1rem;
    font-weight: 700;
  }
  .choice {
    display: flex;
    align-items: center;
    gap: 0.6rem;
    min-height: var(--hit-target);
    padding-block: 0.25rem;
  }
  .choice input {
    flex: none;
    width: 1.2rem;
    height: 1.2rem;
    accent-color: var(--accent-kit);
  }
  .anyone {
    display: grid;
    gap: 0.1rem;
  }
</style>

<script lang="ts">
  // An API key's secret, kept so Settings shows it again: the key a service
  // sends as "Authorization: Bearer <key>", and for a jukebox the page's address, for a
  // tablet or a dashboard's web page card.
  import type { Key } from "../api/types.gen";
  import { HERALD_API, isJukebox, jukeboxPage } from "../api-keys";
  import { m } from "../paraglide/messages.js";
  import Button from "./Button.svelte";

  let { apiKey, onclose }: { apiKey: Key; onclose: () => void } = $props();
  const api = $derived(location.origin + HERALD_API);
  let layout = $state("");
  const page = $derived(
    location.origin + jukeboxPage(apiKey.secret) + (layout ? "?layout=" + layout : ""),
  );
  let copied = $state<"" | "page" | "key" | "api">("");

  async function copy(which: "page" | "key" | "api", value: string) {
    try {
      await navigator.clipboard.writeText(value);
      copied = which;
    } catch {
      copied = "";
    }
  }
</script>

<section class="key" aria-labelledby={`api-key-${apiKey.id}`}>
  <h4 id={`api-key-${apiKey.id}`}>{m.keys_key_heading({ name: apiKey.name })}</h4>
  {#if isJukebox(apiKey)}
    <dl>
      <div>
        <dt>{m.jukebox_key_page()}</dt>
        <dd class="hint">{m.jukebox_key_page_help()}</dd>
        <dd>
          <label>
            {m.jukebox_link_layout()}
            <select bind:value={layout} onchange={() => (copied = "")}>
              <option value="">{m.jukebox_layout_auto()}</option>
              <option value="compact">{m.jukebox_layout_compact()}</option>
              <option value="columns">{m.jukebox_layout_columns()}</option>
            </select>
          </label>
        </dd>
        <dd><code>{page}</code></dd>
        <dd class="row">
          <Button
            variant="quiet"
            label={copied === "page" ? m.keys_copied() : m.jukebox_copy_page()}
            onclick={() => void copy("page", page)}
          />
          <a class="open" href={page} target="_blank" rel="noreferrer noopener">
            {m.jukebox_open_page()}
          </a>
        </dd>
      </div>
    </dl>
  {/if}
  <p class="hint">{m.keys_key_help()}</p>
  <dl>
    <div>
      <dt>{m.keys_key_secret()}</dt>
      <dd><code>{apiKey.secret}</code></dd>
      <dd>
        <Button
          variant="quiet"
          label={copied === "key" ? m.keys_copied() : m.keys_copy_key()}
          onclick={() => void copy("key", apiKey.secret)}
        />
      </dd>
    </div>
    <div>
      <dt>{m.keys_key_api()}</dt>
      <dd><code>{api}</code></dd>
      <dd>
        <Button
          variant="quiet"
          label={copied === "api" ? m.keys_copied() : m.keys_copy_api()}
          onclick={() => void copy("api", api)}
        />
      </dd>
    </div>
  </dl>
  <p class="hint">{m.keys_key_kept()}</p>
  <Button variant="primary" label={m.keys_key_done()} onclick={onclose} />
</section>

<style>
  .key {
    display: grid;
    gap: 0.6rem;
    padding: 0.75rem;
    border: 1px solid var(--accent-kit);
    border-radius: var(--radius-md);
    background: var(--bg-surface-raised);
  }
  h4 {
    font-weight: 650;
  }
  dl {
    display: grid;
    gap: 0.6rem;
    margin: 0;
  }
  dl > div {
    display: grid;
    gap: 0.25rem;
  }
  dt {
    font-size: 0.85rem;
    color: var(--text-secondary);
  }
  dd {
    margin: 0;
    min-width: 0;
  }
  code {
    display: block;
    overflow-wrap: anywhere;
    font-size: 0.85rem;
    padding: 0.4rem 0.5rem;
    border-radius: var(--radius-sm);
    background: var(--bg-surface);
  }
  select {
    min-height: var(--hit-target);
    margin-inline-start: 0.4rem;
    font: inherit;
    color: var(--text-primary);
    background: var(--bg-surface);
  }
  .hint {
    color: var(--text-secondary);
    font-size: 0.85rem;
  }
  .row {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.5rem;
  }
  .open {
    display: inline-flex;
    align-items: center;
    min-height: var(--hit-target);
    padding: 0 0.75rem;
    color: var(--accent-kit);
    font-weight: 600;
  }
</style>

<script lang="ts">
  // A chapter's web icon: an address the parent gives, anywhere, never hosted here.
  // The server fetches it as a player would and shows what is there; it warns, without
  // refusing, when the image is not a 16×16 PNG or GIF.
  import { untrack } from "svelte";
  import { m } from "../paraglide/messages.js";
  import type { BuilderWebIconCheck } from "../api/types.gen";
  import type { BuilderSession, Row } from "../builder-session.svelte";
  import { checkWebIcon, isWebAddress } from "../icon-picker";
  import Button from "./Button.svelte";
  import Icon from "./Icon.svelte";
  import Notice from "./Notice.svelte";
  import PixelIcon from "./PixelIcon.svelte";

  let {
    session,
    row,
    all,
    ondone,
  }: { session: BuilderSession; row: Row; all: boolean; ondone: () => void } = $props();
  const id = $props.id();
  // The address being typed starts from the chapter's and changes it only on Use.
  let address = $state(untrack(() => row.item.web_icon ?? "")),
    check = $state<BuilderWebIconCheck | null>(untrack(() => row.webCheck));
  let checking = $state(false),
    failed = $state(false);
  const valid = $derived(isWebAddress(address.trim()));
  const status = $derived(
    !check
      ? ""
      : check.status === "ok"
        ? m.web_icon_ok({ format: check.format.replace("image/", "").toUpperCase() })
        : check.status === "not_image"
          ? m.web_icon_not_image()
          : m.web_icon_unavailable(),
  );

  async function run() {
    if (!valid) return;
    checking = true;
    failed = false;
    try {
      check = await checkWebIcon(address.trim(), true);
    } catch {
      failed = true;
      check = null;
    } finally {
      checking = false;
    }
  }

  function use() {
    session.setWebIcon(row.key, address.trim(), check, all);
    ondone();
  }
  function remove() {
    session.setWebIcon(row.key, undefined, null, all);
    ondone();
  }
</script>

<div class="web">
  {#if row.item.icon}
    <Notice>
      {m.icon_picker_has_static()}
      <Button
        variant="quiet"
        label={m.icon_picker_remove_static()}
        onclick={() => session.setIcon(row.key, undefined, "", all)}
      />
    </Notice>
  {/if}
  <label class="field" for={id}>{m.web_icon_address()}</label>
  <div class="line">
    <input
      {id}
      type="url"
      inputmode="url"
      bind:value={address}
      oninput={() => {
        check = null;
        failed = false;
      }}
      maxlength="2048"
      autocomplete="off"
      placeholder="https://"
    />
    <Button
      label={m.web_icon_check()}
      disabled={!valid || checking}
      pending={checking}
      onclick={() => void run()}
    />
  </div>
  {#if address.trim() && !valid}<p class="note error">{m.web_icon_invalid()}</p>{/if}
  {#if failed}<p class="note error" role="alert">{m.builder_error_unavailable()}</p>{/if}
  {#if check}
    <div class="result" role="status">
      {#if check.preview}<PixelIcon src={check.preview} size={48} />{/if}
      <div>
        <p class:error={check.status !== "ok"}>{status}</p>
        {#if check.width}<p class="note">
            {m.web_icon_size({ width: check.width, height: check.height })}{#if check.frames > 1}
              · {m.icon_picker_animated()}{/if}
          </p>{/if}
      </div>
    </div>
    {#each check.warnings as warning (warning)}
      <p class="note warn">
        <Icon name="alert" />
        {warning === "not_16x16" ? m.web_icon_warn_size() : m.web_icon_warn_format()}
      </p>
    {/each}
    {#if check.home_network}<p class="note">{m.web_icon_home_network()}</p>{/if}
  {/if}
  <details>
    <summary><Icon name="info" /> {m.web_icon_about()}</summary>
    <p class="note">{m.web_icon_about_text()}</p>
  </details>
  <div class="actions">
    <Button variant="primary" label={m.web_icon_use()} disabled={!valid} onclick={use} />
    {#if row.item.web_icon}<Button
        variant="quiet"
        label={m.icon_picker_remove_web()}
        onclick={remove}
      />{/if}
  </div>
</div>

<style>
  .web {
    display: grid;
    gap: 0.6rem;
  }
  .field {
    font-size: 0.85rem;
    font-weight: 600;
  }
  .line {
    display: flex;
    gap: 0.5rem;
  }
  input {
    flex: 1;
    min-height: var(--hit-target);
    min-width: 0;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-md);
    background: var(--bg-surface);
    color: var(--text-primary);
    padding: 0.4rem 0.6rem;
    font-size: 1rem;
  }
  .result {
    display: flex;
    align-items: center;
    gap: 0.75rem;
  }
  .note {
    color: var(--text-secondary);
    font-size: 0.85rem;
  }
  .error {
    color: var(--status-error);
  }
  .warn {
    color: var(--status-warn);
  }
  summary {
    cursor: pointer;
    color: var(--text-secondary);
    font-size: 0.9rem;
    min-height: var(--hit-target);
    display: flex;
    align-items: center;
    gap: 0.35rem;
  }
  .actions {
    display: flex;
    flex-wrap: wrap;
    gap: 0.5rem;
  }
</style>

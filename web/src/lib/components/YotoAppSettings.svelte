<script lang="ts">
  import { m } from "../paraglide/messages.js";
  import type { OAuthSettingsView } from "../api/types.gen";
  import { getOAuthSettings, saveOAuthSettings } from "../oauth-settings";
  import Button from "./Button.svelte";
  import Notice from "./Notice.svelte";

  let {
    players = true,
    studio = false,
    ondone,
  }: {
    players?: boolean;
    studio?: boolean;
    ondone: () => Promise<void>;
  } = $props();

  let open = $state(false);
  let loaded = $state(false);
  let busy = $state(false);
  let failed = $state(false);
  let saved = $state(false);
  let copied = $state(false);
  let reauth = $state<string[]>([]);
  let view = $state<OAuthSettingsView | null>(null);

  let playersMode = $state("inherit");
  let playersClientID = $state("");
  let studioMode = $state("inherit");
  let studioClientID = $state("");
  let customRedirectURI = $state("");

  const needsCustomCallback = $derived(
    (players &&
      (playersMode === "custom" ||
        (playersMode === "inherit" && !!view?.env_players_configured))) ||
      (studio &&
        (studioMode === "custom" || (studioMode === "inherit" && !!view?.env_studio_configured))),
  );

  function syncDraft(next: OAuthSettingsView) {
    view = next;
    playersMode = next.players_mode;
    playersClientID = next.players_client_id;
    studioMode = next.studio_mode;
    studioClientID = next.studio_client_id;
    customRedirectURI = next.custom_redirect_uri;
  }

  async function load() {
    if (busy) return;
    busy = true;
    failed = false;
    try {
      syncDraft(await getOAuthSettings());
      loaded = true;
    } catch {
      failed = true;
    } finally {
      busy = false;
    }
  }

  function handleToggle() {
    if (open && !loaded && !busy) {
      void load();
    }
  }

  async function submit(event: SubmitEvent) {
    event.preventDefault();
    if (busy) return;
    busy = true;
    failed = false;
    saved = false;
    reauth = [];
    try {
      const next = await saveOAuthSettings({
        players_mode: playersMode,
        players_client_id: playersClientID.trim(),
        studio_mode: studioMode,
        studio_client_id: studioClientID.trim(),
        custom_redirect_uri: customRedirectURI.trim(),
      });
      syncDraft(next);
      reauth = next.reauth_required ?? [];
      saved = true;
      await ondone();
    } catch {
      failed = true;
    } finally {
      busy = false;
    }
  }

  async function copyCallback() {
    if (!view?.default_redirect_uri) return;
    try {
      await navigator.clipboard.writeText(view.default_redirect_uri);
      copied = true;
      window.setTimeout(() => {
        copied = false;
      }, 2500);
    } catch {
      copied = false;
    }
  }

  function sourceLabel(source: string): string {
    if (source === "settings") return m.oauth_source_settings();
    if (source === "env") return m.oauth_source_env();
    return m.oauth_source_default();
  }
</script>

<details class="oauth-box" bind:open ontoggle={handleToggle}>
  <summary>{m.oauth_settings_summary()}</summary>
  <div class="oauth-body">
    <p class="hint">{m.oauth_settings_help()}</p>
    {#if !view && busy}
      <p role="status" class="hint">{m.oauth_settings_loading()}</p>
    {:else if view}
      <form class="form" onsubmit={submit}>
        {#if players}
          <fieldset class="module-box">
            <legend>{m.oauth_players_legend()}</legend>
            <p class="active-line">
              {m.oauth_active_summary({
                source: sourceLabel(view.players_source),
                id: view.effective_players_client_id,
              })}
            </p>
            <label class="field">
              <span>{m.oauth_mode_label()}</span>
              <select bind:value={playersMode} disabled={busy}>
                <option value="inherit">
                  {view.env_players_configured
                    ? m.oauth_mode_inherit_env()
                    : m.oauth_mode_inherit_default()}
                </option>
                <option value="default">{m.oauth_mode_default()}</option>
                <option value="custom">{m.oauth_mode_custom()}</option>
              </select>
            </label>
            {#if playersMode === "custom"}
              <label class="field">
                <span>{m.oauth_client_id_label()}</span>
                <input
                  type="text"
                  bind:value={playersClientID}
                  placeholder={view.default_players_client_id}
                  autocomplete="off"
                  spellcheck="false"
                  required
                  disabled={busy}
                />
              </label>
            {/if}
          </fieldset>
        {/if}

        {#if studio}
          <fieldset class="module-box">
            <legend>{m.oauth_studio_legend()}</legend>
            <p class="active-line">
              {m.oauth_active_summary({
                source: sourceLabel(view.studio_source),
                id: view.effective_studio_client_id,
              })}
            </p>
            <label class="field">
              <span>{m.oauth_mode_label()}</span>
              <select bind:value={studioMode} disabled={busy}>
                <option value="inherit">
                  {view.env_studio_configured
                    ? m.oauth_mode_inherit_env()
                    : m.oauth_mode_inherit_default()}
                </option>
                <option value="default">{m.oauth_mode_default()}</option>
                <option value="custom">{m.oauth_mode_custom()}</option>
              </select>
            </label>
            {#if studioMode === "custom"}
              <label class="field">
                <span>{m.oauth_client_id_label()}</span>
                <input
                  type="text"
                  bind:value={studioClientID}
                  placeholder={view.default_studio_client_id}
                  autocomplete="off"
                  spellcheck="false"
                  required
                  disabled={busy}
                />
              </label>
            {/if}
          </fieldset>
        {/if}

        {#if needsCustomCallback}
          <div class="callback-box">
            <p class="hint">{m.oauth_custom_callback_help()}</p>
            <div class="copy-row">
              <code class="mono">{view.default_redirect_uri}</code>
              <Button
                type="button"
                variant="quiet"
                label={copied ? m.oauth_copied() : m.oauth_copy_callback()}
                onclick={() => void copyCallback()}
              />
            </div>
            <label class="field">
              <span>{m.oauth_custom_redirect_label()}</span>
              <input
                type="url"
                bind:value={customRedirectURI}
                placeholder={view.env_redirect_uri || view.default_redirect_uri}
                autocomplete="off"
                disabled={busy}
              />
            </label>
          </div>
        {/if}

        <p class="hint">{m.oauth_reauth_note()}</p>
        <div class="actions">
          <Button type="submit" variant="secondary" label={m.oauth_save_button()} pending={busy} />
        </div>
      </form>
    {/if}
    {#if saved}
      <Notice tone={reauth.length > 0 ? "warn" : "info"}>
        {reauth.length > 0 ? m.oauth_saved_reauth() : m.oauth_saved()}
      </Notice>
    {/if}
    {#if failed}<Notice tone="error">{m.oauth_save_failed()}</Notice>{/if}
  </div>
</details>

<style>
  .oauth-box {
    border-top: 1px solid var(--border-subtle);
    padding-top: 0.5rem;
  }
  .oauth-box > summary {
    min-height: var(--hit-target);
    display: list-item;
    padding-block: 0.6rem;
    cursor: pointer;
    font-weight: 600;
    color: var(--text-primary);
  }
  .oauth-body,
  .form,
  .callback-box {
    display: grid;
    gap: 0.75rem;
  }
  .module-box {
    display: grid;
    gap: 0.6rem;
    padding: 0.75rem;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-sm);
    background: var(--bg-surface-raised);
    margin: 0;
  }
  legend {
    font-weight: 650;
    padding-inline: 0.25rem;
  }
  .active-line,
  .hint {
    color: var(--text-secondary);
    font-size: 0.875rem;
    line-height: 1.45;
  }
  .field {
    display: grid;
    gap: 0.3rem;
    font-size: 0.875rem;
    font-weight: 600;
  }
  .field input,
  .field select {
    min-height: var(--hit-target);
    width: 100%;
    padding: 0.5rem 0.65rem;
    border: 1px solid var(--border-strong);
    border-radius: var(--radius-sm);
    background: var(--bg-surface);
    color: var(--text-primary);
    font: inherit;
    font-weight: 400;
  }
  .copy-row {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.5rem;
  }
  .mono {
    padding: 0.35rem 0.5rem;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-sm);
    background: var(--bg-canvas);
    font-family: var(--font-mono);
    font-size: 0.8125rem;
    overflow-wrap: anywhere;
  }
  .actions {
    display: flex;
    flex-wrap: wrap;
    gap: 0.5rem;
  }
</style>

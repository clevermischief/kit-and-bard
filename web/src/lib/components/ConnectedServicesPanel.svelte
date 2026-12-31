<script lang="ts">
  // Settings > Connected services: the home services a parent connected so Studio can
  // pick titles from them. Each shows its name, its host, what it offers and how its last
  // check went. A saved key is never shown again; removing a service asks first.
  import { onMount } from "svelte";
  import type { ServiceConnection, ServiceList } from "../api/types.gen";
  import { checkService, getServices, removeService } from "../connected-services";
  import { m } from "../paraglide/messages.js";
  import { reasonLabel } from "../service-labels";
  import { dateTime } from "../time-format";
  import Button from "./Button.svelte";
  import ConnectedServiceForm from "./ConnectedServiceForm.svelte";
  import Notice from "./Notice.svelte";
  import ServiceReportsSheet from "./ServiceReportsSheet.svelte";

  let list = $state<ServiceList | null>(null);
  let busy = $state(false),
    failed = $state(false),
    problem = $state(false),
    adding = $state(false);
  let checking = $state(0),
    confirming = $state(0),
    removing = $state(0);
  let reporting = $state<ServiceConnection | null>(null); // listening reports open for this service
  const dates = dateTime({ dateStyle: "medium", timeStyle: "short" });
  const id = $props.id();

  async function load() {
    busy = true;
    failed = false;
    try {
      list = await getServices();
    } catch {
      failed = true;
    } finally {
      busy = false;
    }
  }
  onMount(() => {
    void load();
  });

  function replace(connection: ServiceConnection) {
    if (!list) return;
    const known = list.services.some((service) => service.id === connection.id);
    list.services = known
      ? list.services.map((service) => (service.id === connection.id ? connection : service))
      : [...list.services, connection];
  }

  // check asks the service what it is again. The answer carries the result either way; only
  // a call that never reached Kit & Bard itself is a problem of this page.
  async function check(connection: ServiceConnection) {
    checking = connection.id;
    problem = false;
    try {
      replace(await checkService(connection.id));
    } catch {
      problem = true;
    } finally {
      checking = 0;
    }
  }

  async function remove(connection: ServiceConnection) {
    removing = connection.id;
    problem = false;
    try {
      await removeService(connection.id);
      if (list) list.services = list.services.filter((service) => service.id !== connection.id);
      confirming = 0;
    } catch {
      problem = true;
    } finally {
      removing = 0;
    }
  }

  const working = (connection: ServiceConnection) =>
    connection.has_key && (connection.last_at === 0 || connection.last_status === "ok");

  function status(connection: ServiceConnection): string {
    if (!connection.has_key) return reasonLabel("key_unreadable");
    if (!connection.last_at) return m.services_status_never();
    const when = dates.format(connection.last_at);
    return connection.last_status === "ok"
      ? m.services_status_ok({ when })
      : m.services_status_failed({ when, reason: reasonLabel(connection.last_status) });
  }
</script>

<section class="panel" aria-labelledby={id + "-title"}>
  <h3 id={id + "-title"}>{m.settings_row_services()}</h3>
  <p class="hint">{m.services_help()}</p>
  {#if busy && !list}<p class="hint" role="status">{m.services_loading()}</p>{/if}
  {#if failed}<Notice tone="error">{m.services_failed()}</Notice>
    <div>
      <Button label={m.services_reload()} icon="refresh" onclick={() => void load()} />
    </div>{/if}
  {#if problem}<Notice tone="error">{m.services_action_failed()}</Notice>{/if}
  {#if list}
    {#if list.services.length === 0 && !adding}<p class="hint">{m.services_empty()}</p>{/if}
    <ul class="services">
      {#each list.services as service (service.id)}
        <li>
          <div class="summary">
            <strong>{service.name}</strong>
            <span class="meta">{service.host} · {m.services_offers_catalog()}</span>
            <span class="status" class:problem={!working(service)}>{status(service)}</span>
            {#if !working(service) && service.last_ok_at > 0}<span class="meta">
                {m.services_last_worked({ when: dates.format(service.last_ok_at) })}
              </span>{/if}
          </div>
          {#if confirming === service.id}
            <div
              class="confirm"
              role="group"
              aria-label={m.services_remove_confirm({ name: service.name })}
            >
              <p>{m.services_remove_confirm({ name: service.name })}</p>
              <p class="hint">{m.services_remove_note()}</p>
              <div class="actions">
                <Button
                  variant="danger"
                  label={m.services_remove()}
                  pending={removing === service.id}
                  onclick={() => void remove(service)}
                />
                <Button
                  variant="quiet"
                  label={m.services_cancel()}
                  disabled={removing !== 0}
                  onclick={() => (confirming = 0)}
                />
              </div>
            </div>
          {:else}
            <div class="actions">
              <Button
                label={m.services_check()}
                icon="refresh"
                pending={checking === service.id}
                disabled={checking !== 0}
                onclick={() => void check(service)}
              />
              {#if service.reports}<Button
                  label={m.services_reports()}
                  variant="quiet"
                  icon="history"
                  onclick={() => (reporting = service)}
                />{/if}
              <Button
                label={m.services_remove()}
                variant="quiet"
                disabled={checking !== 0}
                onclick={() => (confirming = service.id)}
              />
            </div>
          {/if}
        </li>
      {/each}
    </ul>
    {#if adding}
      <ConnectedServiceForm
        max={list.max}
        onsaved={(connection) => {
          replace(connection);
          adding = false;
        }}
        oncancel={() => (adding = false)}
      />
    {:else if list.services.length < list.max}
      <div><Button label={m.services_add()} icon="plus" onclick={() => (adding = true)} /></div>
    {:else}
      <p class="hint">{m.services_limit({ max: list.max })}</p>
    {/if}
  {/if}
  {#if reporting}<ServiceReportsSheet service={reporting} onclose={() => (reporting = null)} />{/if}
</section>

<style>
  .panel {
    display: grid;
    gap: 0.85rem;
    padding: 1rem;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-lg);
    background: var(--bg-surface);
  }
  h3 {
    font-family: var(--font-heading);
    font-size: 1.1rem;
    font-weight: 700;
  }
  .hint {
    color: var(--text-secondary);
    font-size: 0.9rem;
  }
  .services {
    display: grid;
    gap: 0.6rem;
    list-style: none;
    padding: 0;
    margin: 0;
  }
  li {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: 0.6rem;
    padding: 0.75rem;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-md);
  }
  .summary {
    display: grid;
    gap: 0.15rem;
    min-width: 0;
  }
  .summary strong {
    overflow-wrap: anywhere;
  }
  .meta,
  .status {
    color: var(--text-secondary);
    font-size: 0.85rem;
    overflow-wrap: anywhere;
  }
  .status.problem {
    color: var(--status-error);
  }
  .confirm {
    display: grid;
    gap: 0.4rem;
    flex: 1 1 16rem;
  }
  .actions {
    display: flex;
    flex-wrap: wrap;
    gap: 0.4rem;
  }
</style>

<script lang="ts">
  import { getReconnect } from "../app-session";
  import SignInAction from "./SignInAction.svelte";

  let { grant }: { grant: string } = $props();
  const reconnect = getReconnect();
  const setup = $derived(reconnect.setup);
</script>

{#if setup && (grant === "players" || grant === "studio")}
  {#key grant}
    <SignInAction
      app={grant}
      configured={grant === "studio" ? setup.studio_configured : setup.yoto_configured}
      status="needs_sign_in"
      paste={setup.paste_callback}
      ondone={reconnect.refresh}
    />
  {/key}
{/if}

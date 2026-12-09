<!-- Quick plant window, opened from anywhere by the global shortcut: type,
     Enter, done. Escape or a click elsewhere closes it. -->
<script lang="ts">
  import { onMount } from 'svelte'
  import { Events } from '@wailsio/runtime'
  import { AppService, EVENT_QUICK_SHOWN } from '../lib/api'
  import PlantInput from '../lib/components/PlantInput.svelte'

  let field: PlantInput

  onMount(() => Events.On(EVENT_QUICK_SHOWN, () => field.reset()))
</script>

<div class="quick drag">
  <PlantInput bind:this={field} autofocus anywhere onplanted={() => AppService.HideQuick()} />
  <p class="faint">Enter to plant it for today · Esc to close</p>
</div>

<style>
  .quick {
    height: 100%;
    padding: 14px 16px 0;
    background: var(--bg);
    border: 1px solid var(--line);
    border-radius: 10px;
  }
  .quick :global(input) { font-size: 17px; padding: 7px 10px; }
  p { margin: 6px 2px 0; font-size: 11px; }
</style>

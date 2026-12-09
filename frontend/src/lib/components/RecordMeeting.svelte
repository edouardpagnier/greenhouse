<!-- Starts a recording, after a reminder that everyone must agree. -->
<script lang="ts">
  import { meeting } from '../meeting.svelte'

  let { topicId = '', onstarted }: { topicId?: string; onstarted?: (topicId: string) => void } = $props()

  let asking = $state(false)

  async function start(mode: 'call' | 'room') {
    const id = await meeting.record(topicId, mode)
    if (!id) return
    asking = false
    onstarted?.(id)
  }
</script>

{#if !asking}
  <button class="ghost record" onclick={() => ((asking = true), (meeting.error = ''))} disabled={meeting.state?.recording}>Record a meeting…</button>
{:else}
  <div class="ask">
    <p>Tell everyone that you are recording, and make sure they agree.</p>
    {#if meeting.starting}
      <p class="muted">Starting… macOS may ask for your permission.</p>
    {:else}
      <div class="choices">
        {#if meeting.state?.callSupported}
          <button onclick={() => start('call')} title="Records your microphone and the sound of the Mac">Record a video call</button>
        {/if}
        <button onclick={() => start('room')} title="Records the microphone only">Record the room</button>
        <button class="ghost" onclick={() => (asking = false)}>Cancel</button>
      </div>
      {#if meeting.state && !meeting.state.callSupported}<p class="muted">Recording video calls needs macOS 14.2 or later.</p>{/if}
    {/if}
    {#if meeting.error}<p class="error" role="alert">{meeting.error}</p>{/if}
  </div>
{/if}

<style>
  .record { color: var(--text-soft); }
  .ask { padding: 8px 12px; background: var(--bg-sunken); border-radius: var(--radius); }
  .choices { display: flex; flex-wrap: wrap; gap: 6px; }
  p { margin: 0 0 6px; }
  .choices + p, .error { margin: 6px 0 0; }
  .error { color: var(--sun); }
</style>

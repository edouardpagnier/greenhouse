<!-- The meetings of a topic. -->
<script lang="ts">
  import { MeetingService, type MeetingInfo, type TopicView } from '../api'
  import { clockTime, meetingLabel } from '../format'
  import { meeting } from '../meeting.svelte'
  import RecordMeeting from './RecordMeeting.svelte'

  let { topic }: { topic: TopicView } = $props()

  let items = $state<MeetingInfo[]>([])
  let open = $state(false)
  let removing = $state('')
  let error = $state('')
  let loads = 0

  async function load(id: string) {
    const n = ++loads
    try {
      const list = (await MeetingService.List(id)) ?? []
      if (n === loads) items = list
    } catch (e) {
      if (n === loads) error = String(e)
    }
  }

  let id = $derived(topic.id)
  let recording = $derived(meeting.state?.recording ?? false)
  $effect(() => {
    void id
    items = []
    removing = error = ''
  })
  // Also when a recording starts or ends, wherever it was asked.
  $effect(() => {
    void recording
    void load(id)
  })

  async function run(action: () => Promise<unknown>) {
    try {
      await action()
      error = ''
    } catch (e) {
      error = e instanceof Error ? e.message : String(e)
    }
  }

  const remove = (m: string) =>
    run(async () => {
      await MeetingService.Delete(m)
      removing = ''
      await load(id)
    })
</script>

<section>
  <div class="head">
    {#if items.length}
      <button class="ghost toggle" onclick={() => (open = !open)} aria-expanded={open}>{open ? '▾' : '▸'} Meetings {items.length}</button>
    {/if}
    {#key id}<RecordMeeting topicId={id} onstarted={() => (open = true)} />{/key}
  </div>
  {#if open && items.length}
    <ul>
      {#each items as m (m.id)}
        <li>
          <span>{meetingLabel(m.startedAt)}</span>
          {#if m.recording}
            <span class="chip bud">recording</span>
          {:else}
            <span class="faint">{clockTime(m.durationMs)} · {m.mode === 'call' ? 'video call' : 'room'}</span>
            <span class="actions">
              {#if removing === m.id}
                <span class="muted">Delete this recording for good?</span>
                <button onclick={() => remove(m.id)}>Delete</button>
                <button class="ghost" onclick={() => (removing = '')}>Keep</button>
              {:else}
                <button class="ghost" onclick={() => run(() => MeetingService.Reveal(m.id))}>Show audio files</button>
                <button class="ghost" onclick={() => (removing = m.id)}>Delete…</button>
              {/if}
            </span>
          {/if}
        </li>
      {/each}
    </ul>
  {/if}
  {#if error}<p class="error" role="alert">{error}</p>{/if}
</section>

<style>
  .head { display: flex; align-items: flex-start; gap: 10px; }
  .head > :global(.record:first-child) { padding-left: 0; }
  .toggle { padding-left: 0; color: var(--text-soft); }
  ul { list-style: none; margin: 4px 0 0; padding: 0; max-height: 20vh; overflow: auto; }
  li { display: flex; align-items: center; gap: 10px; min-height: 30px; border-top: 1px solid var(--line); }
  .actions { margin-left: auto; display: flex; align-items: center; gap: 4px; }
  .error { margin: 4px 0 0; color: var(--sun); }
</style>

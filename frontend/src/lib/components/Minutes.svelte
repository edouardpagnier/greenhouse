<!-- The minutes of a meeting, written by Claude. Everything is editable; emptying an entry removes it.
     Claude can change them from the topic's session: they are shown again, with Undo. -->
<script lang="ts">
  import { onMount } from 'svelte'
  import { Clipboard, Events } from '@wailsio/runtime'
  import { MinutesService, TopicService, type Action, type MeetingInfo, type Minutes, type TopicView } from '../api'
  import { meetingLabel, minutesText } from '../format'
  import { grow } from '../grow'

  let { meeting, topic, onclose }: { meeting: MeetingInfo; topic: TopicView; onclose: () => void } = $props()

  let participants = $state<string[]>([])
  let summary = $state('')
  let decisions = $state<string[]>([])
  let actions = $state<Action[]>([])
  let loaded = $state(false)
  let error = $state('')
  let copied = $state(false)
  let again = $state(false)
  let planting = $state(false)
  /** Claude changed them, and the change can be undone. */
  let changed = $state(false)
  let saving: Promise<unknown> = Promise.resolve()

  const message = (e: unknown) => (e instanceof Error ? e.message : String(e))
  const current = (): Minutes => ({
    participants: [...participants],
    summary,
    decisions: decisions.filter((d) => d.trim()),
    actions: actions.filter((a) => a.task.trim()).map((a) => ({ ...a })),
  })

  async function load() {
    try {
      const m = await MinutesService.Open(meeting.id)
      participants = m.participants ?? []
      summary = m.summary
      decisions = m.decisions ?? []
      actions = m.actions ?? []
      loaded = true
      changed = await MinutesService.Changed(meeting.id)
    } catch (e) {
      error = message(e)
    }
  }

  onMount(() => {
    void load()
    return Events.On('minutes:edited', async (ev: { data: string }) => {
      if (ev.data !== meeting.id) return
      await saving
      await load()
    })
  })

  async function undo() {
    try {
      await saving
      await MinutesService.Undo(meeting.id)
      await load()
    } catch (e) {
      error = message(e)
    }
  }

  /** Saves in order, so that the last change wins. */
  function save() {
    const next = current()
    changed = false // the user's edit cannot be undone that way
    saving = saving
      .then(() => MinutesService.Save(meeting.id, next))
      .then(() => (error = ''))
      .catch((e) => (error = `Not saved: ${message(e)}`))
  }
  function editParticipants(text: string) {
    participants = text.split(/[,;\n]/).map((p) => p.trim()).filter(Boolean)
    save()
  }
  function editDecision(i: number, text: string) {
    decisions = text.trim() ? decisions.with(i, text) : decisions.toSpliced(i, 1)
    save()
  }
  function editAction(i: number, change: Partial<Action>) {
    const next = { ...actions[i], ...change }
    actions = next.task.trim() || change.task === undefined ? actions.with(i, next) : actions.toSpliced(i, 1)
    save()
  }

  /** An action becomes a cutting of the meeting's topic. */
  async function cutting(i: number) {
    const a = actions[i]
    planting = true
    try {
      const title = a.task.length > 200 ? a.task.slice(0, 199) + '…' : a.task
      await TopicService.AddCutting(topic.id, a.owner ? `${title} (${a.owner})` .slice(0, 200) : title, '', a.due)
      editAction(i, { planted: true })
    } catch (e) {
      error = message(e)
    } finally {
      planting = false
    }
  }

  /** An action becomes a topic of the same greenhouse. */
  async function plant(i: number) {
    const a = actions[i]
    planting = true
    try {
      const title = a.task.length > 200 ? a.task.slice(0, 199) + '…' : a.task
      const planted = await TopicService.Plant(topic.greenhouseId, title, 'week')
      editAction(i, { planted: true })
      const from = `From the meeting of ${meetingLabel(meeting.startedAt)}, in “${topic.title}”.`
      await TopicService.Update(planted.id, {
        notes: [a.task === title ? '' : a.task, a.owner && `Owner: ${a.owner}`, from].filter(Boolean).join('\n\n'),
        dueDate: a.due,
      })
    } catch (e) {
      error = message(e)
    } finally {
      planting = false
    }
  }

  async function rewrite() {
    try {
      await saving
      await MinutesService.Write(meeting.id)
      onclose()
    } catch (e) {
      error = message(e)
    }
  }

  async function copy() {
    try {
      await Clipboard.SetText(minutesText(current(), meeting.startedAt, meeting.language))
      copied = true
      setTimeout(() => (copied = false), 2000)
    } catch (e) {
      error = message(e)
    }
  }
</script>

<section class="minutes" aria-label="Minutes">
  <header>
    <strong>{meetingLabel(meeting.startedAt)}</strong>
    <span class="faint">written by Claude, check them</span>
    <span class="spacer"></span>
    {#if again}
      <span class="muted">Replace these minutes? The transcript is sent to Claude again.</span>
      <button onclick={rewrite}>Replace</button>
      <button class="ghost" onclick={() => (again = false)}>Keep</button>
    {:else}
      <button class="ghost" onclick={() => (again = true)}>Write again…</button>
      <button class="ghost" onclick={copy} disabled={!loaded}>{copied ? 'Copied' : 'Copy all'}</button>
      <button class="ghost" onclick={onclose}>Close</button>
    {/if}
  </header>
  {#if error}<p class="error" role="alert">{error}</p>{/if}
  {#if changed}
    <p class="changed" role="status"><span>Claude changed these minutes.</span><button class="ghost" onclick={undo}>Undo</button><button class="ghost" aria-label="Keep the change" onclick={() => (changed = false)}>Keep</button></p>
  {/if}
  {#if loaded}
    <div class="text">
      <h3>Participants</h3>
      <textarea rows="1" use:grow={participants.join(', ')} aria-label="Participants" placeholder="Names, separated by commas" value={participants.join(', ')}
        onchange={(e) => editParticipants(e.currentTarget.value)}></textarea>

      <h3>Summary</h3>
      <textarea rows="1" use:grow={summary} aria-label="Summary" value={summary}
        onchange={(e) => ((summary = e.currentTarget.value), save())}></textarea>

      <h3>Decisions <button class="ghost" aria-label="Add a decision" onclick={() => (decisions = [...decisions, ''])}>+</button></h3>
      {#each decisions as d, i (i)}
        <textarea rows="1" use:grow={d} aria-label="Decision {i + 1}" value={d} onchange={(e) => editDecision(i, e.currentTarget.value)}></textarea>
      {:else}
        <p class="faint">None</p>
      {/each}

      <h3>
        Actions
        <button class="ghost" aria-label="Add an action" onclick={() => (actions = [...actions, { task: '', owner: '', due: '', planted: false }])}>+</button>
      </h3>
      {#each actions as a, i (i)}
        <div class="action">
          <textarea rows="1" use:grow={a.task} aria-label="Action {i + 1}" value={a.task} onchange={(e) => editAction(i, { task: e.currentTarget.value })}></textarea>
          <input type="text" aria-label="Owner of action {i + 1}" placeholder="Owner" value={a.owner} onchange={(e) => editAction(i, { owner: e.currentTarget.value })} />
          <input type="date" aria-label="Due date of action {i + 1}" value={a.due} onchange={(e) => editAction(i, { due: e.currentTarget.value })} />
          {#if a.planted}
            <span class="muted planted">Planted</span>
          {:else}
            <button onclick={() => cutting(i)} disabled={planting || !a.task.trim()} aria-label="Plant action {i + 1}" title="Add it to this topic, as a cutting">Plant</button>
            <button class="ghost" onclick={() => plant(i)} disabled={planting || !a.task.trim()} aria-label="New topic from action {i + 1}" title="Make it a topic of its own">New topic</button>
          {/if}
        </div>
      {:else}
        <p class="faint">None</p>
      {/each}
    </div>
  {/if}
</section>

<style>
  .minutes { flex: 1; min-height: 160px; display: flex; flex-direction: column; border: 1px solid var(--line); border-radius: var(--radius); overflow: hidden; }
  header { display: flex; flex-wrap: wrap; align-items: center; gap: 8px; min-height: 32px; padding: 2px 8px 2px 12px; border-bottom: 1px solid var(--line); background: var(--bg-sunken); }
  .spacer { flex: 1; }
  .text { container-type: inline-size; flex: 1; overflow: auto; padding: 8px 12px; }
  h3 { display: flex; align-items: center; gap: 4px; min-height: 26px; margin: 6px 0 2px; font-size: 13px; }
  h3 button { padding: 0 7px; }
  p { margin: 0 6px; }
  textarea { display: block; width: 100%; resize: none; border-color: transparent; background: transparent; padding: 4px 6px; overflow: hidden; }
  textarea:hover, textarea:focus, textarea:placeholder-shown { border-color: var(--line); background: var(--bg-elev); }
  .action { display: grid; grid-template-columns: 1fr 120px 130px 64px; align-items: start; gap: 6px; padding: 2px 0; }
  @container (max-width: 560px) {
    .action { grid-template-columns: minmax(0, 1fr) 124px auto; padding-bottom: 8px; }
    .action textarea { grid-column: 1 / -1; }
  }
  .planted { padding: 5px 0; text-align: center; }
  .error { margin: 6px 12px 0; color: var(--sun); }
  .changed { display: flex; align-items: center; gap: 6px; margin: 8px 12px 0; padding: 4px 6px 4px 12px; border-radius: 10px; background: var(--leaf-soft); }
  .changed span { flex: 1; }
</style>

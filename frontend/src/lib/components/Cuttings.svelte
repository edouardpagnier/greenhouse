<!-- The cuttings of a topic: small tasks inside it. The topic is as urgent as
     its most urgent open cutting. Click one to set its day and due date. -->
<script lang="ts">
  import { TopicService, type CuttingPatch, type CuttingView } from '../api'
  import { dayLabel, dueLabel, localDay } from '../format'

  let { topicId, active = true, revision = 0 }: { topicId: string; active?: boolean; revision?: unknown } = $props()

  let cuttings = $state.raw<CuttingView[]>([])
  let title = $state('')
  let open = $state('') // the cutting being edited
  let error = $state('')

  const message = (e: unknown) => (e instanceof Error ? e.message : String(e))
  const todo = $derived(cuttings.filter((c) => !c.done).length)

  async function load() {
    try {
      cuttings = (await TopicService.Cuttings(topicId)) ?? []
    } catch (e) {
      error = message(e)
    }
  }

  $effect(() => {
    void topicId
    void revision // the topic changed: the gardener or a meeting may have added one
    void load()
  })

  async function run(action: () => Promise<unknown>) {
    try {
      await action()
      error = ''
    } catch (e) {
      error = message(e)
    }
    await load()
  }

  function add(e: SubmitEvent) {
    e.preventDefault()
    const t = title.trim()
    if (!t) return
    title = ''
    void run(() => TopicService.AddCutting(topicId, t, '', ''))
  }

  const update = (c: CuttingView, p: CuttingPatch) => run(() => TopicService.UpdateCutting(c.id, p))

  function when(c: CuttingView): string {
    const parts = []
    if (c.next) parts.push(c.next <= localDay() ? (c.next < localDay() ? `was for ${dayLabel(c.next)}` : 'today') : dayLabel(c.next))
    if (c.due) parts.push(dueLabel(c.due))
    return parts.join(' · ')
  }
</script>

<section class="cuttings" aria-label="Cuttings">
  <h3>Cuttings{#if todo}<span class="count">{todo}</span>{/if}</h3>
  <ul>
    {#each cuttings as c (c.id)}
      <li class:done={c.done} class:now={c.now && !c.done}>
        <div class="row">
          <input type="checkbox" checked={c.done} disabled={!active} aria-label="Done: {c.title}"
            onchange={(e) => run(() => TopicService.DoneCutting(c.id, e.currentTarget.checked))} />
          <button class="title" disabled={!active} onclick={() => (open = open === c.id ? '' : c.id)} aria-expanded={open === c.id}>
            {c.title}
            {#if when(c)}<small>{when(c)}</small>{/if}
          </button>
        </div>
        {#if open === c.id && active}
          <div class="edit">
            <input type="text" aria-label="Title of the cutting" value={c.title} maxlength="200"
              onchange={(e) => update(c, { title: e.currentTarget.value })} />
            <label>For <input type="date" aria-label="Day of the cutting" value={c.next} onchange={(e) => update(c, { next: e.currentTarget.value })} /></label>
            <label>Due <input type="date" aria-label="Due date of the cutting" value={c.due} onchange={(e) => update(c, { due: e.currentTarget.value })} /></label>
            <button class="ghost" onclick={() => update(c, { next: 'today' })}>Today</button>
            <button class="ghost" onclick={() => run(() => TopicService.RemoveCutting(c.id))}>Delete</button>
          </div>
        {/if}
      </li>
    {/each}
  </ul>
  {#if active}
    <form onsubmit={add}>
      <input type="text" bind:value={title} maxlength="200" aria-label="New cutting" placeholder="Add a cutting: a small task of this topic" />
    </form>
  {/if}
  {#if error}<p class="error" role="alert">{error}</p>{/if}
</section>

<style>
  .cuttings { padding: 4px 0 10px; }
  h3 { margin: 0 0 4px; font-size: 12px; color: var(--text-soft); display: flex; align-items: center; gap: 6px; }
  .count { font-size: 11px; color: var(--text-faint); font-weight: normal; }
  ul { list-style: none; margin: 0; padding: 0; }
  li { border-radius: 6px; }
  .row { display: flex; align-items: center; gap: 8px; min-height: 28px; }
  .title { flex: 1; text-align: left; background: none; border: none; padding: 3px 0; font-size: 13px; color: var(--text); cursor: pointer; display: flex; flex-wrap: wrap; gap: 2px 8px; align-items: baseline; }
  .title small { font-size: 11px; color: var(--text-faint); }
  .now .title small { color: var(--sun); }
  .done .title { color: var(--text-faint); text-decoration: line-through; }
  .edit { display: flex; flex-wrap: wrap; align-items: center; gap: 6px 10px; padding: 4px 0 8px 26px; font-size: 12px; }
  .edit input[type='text'] { flex: 1 1 100%; }
  .edit label { display: inline-flex; align-items: center; gap: 4px; color: var(--text-soft); }
  form input { width: 100%; font-size: 13px; }
  .error { color: var(--sun); font-size: 12px; }
</style>

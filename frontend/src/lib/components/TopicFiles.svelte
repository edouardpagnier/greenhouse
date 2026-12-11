<!-- The documents that Claude made or presented in the topic's sessions, kept
     across sessions. A click opens one; the cross deletes one that Claude made
     (to the Trash), and only takes out of the topic a file of the user. -->
<script lang="ts">
  import { FilesService, type TopicFile } from '../api'
  import { ago } from '../format'

  let { topicId, files, onchange }: { topicId: string; files: TopicFile[]; onchange: () => void } = $props()

  let problem = $state('')
  let note = $state('')
  let thumbs = $state<Record<string, string>>({})

  const colours: Record<string, string> = {
    pdf: '#e0645a', doc: '#4f86e0', sheet: '#3aa865', slides: '#e48a2c', image: '#9a62d6', text: '#7d9187', web: '#2fa3c0', media: '#d85b93',
  }
  const label = (f: TopicFile) => (f.name.includes('.') ? f.name.slice(f.name.lastIndexOf('.') + 1) : '').toUpperCase().slice(0, 4)
  const size = (n: number) => (n < 1024 ? `${n} B` : n < 1 << 20 ? `${Math.round(n / 1024)} KB` : `${(n / (1 << 20)).toFixed(1)} MB`)
  const folder = (f: TopicFile) => f.path.split('/').slice(-2, -1)[0] ?? ''
  const where = (f: TopicFile) =>
    f.gone ? 'No longer on disk' : f.tooLarge ? 'In a temporary folder, too large to keep' : f.copied ? 'Kept by Greenhouse' : `In ${folder(f)}`

  // Thumbnails of images, loaded once per version.
  $effect(() => {
    for (const f of files) {
      const key = `${f.path}@${f.modified}`
      if (f.kind !== 'image' || f.gone || key in thumbs) continue
      thumbs[key] = ''
      FilesService.Image(topicId, f.path).then((url) => (thumbs[key] = url)).catch(() => {})
    }
  })

  async function open(f: TopicFile, reveal: boolean) {
    problem = ''
    try {
      await FilesService.Open(topicId, f.path, reveal)
    } catch (e) {
      problem = `${f.name} could not be opened: ${String(e)}`
    }
  }

  async function remove(f: TopicFile) {
    problem = note = ''
    try {
      await FilesService.Remove(topicId, f.path)
      if (f.created && !f.gone) note = `${f.name} is in the Trash.`
      onchange()
    } catch (e) {
      problem = `${f.name} could not be removed: ${String(e)}`
    }
  }
</script>

<section class="files" aria-label="Files">
  {#if files.length === 0}
    <p class="empty">The documents Claude makes for this topic will be kept here, from every session.</p>
  {:else}
    <ul>
      {#each files as f (f.path)}
        {@const thumb = thumbs[`${f.path}@${f.modified}`]}
        <li class:gone={f.gone} style:--kind={colours[f.kind] ?? colours.text}>
          <button class="open" title={f.gone ? f.path : `Open ${f.name}`} onclick={() => open(f, false)} disabled={f.gone}>
            <span class="preview">
              {#if thumb}<img src={thumb} alt="" />
              {:else}
                <svg class="page" viewBox="0 0 28 34" aria-hidden="true">
                  <path d="M3 1.5h15l8.5 8.5v20.5a2 2 0 0 1-2 2H3a2 2 0 0 1-2-2v-27a2 2 0 0 1 2-2Z" />
                  <path class="fold" d="M18 1.5V8a2 2 0 0 0 2 2h6.5" />
                  <text x="13.5" y="25" text-anchor="middle">{label(f)}</text>
                </svg>
              {/if}
            </span>
            <span class="text">
              <span class="name">{f.name}</span>
              <span class="meta">{where(f)} · {size(f.size)} · {ago(f.addedAt)}</span>
            </span>
          </button>
          {#if !f.gone}
            <button class="reveal" title="Show in Finder" aria-label={`Show ${f.name} in Finder`} onclick={() => open(f, true)}>
              <svg viewBox="0 0 20 20" width="15" height="15" aria-hidden="true"><path d="M2.5 5.5a1.5 1.5 0 0 1 1.5-1.5h3.6l1.6 1.8H16a1.5 1.5 0 0 1 1.5 1.5v7.2a1.5 1.5 0 0 1-1.5 1.5H4a1.5 1.5 0 0 1-1.5-1.5Z" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linejoin="round" /></svg>
            </button>
          {/if}
          <button class="remove" title={f.created ? 'Delete: Claude made it. It goes to the Trash' : 'Remove from the topic: your file stays on disk'} aria-label={f.created ? `Delete ${f.name}` : `Remove ${f.name}`} onclick={() => remove(f)}>
            <svg viewBox="0 0 12 12" width="10" height="10" aria-hidden="true"><path d="M2 2l8 8M10 2l-8 8" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" /></svg>
          </button>
        </li>
      {/each}
    </ul>
  {/if}
  {#if note}<p class="note" role="status">{note}</p>{/if}
  {#if problem}<p class="problem" role="alert">{problem}</p>{/if}
</section>

<style>
  .empty { margin: 4px 0; color: var(--text-soft); }
  ul { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: 8px; }
  li { position: relative; display: flex; align-items: stretch; border-radius: 12px; background: var(--bg-elev); box-shadow: inset 0 0 0 1px var(--line); }
  li:hover { box-shadow: inset 0 0 0 1px color-mix(in srgb, var(--kind) 55%, transparent); }
  button { border: 0; background: none; color: inherit; border-radius: 12px; }
  .open { flex: 1; min-width: 0; display: flex; align-items: center; gap: 12px; padding: 8px 30px 8px 8px; text-align: left; }
  .open:not(:disabled):hover, .reveal:hover { background: var(--hover); }
  .preview { flex: none; width: 52px; height: 44px; display: grid; place-items: center; border-radius: 8px; overflow: hidden; background: color-mix(in srgb, var(--kind) 10%, transparent); }
  .preview img { width: 100%; height: 100%; object-fit: cover; }
  .page { width: 26px; height: 32px; }
  .page path { fill: color-mix(in srgb, var(--kind) 16%, transparent); stroke: var(--kind); stroke-width: 1.5; stroke-linejoin: round; }
  .page .fold { fill: none; }
  .page text { fill: var(--kind); font: 700 7.5px var(--font); letter-spacing: 0.2px; }
  .text { min-width: 0; display: flex; flex-direction: column; gap: 2px; }
  .name { font-size: 15px; font-weight: 600; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .meta { font-size: 13px; color: var(--text-soft); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .gone .name, .gone .preview { opacity: .55; }
  .reveal { flex: none; display: grid; place-items: center; padding: 0 12px; margin-right: 22px; color: var(--text-faint); }
  .reveal:hover { color: var(--text); }
  .remove { position: absolute; top: 4px; right: 4px; width: 22px; height: 22px; display: grid; place-items: center; padding: 0; border-radius: 50%; color: var(--text-faint); }
  .remove:hover { background: var(--hover); color: var(--text); }
  .note { margin: 8px 0 0; color: var(--text-soft); }
  .problem { margin: 8px 0 0; color: var(--sun); }
</style>

<!-- Documents that Claude worked on or talked about: a click opens them with
     their app; the folder shows them in the Finder. -->
<script lang="ts">
  import { TerminalService, type ConversationFile } from '../api'

  let { sessionId, files, onproblem }: { sessionId: string; files: ConversationFile[]; onproblem: (text: string) => void } = $props()

  const colours: Record<string, string> = {
    pdf: '#ff8f85', doc: '#8db6ff', sheet: '#7fd6a0', slides: '#ffb86b', image: '#d3a6ff', text: '#b8c9be', web: '#7fd3ea', media: '#ff9cc4',
  }
  const label = (f: ConversationFile) => {
    const ext = f.name.includes('.') ? f.name.slice(f.name.lastIndexOf('.') + 1) : ''
    return ext.toUpperCase().slice(0, 4)
  }

  async function open(f: ConversationFile, reveal: boolean) {
    try {
      await TerminalService.OpenFile(sessionId, f.path, reveal)
    } catch (e) {
      onproblem(`${f.name} could not be opened: ${String(e)}`)
    }
  }
</script>

<div class="files">
  {#each files as f (f.path)}
    <div class="file" style:--kind={colours[f.kind] ?? colours.text}>
      <button class="open" title={`Open ${f.path}`} onclick={() => open(f, false)}>
        <svg class="page" viewBox="0 0 28 34" aria-hidden="true">
          <path d="M3 1.5h15l8.5 8.5v20.5a2 2 0 0 1-2 2H3a2 2 0 0 1-2-2v-27a2 2 0 0 1 2-2Z" />
          <path class="fold" d="M18 1.5V8a2 2 0 0 0 2 2h6.5" />
          <text x="13.5" y="25" text-anchor="middle">{label(f)}</text>
        </svg>
        <span class="name">{f.name}</span>
      </button>
      <button class="reveal" title="Show in Finder" aria-label={`Show ${f.name} in Finder`} onclick={() => open(f, true)}>
        <svg viewBox="0 0 20 20" width="15" height="15" aria-hidden="true"><path d="M2.5 5.5a1.5 1.5 0 0 1 1.5-1.5h3.6l1.6 1.8H16a1.5 1.5 0 0 1 1.5 1.5v7.2a1.5 1.5 0 0 1-1.5 1.5H4a1.5 1.5 0 0 1-1.5-1.5Z" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linejoin="round" /></svg>
      </button>
    </div>
  {/each}
</div>

<style>
  .files { display: flex; flex-wrap: wrap; gap: 8px; }
  .file { display: flex; align-items: stretch; max-width: 100%; border-radius: 10px; background: var(--bg-elev); box-shadow: inset 0 0 0 1px var(--line); }
  .file:hover { box-shadow: inset 0 0 0 1px color-mix(in srgb, var(--kind) 55%, transparent); }
  button { border: 0; background: none; color: inherit; border-radius: 10px; }
  .open { display: flex; align-items: center; gap: 9px; min-width: 0; padding: 6px 4px 6px 8px; }
  .open:hover, .reveal:hover { background: var(--hover); }
  .page { flex: none; width: 23px; height: 28px; }
  .page path { fill: color-mix(in srgb, var(--kind) 16%, transparent); stroke: var(--kind); stroke-width: 1.5; stroke-linejoin: round; }
  .page .fold { fill: none; }
  .page text { fill: var(--kind); font: 700 7.5px var(--font); letter-spacing: 0.2px; }
  .name { font-size: 14px; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; max-width: 280px; }
  .reveal { display: grid; place-items: center; padding: 0 9px; color: var(--text-faint); }
  .reveal:hover { color: var(--text); }
</style>

<!-- Images of the conversation: previews, charts, screenshots. A click shows one
     large; from there it opens in its app or in the Finder. -->
<script module lang="ts">
  import { TerminalService, type ConversationFile } from '../api'

  /** Loaded images, by path and version. */
  const loaded = new Map<string, Promise<string>>()
  function load(sessionId: string, f: ConversationFile): Promise<string> {
    const key = `${f.path}\n${f.modified}`
    let p = loaded.get(key)
    if (!p) {
      p = TerminalService.Image(sessionId, f.path)
      p.catch(() => loaded.delete(key)) // tried again next time
      loaded.set(key, p)
      if (loaded.size > 200) loaded.delete(loaded.keys().next().value!)
    }
    return p
  }
</script>

<script lang="ts">
  let { sessionId, images, onproblem, onshown }: { sessionId: string; images: ConversationFile[]; onproblem: (text: string) => void; onshown?: () => void } = $props()

  let large = $state<{ file: ConversationFile; src: string }>()
  let dialog = $state<HTMLDialogElement>()

  $effect(() => {
    if (large) dialog?.showModal()
  })

  async function open(f: ConversationFile, reveal: boolean) {
    try {
      await TerminalService.OpenFile(sessionId, f.path, reveal)
    } catch (e) {
      onproblem(`${f.name} could not be opened: ${String(e)}`)
    }
  }
</script>

<div class="images" class:one={images.length === 1}>
  {#each images as f (f.path + f.modified)}
    {#await load(sessionId, f)}
      <div class="thumb waiting" title={f.name}></div>
    {:then src}
      <button class="thumb" title={f.name} onclick={() => (large = { file: f, src })}><img {src} alt={f.name} onload={onshown} /></button>
    {:catch}
      <div class="thumb missing" title={f.path}>{f.name}</div>
    {/await}
  {/each}
</div>

{#if large}
  <dialog bind:this={dialog} onclose={() => (large = undefined)} onclick={(e) => { if (e.target === dialog) dialog?.close() }}>
    <img src={large.src} alt={large.file.name} />
    <div class="bar">
      <span title={large.file.path}>{large.file.name}</span>
      <button onclick={() => open(large!.file, true)}>Show in Finder</button>
      <button onclick={() => open(large!.file, false)}>Open</button>
      <button class="primary" onclick={() => dialog?.close()}>Close</button>
    </div>
  </dialog>
{/if}

<style>
  .images { display: flex; flex-wrap: wrap; gap: 10px; }
  .thumb { padding: 0; border: 0; border-radius: 10px; overflow: hidden; background: var(--bg-elev); box-shadow: inset 0 0 0 1px var(--line); display: block; }
  .thumb img { display: block; height: 150px; max-width: 280px; object-fit: contain; background: #fff1; }
  .one .thumb img { height: auto; max-height: 340px; max-width: min(100%, 560px); }
  .thumb:hover { box-shadow: 0 0 0 2px var(--leaf); }
  .one .thumb { max-width: 100%; }
  .waiting { width: 200px; height: 150px; }
  .missing { height: 60px; padding: 0 14px; display: grid; place-items: center; color: var(--text-faint); font-size: 13px; }
  dialog { padding: 0; border: 0; border-radius: 14px; background: var(--bg); color: var(--text); max-width: 92vw; max-height: 92vh; display: flex; flex-direction: column; box-shadow: 0 20px 60px #0009; }
  dialog:not([open]) { display: none; }
  dialog::backdrop { background: #000a; }
  dialog img { display: block; max-width: 92vw; max-height: calc(92vh - 56px); object-fit: contain; min-height: 0; }
  .bar { display: flex; align-items: center; gap: 8px; padding: 10px 12px 10px 16px; border-top: 1px solid var(--line); font-size: 14px; }
  .bar span { flex: 1; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; color: var(--text-soft); }
  .bar button { background: var(--bg-elev); border-color: var(--line); }
  .bar button.primary { background: var(--leaf); color: var(--on-leaf); }
</style>

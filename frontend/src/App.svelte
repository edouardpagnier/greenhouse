<script lang="ts">
  import { onMount } from 'svelte'
  import Tray from './routes/Tray.svelte'
  import { topics } from './lib/topics.svelte'

  // The main window (and xterm.js) is loaded on demand: the menu bar
  // window stays light.
  const loadMain = () => import('./routes/Main.svelte')

  // Each native window loads its own route (see internal/desktop/shell.go).
  let route = $state(location.hash.replace(/^#\/?/, ''))

  onMount(() => {
    const onHash = () => (route = location.hash.replace(/^#\/?/, ''))
    window.addEventListener('hashchange', onHash)
    const stop = topics.start()
    return () => {
      window.removeEventListener('hashchange', onHash)
      stop()
    }
  })
</script>

{#if route === 'tray'}
  <Tray />
{:else}
  {#await loadMain() then { default: Main }}
    <Main />
  {/await}
{/if}

<script lang="ts">
  import { onMount } from 'svelte'
  import Gardener from './routes/Gardener.svelte'
  import Tray from './routes/Tray.svelte'
  import { meeting } from './lib/meeting.svelte'
  import { topics } from './lib/topics.svelte'

  // The main window (and xterm.js) is loaded on demand: the menu bar
  // window stays light.
  const loadMain = () => import('./routes/Main.svelte')

  // Internal page to tune the plants, left out of production builds.
  const loadDemo = import.meta.env.DEV ? () => import('./routes/Demo.svelte') : undefined

  // Each native window loads its own route (see internal/desktop/shell.go).
  let route = $state(location.hash.replace(/^#\/?/, ''))

  onMount(() => {
    const onHash = () => (route = location.hash.replace(/^#\/?/, ''))
    window.addEventListener('hashchange', onHash)
    const stop = topics.start()
    const stopMeeting = meeting.start()
    return () => {
      window.removeEventListener('hashchange', onHash)
      stop()
      stopMeeting()
    }
  })
</script>

{#if route === 'tray'}
  <Tray />
{:else if route === 'gardener'}
  <Gardener />
{:else if route === 'demo' && loadDemo}
  {#await loadDemo() then { default: Demo }}
    <Demo />
  {/await}
{:else}
  {#await loadMain() then { default: Main }}
    <Main />
  {/await}
{/if}

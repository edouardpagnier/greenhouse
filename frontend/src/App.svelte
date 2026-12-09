<script lang="ts">
  import { onMount } from 'svelte'
  import Main from './routes/Main.svelte'
  import Tray from './routes/Tray.svelte'
  import { topics } from './lib/topics.svelte'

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
  <Main />
{/if}

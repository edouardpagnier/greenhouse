<!--
  Internal page to tune the plants: every size at every vigor. With `wails3 dev` or `npm run dev` running,
  open http://127.0.0.1:9245/#/demo in a browser.
-->
<script lang="ts">
  import { SIZES } from '../lib/geometry'
  import Plant from '../lib/components/Plant.svelte'

  const VIGORS = [1, 0.8, 0.65, 0.5, 0.35, 0.25, 0.15]
  let seed = $state(1)
  let bud = $state(false)
</script>

<div class="demo">
  <p class="controls">
    <button onclick={() => seed++}>Other seeds</button>
    <label><input type="checkbox" bind:checked={bud} /> Bud</label>
  </p>
  <table>
    <thead>
      <tr><th></th>{#each VIGORS as v (v)}<th>{v}</th>{/each}</tr>
    </thead>
    <tbody>
      {#each SIZES as size, i (size)}
        <tr>
          <th>{size}</th>
          {#each VIGORS as vigor (vigor)}
            {@const topic = { id: `${seed}-${i}`, size, vigor, bud }}
            <td><div><Plant {topic} height={130} pot /><Plant {topic} height={28} /></div></td>
          {/each}
        </tr>
      {/each}
    </tbody>
  </table>
</div>

<style>
  .demo { height: 100%; overflow: auto; padding: 16px; }
  .controls { display: flex; gap: 14px; align-items: center; margin: 0 0 8px; }
  th { font-weight: 500; color: var(--text-soft); }
  td div { display: flex; align-items: flex-end; }
</style>

<!-- Compact window attached to the menu bar icon. -->
<script lang="ts">
  import { AppService } from '../lib/api'
  import { topics } from '../lib/topics.svelte'
  import TopicList from '../lib/components/TopicList.svelte'
  import GreenhouseSwitcher from '../lib/components/GreenhouseSwitcher.svelte'
  import RecordingBar from '../lib/components/RecordingBar.svelte'
  import RecordMeeting from '../lib/components/RecordMeeting.svelte'
  import { meeting } from '../lib/meeting.svelte'
  import PlantInput from '../lib/components/PlantInput.svelte'

  let buds = $derived(topics.active.filter((t) => t.bud).length)
</script>

<div class="tray">
  <header>
    <strong>Greenhouse</strong>
    {#if buds}<span class="chip bud">{buds} waiting for you</span>{/if}
    <button class="ghost open" onclick={() => AppService.ShowMain()}>Open</button>
  </header>
  {#if topics.greenhouses.length > 1}<div class="switch"><GreenhouseSwitcher /></div>{/if}
  <div class="plant-box"><PlantInput /></div>
  <div class="list">
    {#if topics.loaded && topics.visible.length === 0}
      <p class="faint empty">Nothing growing yet.</p>
    {/if}
    <TopicList items={topics.visible} compact onselect={(id) => AppService.OpenTopic(id)} />
  </div>
  <div class="meeting">
    <RecordingBar onopen={(id) => AppService.OpenTopic(id)} />
    {#if !meeting.state?.recording}<RecordMeeting />{/if}
  </div>
  <footer>
    <button class="ghost faint" onclick={() => AppService.OpenSettings()}>Settings</button>
    <button class="ghost faint" onclick={() => AppService.Quit()}>Quit</button>
  </footer>
</div>

<style>
  .tray {
    display: flex;
    flex-direction: column;
    height: 100%;
    background: var(--bg);
    border: 1px solid var(--line);
    border-radius: 10px;
    overflow: hidden;
  }
  header { display: flex; align-items: center; gap: 8px; padding: 10px 12px 6px; }
  .open { margin-left: auto; }
  .switch { padding: 0 8px 4px; }
  .plant-box { padding: 4px 12px 10px; }
  .list { flex: 1; overflow: auto; padding: 0 4px; }
  .empty { padding: 0 12px; }
  .meeting { padding: 4px 8px; border-top: 1px solid var(--line); }
  footer { display: flex; justify-content: space-between; padding: 4px 8px; border-top: 1px solid var(--line); }
</style>

<!-- The colour of a topic's greenhouse, when several are on screen. -->
<script lang="ts">
  import type { TopicView } from '../api'
  import { topics } from '../topics.svelte'

  let { topic }: { topic: Pick<TopicView, 'greenhouseId'> } = $props()

  let greenhouse = $derived(topics.greenhouse(topic.greenhouseId))
</script>

{#if greenhouse && topics.greenhouses.length > 1 && topics.current === ''}
  <span class="dot {greenhouse.color}" title={greenhouse.name}></span>
{/if}

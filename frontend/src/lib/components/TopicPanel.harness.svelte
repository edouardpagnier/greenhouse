<!-- Test only: lets a test change the panel's topic, as the main window does. -->
<script lang="ts">
  import { untrack } from 'svelte'
  import type { TopicView } from '../api'
  import TopicPanel from './TopicPanel.svelte'

  let { initial }: { initial: TopicView } = $props()
  let topic = $state.raw(untrack(() => initial))

  export function show(t: TopicView) {
    topic = t
  }
</script>

<TopicPanel {topic} />

<!-- The one thing worth knowing about a topic at a glance, if any. -->
<script lang="ts">
  import type { TopicView } from '../api'
  import { dueLabel, dueStatus } from '../format'

  let { topic }: { topic: TopicView } = $props()

  let due = $derived(dueStatus(topic.dueDate))
</script>

{#if topic.claudeState === 'waiting_input'}
  <span class="chip bud">waiting</span>
{:else if topic.claudeState === 'done_unread'}
  <span class="chip bud">done</span>
{:else if topic.dormant}
  <span class="chip frost">snoozed</span>
{:else if topic.dueDate}
  <span class="chip" class:sun={due === 'overdue' || due === 'today'}>{dueLabel(topic.dueDate)}</span>
{/if}

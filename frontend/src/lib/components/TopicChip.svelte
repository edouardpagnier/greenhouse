<!-- The one thing worth knowing about a topic at a glance, if any. -->
<script lang="ts">
  import type { TopicView } from '../api'
  import { dayLabel, dueLabel, dueStatus } from '../format'

  let { topic }: { topic: TopicView } = $props()

  let due = $derived(dueStatus(topic.dueDate))
</script>

{#if topic.claudeState === 'waiting_input'}
  <span class="chip bud">waiting</span>
{:else if topic.claudeState === 'done_unread'}
  <span class="chip bud">done</span>
{:else if due === 'overdue' || due === 'today'}
  <span class="chip sun">{dueLabel(topic.dueDate)}</span>
{:else if topic.next && topic.horizon !== 'today'}
  <span class="chip">{dayLabel(topic.next)}</span>
{:else if topic.dueDate}
  <span class="chip">{dueLabel(topic.dueDate)}</span>
{/if}

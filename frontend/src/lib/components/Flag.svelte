<!-- A deadline. Plants are days to work, flags are due dates. -->
<script lang="ts">
  let { label, text = label, onclick }: { label: string; text?: string; onclick?: () => void } = $props()
</script>

{#snippet content()}
  <svg aria-hidden="true" width="11" height="13" viewBox="0 0 11 13"><path d="M1 0V13H2.4V7.5H10.5L8.2 4.2L10.5 1H2.4V0Z" /></svg>
  {#if text}<span>{text}</span>{/if}
{/snippet}

{#if onclick}
  <button class="flag" {onclick} aria-label={label} title={label}>{@render content()}</button>
{:else}
  <span class="flag">{@render content()}</span>
{/if}

<style>
  .flag { display: flex; align-items: center; gap: 5px; min-width: 0; max-width: 100%; padding: 0; border: 0; border-radius: 3px; background: none; color: var(--sun); font-size: 12px; line-height: 1.25; text-align: left; }
  button.flag:hover { background: none; text-decoration: underline; }
  svg { flex: none; fill: currentColor; }
  span span { overflow-wrap: anywhere; }
  button span { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
</style>

<!-- Shows Markdown written by Claude. Only the tokens of marked are used, never
     its HTML: nothing written by Claude becomes a tag, and no image is loaded. -->
<script lang="ts">
  import { marked, type Token, type Tokens } from 'marked'
  import { Browser } from '@wailsio/runtime'

  let { text }: { text: string } = $props()
  let tokens = $derived(marked.lexer(text, { gfm: true }))

  const shown = (t: Token) => t.type !== 'space' && t.type !== 'def'
  const isWeb = (href: string) => /^https?:\/\//i.test(href)
  const entities: Record<string, string> = { '&amp;': '&', '&lt;': '<', '&gt;': '>', '&quot;': '"', '&#39;': "'" }
  const plain = (s: string) => s.replace(/&(amp|lt|gt|quot|#39);/g, (e) => entities[e])
</script>

{#snippet inline(list: Token[] | undefined)}
  {#each list ?? [] as t}
    {#if t.type === 'strong'}<strong>{@render inline(t.tokens)}</strong>
    {:else if t.type === 'em'}<em>{@render inline(t.tokens)}</em>
    {:else if t.type === 'del'}<del>{@render inline(t.tokens)}</del>
    {:else if t.type === 'codespan'}<code>{t.text}</code>
    {:else if t.type === 'br'}<br />
    {:else if t.type === 'link' && isWeb(t.href)}<a href={t.href} title={t.href} onclick={(e) => { e.preventDefault(); void Browser.OpenURL(t.href) }}>{@render inline(t.tokens)}</a>
    {:else if t.type === 'link'}{@render inline(t.tokens)}
    {:else if t.type === 'escape'}{t.text}
    {:else if t.type === 'text' && t.tokens}{@render inline(t.tokens)}
    {:else if t.type === 'text'}{plain(t.text)}
    {:else if t.type === 'image'}{#if isWeb(t.href)}<span class="alt">[{t.text || 'image'}]</span>{/if}<!-- a local one shows below the message -->
    {:else if t.type === 'checkbox'}{t.checked ? '☑ ' : '☐ '}
    {:else}{t.raw}{/if}
  {/each}
{/snippet}

{#snippet blocks(list: Token[])}
  {#each list.filter(shown) as t}
    {#if t.type === 'heading'}<p class="heading" class:big={t.depth < 3} role="heading" aria-level={Math.min(t.depth + 2, 6)}>{@render inline(t.tokens)}</p>
    {:else if t.type === 'paragraph'}<p>{@render inline(t.tokens)}</p>
    {:else if t.type === 'code'}<pre><code>{t.text}</code></pre>
    {:else if t.type === 'blockquote'}<blockquote>{@render blocks(t.tokens ?? [])}</blockquote>
    {:else if t.type === 'hr'}<hr />
    {:else if t.type === 'list'}
      <svelte:element this={t.ordered ? 'ol' : 'ul'} start={t.ordered && t.start !== 1 ? t.start : undefined}>
        {#each (t as Tokens.List).items as item}<li>{@render blocks(item.tokens)}</li>{/each}
      </svelte:element>
    {:else if t.type === 'table'}
      <div class="wide"><table>
        <thead><tr>{#each (t as Tokens.Table).header as c}<th style:text-align={c.align}>{@render inline(c.tokens)}</th>{/each}</tr></thead>
        <tbody>{#each (t as Tokens.Table).rows as row}<tr>{#each row as c}<td style:text-align={c.align}>{@render inline(c.tokens)}</td>{/each}</tr>{/each}</tbody>
      </table></div>
    {:else if t.type === 'html'}<p>{t.raw.trim()}</p>
    {:else}{@render inline([t])}{/if}
  {/each}
{/snippet}

<div class="markdown">{@render blocks(tokens)}</div>

<style>
  .markdown { overflow-wrap: anywhere; }
  .markdown :global(> :first-child) { margin-top: 0; }
  .markdown :global(> :last-child) { margin-bottom: 0; }
  p { margin: 0 0 10px; }
  .heading { margin: 16px 0 6px; font-weight: 600; }
  .heading.big { font-size: 17px; }
  ul, ol { margin: 0 0 10px; padding-left: 22px; }
  li { margin: 3px 0; }
  li > :global(p:last-child) { margin-bottom: 0; }
  code { font-family: var(--mono); font-size: 0.87em; background: var(--bg-elev); border-radius: 4px; padding: 1px 4px; }
  pre { margin: 0 0 12px; padding: 10px 12px; background: var(--bg-elev); border-radius: 8px; overflow-x: auto; overflow-wrap: normal; line-height: 1.5; }
  pre code { background: none; padding: 0; font-size: 13px; }
  blockquote { margin: 0 0 10px; padding-left: 14px; color: var(--text-soft); box-shadow: inset 2px 0 var(--line); }
  hr { border: 0; border-top: 1px solid var(--line); margin: 14px 0; }
  .wide { overflow-x: auto; margin: 0 0 12px; }
  table { border-collapse: collapse; min-width: 60%; }
  th, td { text-align: left; vertical-align: top; padding: 6px 16px 6px 0; border-bottom: 1px solid var(--line); overflow-wrap: normal; }
  th { font-size: 13px; font-weight: 500; color: var(--text-soft); }
  a { color: var(--leaf); }
  .alt { color: var(--text-faint); }
</style>

<!-- The installed version, and newer ones from the GitHub releases. -->
<script lang="ts">
  import { onMount } from 'svelte'
  import { Events } from '@wailsio/runtime'
  import { EVENT_UPDATE, UpdateService, type UpdateStatus } from '../api'

  let { auto, onauto }: { auto: boolean; onauto: (on: boolean) => void } = $props()

  let status = $state.raw<UpdateStatus>()
  let checking = $state(false)
  let error = $state('')

  const message = (e: unknown) => (e instanceof Error ? e.message : String(e))
  const when = (d: string) => new Date(d).toLocaleString(undefined, { dateStyle: 'medium', timeStyle: 'short' })

  async function check() {
    checking = true
    error = ''
    try {
      status = await UpdateService.Check()
    } catch (e) {
      error = message(e)
    } finally {
      checking = false
    }
  }

  async function install() {
    error = ''
    try {
      await UpdateService.Install() // Greenhouse restarts on the new version
    } catch (e) {
      error = message(e)
    }
  }

  onMount(() => {
    void UpdateService.Status().then((s) => (status = s))
    return Events.On(EVENT_UPDATE, (ev: { data: UpdateStatus }) => (status = ev.data))
  })
</script>

<section>
  <h3>Version</h3>
  {#if status}
    <div class="row">
      <span>Greenhouse {status.version}</span>
      <span class="controls">
        {#if status.installing}
          <span class="muted">{status.installing === 'downloading' ? 'Downloading…' : 'Installing…'}</span>
        {:else if status.available && status.installable}
          <button class="primary" onclick={install}>Install {status.latest?.version} and restart</button>
        {:else}
          <button onclick={check} disabled={checking}>{checking ? 'Checking…' : 'Check for updates'}</button>
        {/if}
      </span>
    </div>
    {#if status.available && status.latest}
      <p class="hint">
        Version {status.latest.version} is out.
        <button class="link" onclick={() => UpdateService.OpenRelease()}>What's new</button>
      </p>
      {#if status.installable}
        <p class="hint">Claude sessions stop and resume after the restart. The database is backed up first, and the previous version kept.</p>
      {:else}
        <p class="hint sun">{status.why} Download it from GitHub instead.</p>
      {/if}
    {:else if status.checkedAt && !status.error}
      <p class="hint">{status.latest ? 'This is the latest version.' : 'No version is published yet.'} Checked {when(status.checkedAt)}.</p>
    {/if}
    {#if status.error || error}<p class="hint error" role="alert">{error || status.error}</p>{/if}
  {/if}
  <label class="row">
    <span>Check for new versions every day</span>
    <input type="checkbox" checked={auto} onchange={(e) => onauto(e.currentTarget.checked)} />
  </label>
  <p class="hint">Greenhouse asks GitHub for its latest release, and sends nothing about you. A new version is only installed when you choose, and only if it is signed with the same certificate as this one.</p>
</section>

<style>
  h3 { margin: 0 0 4px; font-size: 13px; }
  section { padding: 12px 0 14px; border-top: 1px solid var(--line); }
  .row { display: flex; align-items: center; justify-content: space-between; gap: 12px; min-height: 34px; }
  .controls { display: inline-flex; align-items: center; gap: 6px; }
  .hint { margin: 2px 0 4px; font-size: 11px; color: var(--text-soft); }
  .sun, .error { color: var(--sun); }
  .muted { color: var(--text-faint); font-size: 12px; }
  .link { background: none; border: none; padding: 0; color: var(--leaf); font-size: inherit; text-decoration: underline; cursor: pointer; }
</style>

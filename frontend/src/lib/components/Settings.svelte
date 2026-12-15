<!-- Settings screen. Every change is saved at once. -->
<script lang="ts">
  import { onMount } from 'svelte'
  import { SettingsService, type SettingsStatus, type SettingsView } from '../api'
  import { shortcutFrom, shortcutLabel } from '../settings'
  import DelayInput from './DelayInput.svelte'
  import MeetingSettings from './MeetingSettings.svelte'
  import UpdateSettings from './UpdateSettings.svelte'

  let settings = $state.raw<SettingsView | null>(null)
  let status = $state.raw<SettingsStatus | null>(null)
  let error = $state('')
  let recording = $state(false)

  /** Bumped to redraw the fields from the saved values after a refusal. */
  let revision = $state(0)

  const WILTING = [
    { key: 'wiltToday', label: 'Today' },
    { key: 'wiltWeek', label: 'This week' },
    { key: 'wiltMonth', label: 'This month' },
    { key: 'wiltSomeday', label: 'Someday' },
  ] as const

  async function load() {
    try {
      settings = await SettingsService.Get()
      status = await SettingsService.Status()
    } catch (e) {
      error = String(e)
    }
  }

  async function save(change: Partial<SettingsView>) {
    if (!settings) return
    try {
      await SettingsService.Save({ ...settings, ...change })
      error = ''
    } catch (e) {
      error = e instanceof Error ? e.message : String(e)
      revision++
    }
    await load()
  }

  async function setOpenAtLogin(on: boolean) {
    try {
      await SettingsService.SetOpenAtLogin(on)
      error = ''
    } catch (e) {
      error = e instanceof Error ? e.message : String(e)
      revision++
    }
    await load()
  }

  async function restoreDefaults() {
    try {
      await save({ ...(await SettingsService.Defaults()), name: settings?.name ?? '' })
    } catch (e) {
      error = String(e)
    }
  }

  async function chooseClaude() {
    try {
      const path = await SettingsService.PickClaudeBinary()
      if (path) await save({ claudeBinary: path })
    } catch (e) {
      error = String(e)
    }
  }

  function toggleRecording(e: MouseEvent & { currentTarget: HTMLButtonElement }) {
    recording = !recording
    error = ''
    // WebKit does not focus a clicked button. With the focus, leaving the
    // button ends the recording.
    e.currentTarget.focus()
  }

  /** Listens on the window, so as not to depend on where the focus is. */
  function record(e: KeyboardEvent) {
    if (!recording) return
    if (e.key === 'Tab') return // keep moving between fields
    e.preventDefault()
    e.stopPropagation()
    if (e.key === 'Escape') {
      recording = false
      return
    }
    if (['Control', 'Alt', 'Shift', 'Meta', 'CapsLock', 'Fn'].includes(e.key)) return // the rest is coming
    const shortcut = shortcutFrom(e)
    if (!shortcut) {
      error = 'Use a letter, a digit, Space or a function key, with Control, Option or Command.'
      return
    }
    recording = false
    void save({ shortcut })
  }

  onMount(() => {
    void load()
    // The permission may have changed in System Settings meanwhile.
    window.addEventListener('focus', load)
    return () => window.removeEventListener('focus', load)
  })
</script>

<svelte:window onkeydowncapture={record} />

<div class="settings">
  <header class="drag"><h2>Settings</h2></header>
  {#if error}<p class="error" role="alert">{error}</p>{/if}

  {#if settings}
    {#key revision}
      <section>
        <h3>General</h3>
        <label class="row">
          <span>Your name</span>
          <input type="text" maxlength="99" value={settings.name} placeholder={status?.accountName} onchange={(e) => save({ name: e.currentTarget.value })} />
        </label>
        <p class="hint">What the minutes of meetings call you. Claude gets it with the transcripts and the topics.</p>
        <label class="row">
          <span>Open at login</span>
          <input type="checkbox" checked={status?.openAtLogin ?? false} onchange={(e) => setOpenAtLogin(e.currentTarget.checked)} />
        </label>
        <p class="hint">In the menu bar, without a window. Reminders need Greenhouse to be running.</p>
        <label class="row">
          <span>Start the day on its topics</span>
          <input type="checkbox" checked={settings.review} onchange={(e) => save({ review: e.currentTarget.checked })} />
        </label>
        <p class="hint">The first time you open the window each day, it goes back to the topics of the day.</p>
      </section>

      <section>
        <h3>Gardener</h3>
        <p class="hint">From any app, the shortcut opens the gardener and its microphone: say what to do, such as “plant a topic to call the bank, due Friday”, then press the shortcut again. It acts on your topics with your Claude Code, which sends what you say and your topics to Anthropic; Undo takes it back.</p>
        <div class="row">
          <span>Shortcut, from any app</span>
          <span class="controls">
            <button
              class:recording
              aria-label="Shortcut"
              onclick={toggleRecording}
              onblur={() => (recording = false)}
            >
              {recording ? 'Press the keys…' : settings.shortcut ? shortcutLabel(settings.shortcut) : 'None'}
            </button>
            {#if settings.shortcut}<button class="ghost" onclick={() => save({ shortcut: '' })}>Turn off</button>{/if}
          </span>
        </div>
        {#if settings.shortcut && status && !status.shortcutActive}
          <p class="hint sun">This shortcut is not available, another app may be using it. Choose another one.</p>
        {:else}
          <p class="hint">If nothing happens when you press it, macOS or another app already uses it.</p>
        {/if}
      </section>

      <section>
        <h3>Reminders</h3>
        <p class="hint">A greenhouse can have its own days and quiet hours: see Edit, next to the greenhouses.</p>
        <label class="row">
          <span>Send notifications</span>
          <input type="checkbox" checked={settings.reminders} onchange={(e) => save({ reminders: e.currentTarget.checked })} />
        </label>
        {#if settings.reminders && status && !status.notificationsAllowed}
          <p class="hint sun">macOS does not show them. Allow Greenhouse in System Settings › Notifications.</p>
        {/if}
        <div class="row">
          <span>When Claude's finished work is unseen for</span>
          <DelayInput label="Unseen for" minutes={settings.doneAfterMinutes} onchange={(m) => save({ doneAfterMinutes: m })} />
        </div>
        <label class="row">
          <span>Quiet hours</span>
          <input type="checkbox" checked={settings.quietHours} onchange={(e) => save({ quietHours: e.currentTarget.checked })} />
        </label>
        {#if settings.quietHours}
          <div class="row">
            <span>Nothing is sent between</span>
            <span class="controls">
              <input type="time" aria-label="Quiet from" value={settings.quietFrom} onchange={(e) => save({ quietFrom: e.currentTarget.value })} />
              and
              <input type="time" aria-label="Quiet until" value={settings.quietTo} onchange={(e) => save({ quietTo: e.currentTarget.value })} />
            </span>
          </div>
        {/if}
      </section>

      <MeetingSettings minutes={settings.minutes} onminutes={(on) => save({ minutes: on })} />

      <section>
        <h3>Wilting</h3>
        <p class="hint">How long a topic can be left aside before its plant wilts.</p>
        {#each WILTING as w (w.key)}
          <div class="row">
            <span>{w.label}</span>
            <DelayInput label={w.label} minutes={settings[w.key]} onchange={(m) => save({ [w.key]: m })} />
          </div>
        {/each}
      </section>

      <section>
        <h3>Claude Code</h3>
        <div class="row">
          <span>Program</span>
          <span class="controls">
            {#if settings.claudeBinary}
              <code class="mono" title={settings.claudeBinary}>{settings.claudeBinary}</code>
              <button class="ghost" onclick={() => save({ claudeBinary: '' })}>Automatic</button>
            {:else}
              <span class="muted">Found automatically</span>
            {/if}
            <button onclick={chooseClaude}>Choose…</button>
          </span>
        </div>
        <p class="hint">Applies to the next session you start.</p>
        <label class="row">
          <span>Tell Claude about the topic</span>
          <input type="checkbox" checked={settings.briefing} onchange={(e) => save({ briefing: e.currentTarget.checked })} />
        </label>
        <p class="hint">
          Its session knows the title, due date, notes and minutes of the topic, and what changes. They are sent to
          Anthropic with the conversation.
        </p>
        <label class="row">
          <span>Claude looks after the topic</span>
          <input type="checkbox" checked={settings.manager} onchange={(e) => save({ manager: e.currentTarget.checked })} />
        </label>
        <p class="hint">
          It follows what is left to do, and hands long work to helpers while you keep talking to it. Helpers use your
          Claude plan too. Applies to new sessions.
        </p>
      </section>

      <UpdateSettings auto={settings.checkUpdates} onauto={(on) => save({ checkUpdates: on })} />

      <button onclick={restoreDefaults}>Restore defaults</button>
    {/key}
  {/if}
</div>

<style>
  .settings { height: 100%; overflow: auto; padding: 22px 20px; }
  .settings > :global(*) { max-width: 560px; }
  h2 { margin: 0 0 12px; font-size: 19px; }
  h3 { margin: 0 0 4px; font-size: 13px; }
  section { padding: 12px 0 14px; border-top: 1px solid var(--line); }
  .row { display: flex; align-items: center; justify-content: space-between; gap: 12px; min-height: 34px; }
  .controls { display: inline-flex; align-items: center; gap: 6px; min-width: 0; }
  .hint { margin: 2px 0 4px; font-size: 11px; color: var(--text-soft); }
  .sun, .error { color: var(--sun); }
  .recording { outline: 2px solid var(--focus); }
  code { max-width: 260px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
</style>

// Single import point for the generated Wails bindings.
export {
  AppService,
  GreenhouseService,
  SettingsService,
  TerminalService,
  TopicService,
} from '../../bindings/github.com/edouardpagnier/greenhouse/internal/desktop'
export type {
  GreenhouseInfo,
  SettingsStatus,
  SettingsView,
  TermState,
  TopicPatch,
  TopicView,
} from '../../bindings/github.com/edouardpagnier/greenhouse/internal/desktop'

// Event names, mirrored from internal/desktop.
export const EVENT_TOPICS_CHANGED = 'topics:changed'
export const EVENT_OPEN_TOPIC = 'nav:open-topic'
export const EVENT_OPEN_SETTINGS = 'nav:open-settings'
export const EVENT_QUICK_SHOWN = 'quick:shown'
export const EVENT_TERM_DATA = 'term:data'
export const EVENT_TERM_EXIT = 'term:exit'

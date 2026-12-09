// Single import point for the generated Wails bindings.
export {
  AppService,
  TopicService,
} from '../../bindings/github.com/edouardpagnier/greenhouse/internal/desktop'
export type {
  TopicPatch,
  TopicView,
} from '../../bindings/github.com/edouardpagnier/greenhouse/internal/desktop'

// Event names, mirrored from internal/desktop/shell.go.
export const EVENT_TOPICS_CHANGED = 'topics:changed'
export const EVENT_OPEN_TOPIC = 'nav:open-topic'

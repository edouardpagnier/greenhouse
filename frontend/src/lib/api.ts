// Single import point for the generated Wails bindings.
export {
  AppService,
  DictationService,
  FilesService,
  UpdateService,
  GardenerService,
  GreenhouseService,
  MeetingService,
  MinutesService,
  MorningService,
  SearchService,
  SettingsService,
  TerminalService,
  TopicService,
  TranscriptService,
} from '../../bindings/github.com/edouardpagnier/greenhouse/internal/desktop'
export type {
  GreenhouseInfo,
  MeetingInfo,
  MeetingState,
  MinutesState,
  SearchHit,
  SearchResult,
  SessionInfo,
  SessionView,
  SettingsStatus,
  SettingsView,
  CuttingPatch,
  CuttingView,
  UpdateStatus,
  TermState,
  TopicPatch,
  TopicView,
  TranscribeOptions,
  TranscriptionState,
} from '../../bindings/github.com/edouardpagnier/greenhouse/internal/desktop'

export type { File as ConversationFile, Item, Step, View as ConversationView } from '../../bindings/github.com/edouardpagnier/greenhouse/internal/conversation'
export type { Action, Minutes, Segment } from '../../bindings/github.com/edouardpagnier/greenhouse/internal/domain'
export type { Reply as GardenerReply } from '../../bindings/github.com/edouardpagnier/greenhouse/internal/gardener'
export type { Part } from '../../bindings/github.com/edouardpagnier/greenhouse/internal/search'
export type { Choice } from '../../bindings/github.com/edouardpagnier/greenhouse/internal/transcribe'

// Event names, mirrored from internal/desktop.
export const EVENT_TOPICS_CHANGED = 'topics:changed'
export const EVENT_MEETING_STATE = 'meeting:state'
export const EVENT_MINUTES = 'meeting:minutes'
export const EVENT_TRANSCRIPTION = 'meeting:transcription'
export const EVENT_OPEN_TOPIC = 'nav:open-topic'
export const EVENT_OPEN_SEARCH = 'nav:open-search'
export const EVENT_OPEN_SETTINGS = 'nav:open-settings'
export const EVENT_GARDENER_SHOWN = 'gardener:shown'
export const EVENT_GARDENER_SHORTCUT = 'gardener:shortcut'
export const EVENT_GARDENER_SAY = 'gardener:say'
export const EVENT_TERM_DATA = 'term:data'
export const EVENT_TERM_EXIT = 'term:exit'
export const EVENT_UPDATE = 'update:status'
export type { File as TopicFile } from '../../bindings/github.com/edouardpagnier/greenhouse/internal/topicfiles'
export type { Band as MorningBand, Focus as MorningFocus, Line as MorningLine } from '../../bindings/github.com/edouardpagnier/greenhouse/internal/morning'

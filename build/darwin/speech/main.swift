// Speech recognition of macOS 26, as a program of its own. It answers with one
// JSON object a line.
//
//   greenhouse-speech languages
//   greenhouse-speech transcribe <fr|en> <file.wav>
import AVFoundation
import Speech

func answer(_ object: [String: Any]) {
  var line = try! JSONSerialization.data(withJSONObject: object)
  line.append(0x0A)
  FileHandle.standardOutput.write(line)
}

func fail(_ message: String) -> Never {
  answer(["error": message])
  exit(1)
}

let locales = ["fr": "fr-FR", "en": "en-US"]

func supported(_ language: String) async -> Locale? {
  guard SpeechTranscriber.isAvailable, let id = locales[language] else { return nil }
  return await SpeechTranscriber.supportedLocale(equivalentTo: Locale(identifier: id))
}

func transcribe(_ language: String, _ path: String) async throws {
  guard let locale = await supported(language) else { fail("macOS cannot transcribe this language") }
  let transcriber = SpeechTranscriber(
    locale: locale, transcriptionOptions: [], reportingOptions: [], attributeOptions: [.audioTimeRange])
  // macOS fetches its own model the first time.
  if let request = try await AssetInventory.assetInstallationRequest(supporting: [transcriber]) {
    try await request.downloadAndInstall()
  }
  let file = try AVAudioFile(forReading: URL(fileURLWithPath: path))
  let length = Double(file.length) / file.processingFormat.sampleRate
  let analyzer = SpeechAnalyzer(modules: [transcriber])
  let results = Task {
    for try await result in transcriber.results {
      var start = result.range.start.seconds, end = start
      for run in result.text.runs {
        if let range = run.audioTimeRange { (start, end) = (range.start.seconds, range.end.seconds) }
        answer(["start": start, "end": end, "text": String(result.text[run.range].characters)])
      }
      answer(["progress": length > 0 ? result.range.end.seconds / length : 1])
    }
  }
  if let last = try await analyzer.analyzeSequence(from: file) {
    try await analyzer.finalizeAndFinish(through: last)
  } else {
    await analyzer.cancelAndFinishNow()
  }
  try await results.value
}

let args = CommandLine.arguments
switch args.count > 1 ? args[1] : "" {
case "languages":
  var found: [String] = []
  for language in locales.keys.sorted() where await supported(language) != nil { found.append(language) }
  answer(["languages": found])
case "transcribe" where args.count == 4:
  do { try await transcribe(args[2], args[3]) } catch { fail("macOS could not transcribe: \(error.localizedDescription)") }
default:
  fail("unknown command")
}

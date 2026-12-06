#!/usr/bin/env node
/**
 * Map HyperFrames transcript.json word timings → Remotion beats.json
 * using cue phrases from voice/beats-markers.json.
 */
import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'

const root = path.join(path.dirname(fileURLToPath(import.meta.url)), '..')
const FPS = 30
const PAD_END_SEC = 0.35

const markers = JSON.parse(fs.readFileSync(path.join(root, 'voice/beats-markers.json'), 'utf8'))
const transcriptPath = path.join(root, 'public/audio/transcript.json')

if (!fs.existsSync(transcriptPath)) {
  console.error('Missing public/audio/transcript.json — run hyperframes transcribe first.')
  process.exit(1)
}

const transcript = JSON.parse(fs.readFileSync(transcriptPath, 'utf8'))
const words = Array.isArray(transcript)
  ? transcript
  : transcript.words || transcript.segments || []

if (!words.length) {
  console.error('transcript.json has no words')
  process.exit(1)
}

function normalize(s) {
  return String(s).replace(/\s+/g, '').toLowerCase()
}

const fullText = words.map((w) => w.text || w.word || '').join('')
const normFull = normalize(fullText)

function findCueStart(cue) {
  const needle = normalize(cue).slice(0, 12)
  const idx = normFull.indexOf(needle)
  if (idx < 0) return null
  // Map char index back to word start time
  let cursor = 0
  for (const w of words) {
    const t = normalize(w.text || w.word || '')
    if (cursor + t.length > idx) return Number(w.start ?? w.startTime ?? 0)
    cursor += t.length
  }
  return Number(words[0].start ?? 0)
}

const audioEnd = Number(words[words.length - 1].end ?? words[words.length - 1].endTime ?? 0) + PAD_END_SEC

const starts = markers.beats.map((b) => {
  const t = findCueStart(b.cue)
  if (t == null) {
    console.warn(`Cue not found for beat ${b.id}: "${b.cue}" — will distribute evenly`)
  }
  return t
})

// Fallback: even split if cues miss
const missing = starts.every((s) => s == null)
let resolvedStarts
if (missing) {
  const step = audioEnd / markers.beats.length
  resolvedStarts = markers.beats.map((_, i) => i * step)
} else {
  let last = 0
  resolvedStarts = starts.map((s, i) => {
    if (s == null) return last + 0.01 * (i + 1)
    last = s
    return s
  })
  // Ensure monotonic
  for (let i = 1; i < resolvedStarts.length; i++) {
    if (resolvedStarts[i] <= resolvedStarts[i - 1]) {
      resolvedStarts[i] = resolvedStarts[i - 1] + 0.2
    }
  }
}

const beats = markers.beats.map((b, i) => {
  const startSec = resolvedStarts[i]
  const endSec = i + 1 < resolvedStarts.length ? resolvedStarts[i + 1] : audioEnd
  const durationSec = Math.max(0.8, endSec - startSec)
  return {
    id: b.id,
    title: b.title,
    visual: b.visual,
    footage: b.footage,
    startSec: +startSec.toFixed(3),
    endSec: +endSec.toFixed(3),
    durationSec: +durationSec.toFixed(3),
    durationInFrames: Math.round(durationSec * FPS),
    fromFrame: Math.round(startSec * FPS),
  }
})

const totalFrames = beats.reduce((sum, b) => sum + b.durationInFrames, 0)
const out = {
  fps: FPS,
  audioFile: 'audio/narration.wav',
  audioDurationSec: +audioEnd.toFixed(3),
  totalFrames,
  beats,
}

const outPath = path.join(root, 'src/data/beats.json')
fs.mkdirSync(path.dirname(outPath), { recursive: true })
fs.writeFileSync(outPath, JSON.stringify(out, null, 2))
console.log(`Wrote ${outPath}`)
console.log(`Beats: ${beats.length}, total ~${(totalFrames / FPS).toFixed(1)}s (${totalFrames} frames)`)
for (const b of beats) {
  console.log(`  ${b.id.padEnd(12)} ${b.durationSec.toFixed(1)}s  frames=${b.durationInFrames}`)
}

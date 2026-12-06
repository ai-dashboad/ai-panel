#!/usr/bin/env node
/**
 * Per-beat HyperFrames TTS → concat WAV → beats.json with exact boundaries.
 * Avoids unreliable Chinese ASR for cue matching.
 */
import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'
import { spawnSync } from 'node:child_process'

const root = path.join(path.dirname(fileURLToPath(import.meta.url)), '..')
const FPS = 30
const python = process.env.HYPERFRAMES_PYTHON || path.join(root, '.venv-tts/bin/python')
const markers = JSON.parse(fs.readFileSync(path.join(root, 'voice/beats-markers.json'), 'utf8'))
const fullScript = fs.readFileSync(path.join(root, 'voice/narration.txt'), 'utf8')
const paragraphs = fullScript
  .split(/\n\s*\n/)
  .map((p) => p.trim())
  .filter(Boolean)

if (paragraphs.length !== markers.beats.length) {
  console.error(
    `Paragraph count (${paragraphs.length}) != beats (${markers.beats.length}). Keep blank-line separated in narration.txt.`,
  )
  process.exit(1)
}

const partsDir = path.join(root, 'public/audio/parts')
fs.mkdirSync(partsDir, { recursive: true })
fs.mkdirSync(path.join(root, 'public/audio'), { recursive: true })

const partFiles = []
const durations = []

for (let i = 0; i < markers.beats.length; i++) {
  const beat = markers.beats[i]
  const textFile = path.join(partsDir, `${beat.id}.txt`)
  const wavFile = path.join(partsDir, `${beat.id}.wav`)
  fs.writeFileSync(textFile, paragraphs[i] + '\n')

  console.log(`TTS ${beat.id}...`)
  const r = spawnSync(
    'npx',
    [
      'hyperframes',
      'tts',
      textFile,
      '--voice',
      process.env.HYPERFRAMES_VOICE || 'zf_xiaobei',
      '--lang',
      'zh',
      '--speed',
      process.env.HYPERFRAMES_SPEED || '0.95',
      '-o',
      wavFile,
      '--json',
    ],
    {
      cwd: root,
      env: { ...process.env, HYPERFRAMES_PYTHON: python },
      encoding: 'utf8',
    },
  )
  if (r.status !== 0) {
    console.error(r.stdout || r.stderr)
    process.exit(1)
  }
  let meta
  try {
    meta = JSON.parse((r.stdout || '').trim().split('\n').pop())
  } catch {
    meta = { durationSeconds: 10 }
  }
  const dur = Number(meta.durationSeconds || 10)
  durations.push(dur)
  partFiles.push(wavFile)
  console.log(`  ${dur.toFixed(2)}s`)
}

// Concat with ffmpeg
const listFile = path.join(partsDir, 'concat.txt')
fs.writeFileSync(listFile, partFiles.map((f) => `file '${f}'`).join('\n') + '\n')
const outWav = path.join(root, 'public/audio/narration.wav')
const ff = spawnSync(
  'ffmpeg',
  ['-y', '-f', 'concat', '-safe', '0', '-i', listFile, '-c', 'copy', outWav],
  { encoding: 'utf8' },
)
if (ff.status !== 0) {
  console.error(ff.stderr)
  process.exit(1)
}

let cursor = 0
const beats = markers.beats.map((b, i) => {
  const durationSec = durations[i]
  const startSec = cursor
  const endSec = cursor + durationSec
  cursor = endSec
  return {
    id: b.id,
    title: b.title,
    visual: b.visual,
    footage: b.footage,
    startSec: +startSec.toFixed(3),
    endSec: +endSec.toFixed(3),
    durationSec: +durationSec.toFixed(3),
    durationInFrames: Math.max(1, Math.round(durationSec * FPS)),
    fromFrame: Math.round(startSec * FPS),
  }
})

const totalFrames = beats.reduce((s, b) => s + b.durationInFrames, 0)
const out = {
  fps: FPS,
  audioFile: 'audio/narration.wav',
  audioDurationSec: +cursor.toFixed(3),
  totalFrames,
  beats,
}

const outPath = path.join(root, 'src/data/beats.json')
fs.writeFileSync(outPath, JSON.stringify(out, null, 2))
console.log(`\nWrote ${outWav} (${cursor.toFixed(1)}s)`)
console.log(`Wrote ${outPath} (${totalFrames} frames @ ${FPS}fps)`)
for (const b of beats) console.log(`  ${b.id.padEnd(12)} ${b.durationSec.toFixed(1)}s`)

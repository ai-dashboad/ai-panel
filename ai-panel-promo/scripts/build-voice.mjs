#!/usr/bin/env node
/**
 * Per-beat TTS → concat WAV → beats.{locale}.json with exact boundaries.
 *
 * LOCALE=zh → Edge zh-CN-XiaoxiaoNeural + voice/narration.txt
 * LOCALE=en → Edge en-US-JennyNeural + voice/narration.en.txt
 */
import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'
import { spawnSync } from 'node:child_process'

const root = path.join(path.dirname(fileURLToPath(import.meta.url)), '..')
const FPS = 30
const locale = (process.env.LOCALE || 'zh').toLowerCase().startsWith('en') ? 'en' : 'zh'
const provider = (process.env.TTS_PROVIDER || 'edge').toLowerCase()
const defaultVoice = locale === 'en' ? 'en-US-JennyNeural' : 'zh-CN-XiaoxiaoNeural'
const edgeVoice = process.env.EDGE_TTS_VOICE || defaultVoice
const edgeRate = process.env.EDGE_TTS_RATE || '+0%'
const python =
  process.env.EDGE_TTS_PYTHON || process.env.HYPERFRAMES_PYTHON || 'python3'
const kokoroPython =
  process.env.HYPERFRAMES_PYTHON || path.join(root, '.venv-tts/bin/python')

const markers = JSON.parse(
  fs.readFileSync(path.join(root, 'voice/beats-markers.json'), 'utf8'),
)
const scriptFile =
  locale === 'en'
    ? path.join(root, 'voice/narration.en.txt')
    : path.join(root, 'voice/narration.txt')
const fullScript = fs.readFileSync(scriptFile, 'utf8')
const paragraphs = fullScript
  .split(/\n\s*\n/)
  .map((p) => p.trim())
  .filter(Boolean)

if (paragraphs.length !== markers.beats.length) {
  console.error(
    `Paragraph count (${paragraphs.length}) != beats (${markers.beats.length}) in ${scriptFile}`,
  )
  process.exit(1)
}

const partsDir = path.join(root, 'public/audio/parts', locale)
fs.mkdirSync(partsDir, { recursive: true })
fs.mkdirSync(path.join(root, 'public/audio'), { recursive: true })

const partFiles = []
const durations = []

function ffprobeDuration(file) {
  const p = spawnSync(
    'ffprobe',
    ['-v', 'error', '-show_entries', 'format=duration', '-of', 'default=nw=1:nk=1', file],
    { encoding: 'utf8' },
  )
  if (p.status !== 0) return 10
  return Number(String(p.stdout || '').trim()) || 10
}

function synthEdge(textFile, wavFile, beatId) {
  const mp3File = path.join(partsDir, `${beatId}.mp3`)
  console.log(`TTS ${beatId} (edge/${edgeVoice})...`)
  const r = spawnSync(
    python,
    [path.join(root, 'scripts/edge-tts-beat.py'), textFile, edgeVoice, mp3File, edgeRate],
    { cwd: root, encoding: 'utf8' },
  )
  if (r.status !== 0) {
    console.error(r.stdout || r.stderr)
    process.exit(1)
  }
  const ff = spawnSync(
    'ffmpeg',
    ['-y', '-i', mp3File, '-ar', '44100', '-ac', '1', wavFile],
    { encoding: 'utf8' },
  )
  if (ff.status !== 0) {
    console.error(ff.stderr)
    process.exit(1)
  }
  return ffprobeDuration(wavFile)
}

function synthKokoro(textFile, wavFile, beatId) {
  console.log(`TTS ${beatId} (kokoro)...`)
  const r = spawnSync(
    'npx',
    [
      'hyperframes',
      'tts',
      textFile,
      '--voice',
      process.env.HYPERFRAMES_VOICE || 'zf_xiaobei',
      '--lang',
      locale === 'en' ? 'en-us' : 'zh',
      '--speed',
      process.env.HYPERFRAMES_SPEED || '1.0',
      '-o',
      wavFile,
      '--json',
    ],
    {
      cwd: root,
      env: { ...process.env, HYPERFRAMES_PYTHON: kokoroPython },
      encoding: 'utf8',
    },
  )
  if (r.status !== 0) {
    console.error(r.stdout || r.stderr)
    process.exit(1)
  }
  try {
    const meta = JSON.parse((r.stdout || '').trim().split('\n').pop())
    return Number(meta.durationSeconds || ffprobeDuration(wavFile))
  } catch {
    return ffprobeDuration(wavFile)
  }
}

for (let i = 0; i < markers.beats.length; i++) {
  const beat = markers.beats[i]
  const textFile = path.join(partsDir, `${beat.id}.txt`)
  const wavFile = path.join(partsDir, `${beat.id}.wav`)
  fs.writeFileSync(textFile, paragraphs[i] + '\n')

  const dur =
    provider === 'kokoro'
      ? synthKokoro(textFile, wavFile, beat.id)
      : synthEdge(textFile, wavFile, beat.id)

  durations.push(dur)
  partFiles.push(wavFile)
  console.log(`  ${dur.toFixed(2)}s`)
}

const listFile = path.join(partsDir, 'concat.txt')
fs.writeFileSync(listFile, partFiles.map((f) => `file '${f}'`).join('\n') + '\n')
const outWav = path.join(root, 'public/audio', `narration.${locale}.wav`)
const ff = spawnSync(
  'ffmpeg',
  ['-y', '-f', 'concat', '-safe', '0', '-i', listFile, '-c', 'copy', outWav],
  { encoding: 'utf8' },
)
if (ff.status !== 0) {
  console.error(ff.stderr)
  process.exit(1)
}
// Keep legacy path for ZH so existing imports keep working during transition
if (locale === 'zh') {
  fs.copyFileSync(outWav, path.join(root, 'public/audio/narration.wav'))
}

let cursor = 0
const beats = markers.beats.map((b, i) => {
  const durationSec = durations[i]
  const startSec = cursor
  const endSec = cursor + durationSec
  cursor = endSec
  const baseFootage = b.footage
  const footageFile = path.join(root, 'public/footage', locale, baseFootage || '')
  const hasFootage =
    b.visual === 'footage' && baseFootage && fs.existsSync(footageFile)
  return {
    id: b.id,
    title: b.title,
    visual: hasFootage ? 'footage' : 'graphic',
    footage: hasFootage ? `${locale}/${baseFootage}` : null,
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
  locale,
  provider,
  voice: provider === 'edge' ? edgeVoice : process.env.HYPERFRAMES_VOICE || 'zf_xiaobei',
  audioFile: `audio/narration.${locale}.wav`,
  audioDurationSec: +cursor.toFixed(3),
  totalFrames,
  beats,
}

const outPath = path.join(root, 'src/data', `beats.${locale}.json`)
fs.writeFileSync(outPath, JSON.stringify(out, null, 2))
if (locale === 'zh') {
  fs.writeFileSync(path.join(root, 'src/data/beats.json'), JSON.stringify(out, null, 2))
}
console.log(`\nWrote ${outWav} (${cursor.toFixed(1)}s)`)
console.log(`Wrote ${outPath} (${totalFrames} frames @ ${FPS}fps)`)
for (const b of beats) {
  console.log(`  ${b.id.padEnd(12)} ${b.durationSec.toFixed(1)}s  ${b.visual}${b.footage ? ` (${b.footage})` : ''}`)
}

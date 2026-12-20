import assert from 'node:assert/strict';
import test from 'node:test';
import { buildMediaOperationArgs, MediaProcessor, MAX_TRANSCRIPTION_AUDIO_BYTES } from '../../web/static/js/media-processor.js';

const defaults = { inputPath: '/input.mp4', outputPath: '/output.mp4', start: 80, end: 95, subtitlePath: '/render.ass', fontsDir: '/fonts', videoCodec: 'h264', audioCodec: 'aac', videoThreads: 12 };

test('el ASS se aplica al clip una vez con audio separado, precisión y máximo tres hilos', () => {
  const args = buildMediaOperationArgs({ ...defaults, operation: 'burn-subtitles', audioInputPath: '/audio.m4a', videoCodec: 'vp9', audioCodec: 'opus' });
  assert.deepEqual(args.slice(0, 8), ['-ss', '80.000', '-i', '/input.mp4', '-ss', '80.000', '-i', '/audio.m4a']);
  assert.equal(args[args.indexOf('-t') + 1], '15.000');
  assert.equal(args[args.indexOf('-c:v') + 1], 'libx264');
  assert.equal(args[args.indexOf('-c:a') + 1], 'aac');
  assert.equal(args[args.indexOf('-threads:v') + 1], '3');
  assert.equal(args[args.indexOf('-vsync') + 1], '0');
  assert.equal(args[args.indexOf('-enc_time_base:v') + 1], '1:1000');
  assert.ok(args.includes('1:a:0?'));
  assert.equal(args[args.indexOf('-vf') + 1], 'subtitles=filename=/render.ass:fontsdir=/fonts');
  assert.ok(!args.some((arg) => /PTS-STARTPTS|PTS-80/.test(arg)));
});

test('la extracción transcribe solo el audio seleccionado a mono 16 kHz y 48 kb/s', () => {
  const args = buildMediaOperationArgs({ ...defaults, operation: 'prepare-transcription-audio', audioInputPath: '/audio.m4a', outputPath: '/audio.mp3' });
  assert.deepEqual(args.slice(0, 6), ['-ss', '80.000', '-i', '/audio.m4a', '-t', '15.000']);
  for (const [key, expected] of [['-ac', '1'], ['-ar', '16000'], ['-b:a', '48k'], ['-af', 'aresample=async=1:first_pts=0']]) assert.equal(args[args.indexOf(key) + 1], expected);
  assert.ok(!args.includes('/input.mp4'));
  assert.ok(args.includes('0:a:0'));
  assert.ok(!args.some((arg) => arg.includes('PTS-STARTPTS')));
});

test('el laboratorio conserva su SRT y la fuente empaquetada', () => {
  const args = buildMediaOperationArgs({ ...defaults, operation: 'burn-subtitles', subtitlePath: '/render.srt', subtitleFormat: 'srt' });
  assert.match(args[args.indexOf('-vf') + 1], /force_style='FontName=Noto Sans'/);
  assert.ok(args.includes('0:a:0?'));
});

test('el corte preciso conserva timestamps para SRT separado sin cambiar exportaciones antiguas', () => {
  const legacy = buildMediaOperationArgs({ ...defaults, operation: 'exact-cut' });
  const sidecar = buildMediaOperationArgs({ ...defaults, operation: 'exact-cut', preserveClipTimeline: true });
  assert.equal(legacy.includes('-vsync'), false);
  assert.equal(sidecar[sidecar.indexOf('-enc_time_base:v') + 1], '1:1000');
});

function mockProcessor() {
  const mounts = [];
  const args = [];
  const processor = new MediaProcessor();
  processor.mode = 'single';
  processor.ffmpeg = {
    loaded: true,
    on() {}, off() {},
    async createDir() {}, async deleteDir() {}, async deleteFile() {}, async unmount() {},
    async mount(type, files, path) { mounts.push({ type, files, path }); },
    async exec(command) { args.push(command); return 0; },
    async readFile() { return new Uint8Array([1, 2, 3]); },
  };
  return { processor, mounts, args };
}

test('preparar audio no monta ni intenta decodificar el vídeo separado', async () => {
  const { processor, mounts, args } = mockProcessor();
  const input = Object.assign(new Blob(['video']), { name: 'video.mp4' });
  const audioInput = Object.assign(new Blob(['audio']), { name: 'audio.m4a' });
  const result = await processor.process({ operation: 'prepare-transcription-audio', input, audioInput, mode: 'single', start: 2, end: 5, duration: 10, inputVideoCodec: 'av1' });
  assert.equal(result.mimeType, 'audio/mpeg');
  assert.equal(result.metrics.audioCodec, 'mp3');
  assert.equal(result.metrics.inputBytes, audioInput.size);
  assert.equal(mounts[0].files.blobs.length, 1);
  assert.equal(mounts[0].files.blobs[0].data, audioInput);
  assert.equal(args.length, 1);
  await processor.cleanupPromise;
});

test('un audio de IA que supera el límite se rechaza antes de cargar el worker', async () => {
  const processor = new MediaProcessor();
  await assert.rejects(processor.process({ input: new Blob(['video']), operation: 'prepare-transcription-audio', start: 0, end: MAX_TRANSCRIPTION_AUDIO_BYTES / 6000 + 1 }), (error) => error.code === 'transcription_audio_too_large');
  assert.equal(processor.ffmpeg, null);
});

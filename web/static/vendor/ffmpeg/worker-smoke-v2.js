import { FFMessageType } from './ffmpeg-0.12.15-mf1/const.js';

self.postMessage({ ok: FFMessageType.LOAD === 'LOAD', isolated: self.crossOriginIsolated === true });

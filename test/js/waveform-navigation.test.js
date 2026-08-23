import assert from 'node:assert/strict';
import test from 'node:test';

import '../../web/static/js/waveform-navigation.js';

const navigation = globalThis.MediaFlowWaveformNavigation;

test('calcula un zoom máximo dinámico con el mismo detalle temporal', () => {
  assert.equal(navigation.maxZoomForDuration(4), 4 / .3);
  assert.equal(navigation.maxZoomForDuration(30), 100);
  assert.equal(navigation.maxZoomForDuration(3600), 12000);
  assert.equal(navigation.maxZoomForDuration(.2), 1);
});

test('separa el gesto horizontal del zoom vertical', () => {
  assert.deepEqual(navigation.classifyWheelGesture({ deltaX: 40, deltaY: 2 }), { kind: 'pan', delta: 40 });
  assert.deepEqual(navigation.classifyWheelGesture({ deltaX: 2, deltaY: -40 }), { kind: 'zoom', delta: -40 });
  assert.deepEqual(navigation.classifyWheelGesture({ deltaY: 40, shiftKey: true }), { kind: 'pan', delta: 40 });
});

test('normaliza ruedas que informan líneas o páginas en vez de píxeles', () => {
  assert.deepEqual(navigation.normalizeWheelDeltas({ deltaX: 2, deltaY: -3, deltaMode: 1 }), { x: 32, y: -48 });
  assert.deepEqual(navigation.normalizeWheelDeltas({ deltaX: 1, deltaY: 0, deltaMode: 2 }, 960), { x: 960, y: 0 });
});

test('el zoom conserva bajo el cursor el mismo instante', () => {
  const next = navigation.zoomViewport({
    duration: 30,
    start: 10,
    end: 20,
    zoom: 3,
    factor: 2,
    anchorRatio: .25,
    maxZoom: 20,
  });

  assert.equal(next.zoom, 6);
  assert.equal(next.start, 11.25);
  assert.equal(next.end, 16.25);
  assert.equal(next.start + (next.end - next.start) * .25, 12.5);
});

test('el desplazamiento horizontal conserva el zoom y respeta los bordes', () => {
  assert.deepEqual(navigation.panViewport({
    duration: 30,
    start: 10,
    end: 20,
    deltaPixels: 96,
    surfaceWidth: 960,
  }), { start: 11, end: 21 });

  assert.deepEqual(navigation.panViewport({
    duration: 30,
    start: 25,
    end: 30,
    deltaPixels: 960,
    surfaceWidth: 960,
  }), { start: 25, end: 30 });
});

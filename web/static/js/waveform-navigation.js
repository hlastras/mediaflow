(function exposeWaveformNavigation(root) {
  'use strict';

  const MIN_VIEWPORT_SECONDS = 0.3;

  function clamp(value, minimum, maximum) {
    return Math.max(minimum, Math.min(maximum, value));
  }

  function maxZoomForDuration(duration, minimumViewportSeconds = MIN_VIEWPORT_SECONDS) {
    const safeDuration = Number(duration);
    const safeMinimum = Number(minimumViewportSeconds);
    if (!(safeDuration > 0) || !(safeMinimum > 0)) return 1;
    return Math.max(1, safeDuration / safeMinimum);
  }

  function normalizeWheelDeltas({ deltaX = 0, deltaY = 0, deltaMode = 0 } = {}, pageSize = 800) {
    const multiplier = deltaMode === 1 ? 16 : deltaMode === 2 ? Math.max(1, pageSize) : 1;
    return {
      x: Number(deltaX || 0) * multiplier,
      y: Number(deltaY || 0) * multiplier,
    };
  }

  function classifyWheelGesture({ deltaX = 0, deltaY = 0, shiftKey = false } = {}) {
    const x = Number(deltaX || 0);
    const y = Number(deltaY || 0);
    if (!x && !y) return { kind: 'none', delta: 0 };
    if (shiftKey && Math.abs(y) >= Math.abs(x)) return { kind: 'pan', delta: y };
    if (Math.abs(x) > Math.abs(y)) return { kind: 'pan', delta: x };
    return { kind: 'zoom', delta: y };
  }

  function zoomViewport({ duration, start, end, zoom, factor, anchorRatio, maxZoom } = {}) {
    const safeDuration = Math.max(0, Number(duration) || 0);
    if (!safeDuration) return { start: 0, end: 0, zoom: 1 };
    const currentStart = clamp(Number(start) || 0, 0, safeDuration);
    const currentEnd = clamp(Number(end) || safeDuration, currentStart, safeDuration);
    const currentZoom = Math.max(1, Number(zoom) || safeDuration / Math.max(currentEnd - currentStart, Number.EPSILON));
    const limit = Math.max(1, Number(maxZoom) || maxZoomForDuration(safeDuration));
    const nextZoom = clamp(currentZoom * (Number(factor) || 1), 1, limit);
    const ratio = clamp(Number(anchorRatio) || 0, 0, 1);
    const anchor = currentStart + ratio * (currentEnd - currentStart);
    const nextSpan = safeDuration / nextZoom;
    let nextStart = anchor - ratio * nextSpan;
    nextStart = clamp(nextStart, 0, Math.max(0, safeDuration - nextSpan));
    return {
      start: nextStart,
      end: Math.min(safeDuration, nextStart + nextSpan),
      zoom: nextZoom,
    };
  }

  function panViewport({ duration, start, end, deltaPixels, surfaceWidth } = {}) {
    const safeDuration = Math.max(0, Number(duration) || 0);
    const currentStart = clamp(Number(start) || 0, 0, safeDuration);
    const currentEnd = clamp(Number(end) || safeDuration, currentStart, safeDuration);
    const span = currentEnd - currentStart;
    const width = Math.max(1, Number(surfaceWidth) || 1);
    const requestedStart = currentStart + (Number(deltaPixels) || 0) / width * span;
    const nextStart = clamp(requestedStart, 0, Math.max(0, safeDuration - span));
    return { start: nextStart, end: Math.min(safeDuration, nextStart + span) };
  }

  root.MediaFlowWaveformNavigation = Object.freeze({
    MIN_VIEWPORT_SECONDS,
    maxZoomForDuration,
    normalizeWheelDeltas,
    classifyWheelGesture,
    zoomViewport,
    panViewport,
  });
}(globalThis));

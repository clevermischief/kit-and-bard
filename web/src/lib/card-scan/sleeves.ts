import type { Crop } from "./photo";

function maskFor(image: ImageData) {
  const { width, height, data } = image;
  const marked = new Uint8Array(width * height);
  for (let i = 0; i < marked.length; i++) {
    const r = data[i * 4] ?? 0,
      g = data[i * 4 + 1] ?? 0,
      b = data[i * 4 + 2] ?? 0;
    const hi = Math.max(r, g, b),
      lo = Math.min(r, g, b);
    // Printed inks stay dark or saturated against translucent pocket material.
    marked[i] = Number(hi < 139 || hi - lo > 0.36 * hi + 8);
  }
  return marked;
}

function majority(
  mask: Uint8Array,
  width: number,
  height: number,
  radius: number,
  fraction: number,
) {
  const stride = width + 1,
    sum = new Uint32Array(stride * (height + 1)),
    result = new Uint8Array(mask.length);
  for (let y = 0; y < height; y++) {
    let row = 0;
    for (let x = 0; x < width; x++) {
      row += mask[y * width + x] ?? 0;
      sum[(y + 1) * stride + x + 1] = row + (sum[y * stride + x + 1] ?? 0);
    }
  }
  for (let y = 0; y < height; y++)
    for (let x = 0; x < width; x++) {
      const l = Math.max(0, x - radius),
        r = Math.min(width, x + radius + 1),
        t = Math.max(0, y - radius),
        b = Math.min(height, y + radius + 1);
      const hits =
        (sum[b * stride + r] ?? 0) -
        (sum[t * stride + r] ?? 0) -
        (sum[b * stride + l] ?? 0) +
        (sum[t * stride + l] ?? 0);
      result[y * width + x] = Number(hits >= (r - l) * (b - t) * fraction);
    }
  return result;
}

function regions(mask: Uint8Array, width: number, height: number) {
  const boxes: Crop[] = [];
  for (let i = 0; i < mask.length; i++) {
    if (!mask[i]) continue;
    const queue = [i];
    mask[i] = 0;
    let l = width,
      r = 0,
      t = height,
      b = 0;
    for (let n = 0; n < queue.length; n++) {
      const pos = queue[n] ?? i,
        x = pos % width,
        y = Math.floor(pos / width);
      l = Math.min(l, x);
      r = Math.max(r, x);
      t = Math.min(t, y);
      b = Math.max(b, y);
      const neighbours = [
        x > 0 ? pos - 1 : -1,
        x < width - 1 ? pos + 1 : -1,
        pos - width,
        pos + width,
      ];
      for (const next of neighbours)
        if (mask[next]) {
          mask[next] = 0;
          queue.push(next);
        }
    }
    const w = r - l + 1,
      h = b - t + 1,
      ratio = Math.min(w, h) / Math.max(w, h);
    if (w * h < mask.length * 0.022 || ratio < 0.48 || ratio > 0.86 || queue.length < 0.64 * w * h)
      continue;
    const pad = 2;
    boxes.push({
      left: (100 * Math.max(0, l - pad)) / width,
      right: (100 * Math.min(width, r + pad + 1)) / width,
      top: (100 * Math.max(0, t - pad)) / height,
      bottom: (100 * Math.min(height, b + pad + 1)) / height,
    });
  }
  return boxes;
}

export function sleeveFaces(image: ImageData) {
  const mask = maskFor(image),
    { width, height } = image;
  const dense = majority(mask, width, height, 2, 0.6);
  return regions(majority(dense, width, height, 2, 0.66), width, height);
}

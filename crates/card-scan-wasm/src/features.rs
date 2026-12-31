//! YAPE06 keypoint detection (with spatial binning), intensity-centroid orientation,
//! and TEBLID-256 binary description.
//!
//! YAPE06 follows Lepetit & Fua (2006) as implemented in JSFeat (MIT), with optional
//! per-cell spatial binning so high-texture regions do not starve quieter covers.
//! Orientation uses the intensity centroid from Rublee et al., ORB (2011),
//! https://doi.org/10.1109/ICCV.2011.6126544.

use crate::img::{blur3, integral_image};
use crate::patterns::TEBLID_256;

const UMAX: [i32; 13] = [12, 11, 11, 11, 11, 10, 10, 9, 8, 7, 6, 4, 0];

#[derive(Clone, Copy)]
pub struct Kp {
    pub x: i32,
    pub y: i32,
    pub score: u16,
    pub angle: f32,
}

pub struct FeatureScratch {
    pub blur: Vec<u8>,
    pub tmp: Vec<u16>,
    pub lap: Vec<i16>,
    pub ii: Vec<i32>,
    pub kps: Vec<Kp>,
    pub extras: Vec<Kp>,
    pub counts: Vec<u16>,
}

impl FeatureScratch {
    pub const fn new() -> Self {
        Self {
            blur: Vec::new(),
            tmp: Vec::new(),
            lap: Vec::new(),
            ii: Vec::new(),
            kps: Vec::new(),
            extras: Vec::new(),
            counts: Vec::new(),
        }
    }
}

fn select_yape06(
    gray: &[u8],
    w: usize,
    h: usize,
    limit: usize,
    border: usize,
    cell: usize,
    sc: &mut FeatureScratch,
) {
    sc.kps.clear();
    if w <= border * 2 + 2 || h <= border * 2 + 2 {
        return;
    }
    sc.lap.resize(w * h, 0);
    let sx = border.max(5);
    let sy = border.max(5);
    let ex = w - sx;
    let ey = h - sy;
    let dyy = 5 * w;
    let dxy = 3 * w + 3;
    let dyx = 3 * w - 3;

    for y in sy..ey {
        let r = y * w;
        for x in sx..ex {
            let o = r + x;
            // SAFETY: sx >= 5, sy >= 5, ex <= w - 5, ey <= h - 5.
            unsafe {
                *sc.lap.get_unchecked_mut(o) = -4 * (*gray.get_unchecked(o) as i16)
                    + (*gray.get_unchecked(o + 5) as i16)
                    + (*gray.get_unchecked(o - 5) as i16)
                    + (*gray.get_unchecked(o + dyy) as i16)
                    + (*gray.get_unchecked(o - dyy) as i16);
            }
        }
    }

    let lap_thresh: i16 = 30;
    let eig_thresh: i32 = 25;
    for y in (sy + 1)..(ey - 1) {
        let r = y * w;
        let mut x = sx + 1;
        while x < ex - 1 {
            let o = r + x;
            let lv = unsafe { *sc.lap.get_unchecked(o) };
            let is_ext = if lv > lap_thresh {
                unsafe {
                    lv > *sc.lap.get_unchecked(o - 1)
                        && lv > *sc.lap.get_unchecked(o + 1)
                        && lv > *sc.lap.get_unchecked(o - w)
                        && lv > *sc.lap.get_unchecked(o + w)
                        && lv > *sc.lap.get_unchecked(o - w - 1)
                        && lv > *sc.lap.get_unchecked(o + w - 1)
                        && lv > *sc.lap.get_unchecked(o - w + 1)
                        && lv > *sc.lap.get_unchecked(o + w + 1)
                }
            } else if lv < -lap_thresh {
                unsafe {
                    lv < *sc.lap.get_unchecked(o - 1)
                        && lv < *sc.lap.get_unchecked(o + 1)
                        && lv < *sc.lap.get_unchecked(o - w)
                        && lv < *sc.lap.get_unchecked(o + w)
                        && lv < *sc.lap.get_unchecked(o - w - 1)
                        && lv < *sc.lap.get_unchecked(o + w - 1)
                        && lv < *sc.lap.get_unchecked(o - w + 1)
                        && lv < *sc.lap.get_unchecked(o + w + 1)
                }
            } else {
                false
            };
            if is_ext {
                let (c, xp5, xm5, yp5, ym5, xyp, xym, yxp, yxm) = unsafe {
                    (
                        *gray.get_unchecked(o) as i32,
                        *gray.get_unchecked(o + 5) as i32,
                        *gray.get_unchecked(o - 5) as i32,
                        *gray.get_unchecked(o + dyy) as i32,
                        *gray.get_unchecked(o - dyy) as i32,
                        *gray.get_unchecked(o + dxy) as i32,
                        *gray.get_unchecked(o - dxy) as i32,
                        *gray.get_unchecked(o + dyx) as i32,
                        *gray.get_unchecked(o - dyx) as i32,
                    )
                };
                let ixx = -2 * c + xp5 + xm5;
                let iyy = -2 * c + yp5 + ym5;
                let ixy = xyp + xym - yxp - yxm;
                let diff = ixx - iyy;
                let sd = ((diff * diff + 4 * ixy * ixy) as f32).sqrt() as i32;
                let tr = lv as i32;
                let eig = (tr - sd).abs().min((tr + sd).abs());
                if eig > eig_thresh {
                    sc.kps.push(Kp {
                        x: x as i32,
                        y: y as i32,
                        score: eig.min(65535) as u16,
                        angle: 0.0,
                    });
                    x += 2;
                    continue;
                }
            }
            x += 1;
        }
    }

    if sc.kps.len() <= limit {
        return;
    }
    if cell == 0 {
        sc.kps
            .select_nth_unstable_by(limit, |a, b| b.score.cmp(&a.score));
        sc.kps.truncate(limit);
        return;
    }
    let cols = w.div_ceil(cell);
    let rows = h.div_ceil(cell);
    let per_cell = (limit / (cols * rows).max(1)).max(4) as u16;
    sc.kps.sort_unstable_by_key(|a| std::cmp::Reverse(a.score));
    sc.counts.clear();
    sc.counts.resize(cols * rows, 0);
    sc.extras.clear();
    let mut write = 0usize;
    for read in 0..sc.kps.len() {
        let kp = sc.kps[read];
        let ci = (kp.y as usize / cell) * cols + (kp.x as usize / cell);
        if sc.counts[ci] < per_cell {
            sc.counts[ci] += 1;
            sc.kps[write] = kp;
            write += 1;
            if write == limit {
                sc.kps.truncate(limit);
                return;
            }
        } else {
            sc.extras.push(kp);
        }
    }
    let need = (limit - write).min(sc.extras.len());
    sc.kps[write..write + need].copy_from_slice(&sc.extras[..need]);
    sc.kps.truncate(write + need);
}

#[inline(always)]
fn ic_angle(gray: &[u8], w: usize, x: i32, y: i32) -> f32 {
    let mut m01 = 0i32;
    let mut m10 = 0i32;
    let base = (y as usize) * w + (x as usize);
    for dx in -12i32..=12 {
        m10 += dx * unsafe { *gray.get_unchecked((base as isize + dx as isize) as usize) } as i32;
    }
    for (dy, &d) in UMAX.iter().enumerate().skip(1) {
        let mut v_sum = 0i32;
        let rp = (y as usize + dy) * w + x as usize;
        let rm = (y as usize - dy) * w + x as usize;
        for dx in -d..=d {
            let vp = unsafe { *gray.get_unchecked((rp as isize + dx as isize) as usize) } as i32;
            let vm = unsafe { *gray.get_unchecked((rm as isize + dx as isize) as usize) } as i32;
            v_sum += vp - vm;
            m10 += dx * (vp + vm);
        }
        m01 += (dy as i32) * v_sum;
    }
    (m01 as f32).atan2(m10 as f32)
}

#[inline(always)]
fn rot_q12(x: i32, y: i32, c: i32, s: i32) -> (i32, i32) {
    ((x * c - y * s + 2048) >> 12, (x * s + y * c + 2048) >> 12)
}

fn describe_teblid(ii: &[i32], w: usize, h: usize, kp: Kp) -> [u64; 4] {
    let (sin, cos) = kp.angle.sin_cos();
    let c = (cos * 4096.0) as i32;
    let s = (sin * 4096.0) as i32;
    let iw = (w + 1) as i32;
    let wi = w as i32;
    let hi = h as i32;
    let mut bits = [0u64; 4];
    if kp.x >= 30 && kp.y >= 30 && kp.x + 30 < wi && kp.y + 30 < hi {
        for (i, &(dx1, dy1, dx2, dy2, r, th_scaled)) in TEBLID_256.iter().enumerate() {
            let (rx1, ry1) = rot_q12(dx1 as i32, dy1 as i32, c, s);
            let (rx2, ry2) = rot_q12(dx2 as i32, dy2 as i32, c, s);
            let cx1 = kp.x + rx1;
            let cy1 = kp.y + ry1;
            let cx2 = kp.x + rx2;
            let cy2 = kp.y + ry2;
            let b1x1 = cx1 - r;
            let b1x2 = cx1 + r + 1;
            let b1y1 = (cy1 - r) * iw;
            let b1y2 = (cy1 + r + 1) * iw;
            let b2x1 = cx2 - r;
            let b2x2 = cx2 + r + 1;
            let b2y1 = (cy2 - r) * iw;
            let b2y2 = (cy2 + r + 1) * iw;
            // SAFETY: interior check guarantees max rotated offset (23) + max radius (6) = 29 < 30.
            let diff = unsafe {
                *ii.get_unchecked((b1y1 + b1x1) as usize)
                    + *ii.get_unchecked((b1y2 + b1x2) as usize)
                    - *ii.get_unchecked((b1y1 + b1x2) as usize)
                    - *ii.get_unchecked((b1y2 + b1x1) as usize)
                    - *ii.get_unchecked((b2y1 + b2x1) as usize)
                    - *ii.get_unchecked((b2y2 + b2x2) as usize)
                    + *ii.get_unchecked((b2y1 + b2x2) as usize)
                    + *ii.get_unchecked((b2y2 + b2x1) as usize)
            };
            if diff <= th_scaled {
                bits[i >> 6] |= 1u64 << (i & 63);
            }
        }
    } else {
        for (i, &(dx1, dy1, dx2, dy2, r, th_scaled)) in TEBLID_256.iter().enumerate() {
            let (rx1, ry1) = rot_q12(dx1 as i32, dy1 as i32, c, s);
            let (rx2, ry2) = rot_q12(dx2 as i32, dy2 as i32, c, s);
            let x1a = (kp.x + rx1 - r).clamp(0, wi - 1);
            let y1a = (kp.y + ry1 - r).clamp(0, hi - 1);
            let x1b = (kp.x + rx1 + r + 1).clamp(1, wi);
            let y1b = (kp.y + ry1 + r + 1).clamp(1, hi);
            let x2a = (kp.x + rx2 - r).clamp(0, wi - 1);
            let y2a = (kp.y + ry2 - r).clamp(0, hi - 1);
            let x2b = (kp.x + rx2 + r + 1).clamp(1, wi);
            let y2b = (kp.y + ry2 + r + 1).clamp(1, hi);
            let s1 = ii[(y1a * iw + x1a) as usize] + ii[(y1b * iw + x1b) as usize]
                - ii[(y1a * iw + x1b) as usize]
                - ii[(y1b * iw + x1a) as usize];
            let s2 = ii[(y2a * iw + x2a) as usize] + ii[(y2b * iw + x2b) as usize]
                - ii[(y2a * iw + x2b) as usize]
                - ii[(y2b * iw + x2a) as usize];
            let a1 = (x1b - x1a) * (y1b - y1a);
            let a2 = (x2b - x2a) * (y2b - y2a);
            let side = 1 + (r << 1);
            let th = th_scaled as f32 / (side * side) as f32;
            if (s1 as f32 / a1 as f32) - (s2 as f32 / a2 as f32) <= th {
                bits[i >> 6] |= 1u64 << (i & 63);
            }
        }
    }
    bits
}

#[derive(Clone, Copy)]
pub struct LevelSpec {
    pub limit: usize,
    pub unit: f32,
    pub cell: usize,
}

pub fn describe_level<F: FnMut(f32, f32, f32, f32, [u64; 4])>(
    gray: &[u8],
    w: usize,
    h: usize,
    spec: LevelSpec,
    sc: &mut FeatureScratch,
    mut emit: F,
) {
    select_yape06(gray, w, h, spec.limit, 17, spec.cell, sc);
    if sc.kps.is_empty() {
        return;
    }
    blur3(gray, w, h, &mut sc.tmp, &mut sc.blur);
    integral_image(gray, w, h, &mut sc.ii);
    for i in 0..sc.kps.len() {
        let mut kp = sc.kps[i];
        kp.angle = ic_angle(&sc.blur, w, kp.x, kp.y);
        let bits = describe_teblid(&sc.ii, w, h, kp);
        emit(
            kp.x as f32 * spec.unit,
            kp.y as f32 * spec.unit,
            kp.angle,
            spec.unit,
            bits,
        );
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    fn synthetic_pattern(w: usize, h: usize) -> Vec<u8> {
        let mut buf = vec![30u8; w * h];
        for y in 0..h {
            for x in 0..w {
                let gx = (x / 10) % 2;
                let gy = (y / 10) % 2;
                let v: u8 = if gx ^ gy == 1 { 225 } else { 30 };
                let wave = (((x * 7 + y * 13) % 29) as u8).saturating_mul(2);
                buf[y * w + x] = v.saturating_sub(wave / 2);
            }
        }
        buf
    }

    #[test]
    fn describe_level_ignores_flat_and_tiny_images() {
        let mut sc = FeatureScratch::new();
        let flat = vec![128u8; 96 * 96];
        let mut count = 0usize;
        describe_level(
            &flat,
            96,
            96,
            LevelSpec {
                limit: 100,
                unit: 1.0,
                cell: 32,
            },
            &mut sc,
            |_, _, _, _, _| count += 1,
        );
        assert_eq!(count, 0);

        let tiny = vec![255u8; 20 * 20];
        describe_level(
            &tiny,
            20,
            20,
            LevelSpec {
                limit: 50,
                unit: 1.0,
                cell: 0,
            },
            &mut sc,
            |_, _, _, _, _| count += 1,
        );
        assert_eq!(count, 0);
    }

    #[test]
    fn describe_level_extracts_deterministic_bounded_teblid_descriptors() {
        let (w, h) = (128, 128);
        let gray = synthetic_pattern(w, h);
        let mut sc = FeatureScratch::new();
        let spec = LevelSpec {
            limit: 40,
            unit: 2.0,
            cell: 32,
        };
        let mut run1 = Vec::new();
        describe_level(&gray, w, h, spec, &mut sc, |x, y, a, u, bits| {
            run1.push((x, y, a, u, bits));
        });
        assert!(!run1.is_empty());
        assert!(run1.len() <= 40);
        assert!(run1.iter().all(|&(_, _, _, u, bits)| {
            u == 2.0 && bits.iter().any(|&w| w != 0) && bits.iter().any(|&w| w != u64::MAX)
        }));

        let mut run2 = Vec::new();
        describe_level(&gray, w, h, spec, &mut sc, |x, y, a, u, bits| {
            run2.push((x, y, a, u, bits));
        });
        assert_eq!(run1, run2);
    }
}

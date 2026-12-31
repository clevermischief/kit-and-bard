//! FAST-9 corner detection (Rosten & Drummond, 2006, https://doi.org/10.1007/11744023_34)
//! and 3-level pyramidal Lucas-Kanade optical flow (Bouguet, 2000) for `motion.ts`.

use crate::img::downsample_half;

const CIRCLE: [(i32, i32); 16] = [
    (0, -3),
    (1, -3),
    (2, -2),
    (3, -1),
    (3, 0),
    (3, 1),
    (2, 2),
    (1, 3),
    (0, 3),
    (-1, 3),
    (-2, 2),
    (-3, 1),
    (-3, 0),
    (-3, -1),
    (-2, -2),
    (-1, -3),
];

fn fast9_score(center: i32, ring: &[i32; 16]) -> i32 {
    let mut d = [0i32; 25];
    for i in 0..16 {
        d[i] = ring[i] - center;
    }
    for i in 0..9 {
        d[16 + i] = d[i];
    }
    let mut best = 0i32;
    for i in 0..16 {
        let mut mn = d[i];
        let mut mx = d[i];
        for k in 1..9 {
            let v = d[i + k];
            if v < mn {
                mn = v;
            }
            if v > mx {
                mx = v;
            }
        }
        if mn > best {
            best = mn;
        }
        if -mx > best {
            best = -mx;
        }
    }
    best
}

/// Detect FAST-9 corners and write packed `(x: u32, y: u32, score: u32)` triples to `out`.
pub fn detect_fast9(
    gray: &[u8],
    w: usize,
    h: usize,
    border: usize,
    thresh: i32,
    out: &mut Vec<u32>,
) {
    out.clear();
    let b = border.max(4);
    if w <= b * 2 || h <= b * 2 {
        return;
    }
    let mut scores = vec![0u8; w * h];
    let wi = w as i32;
    let offs: [isize; 16] = CIRCLE.map(|(dx, dy)| (dy * wi + dx) as isize);
    for y in b..(h - b) {
        let row = y * w;
        for x in b..(w - b) {
            let idx = (row + x) as isize;
            let c = gray[idx as usize] as i32;
            let hi = c + thresh;
            let lo = c - thresh;
            let p0 = gray[(idx + offs[0]) as usize] as i32;
            let p8 = gray[(idx + offs[8]) as usize] as i32;
            let p4 = gray[(idx + offs[4]) as usize] as i32;
            let p12 = gray[(idx + offs[12]) as usize] as i32;
            let nb = (p0 > hi) as u8 + (p8 > hi) as u8 + (p4 > hi) as u8 + (p12 > hi) as u8;
            let nd = (p0 < lo) as u8 + (p8 < lo) as u8 + (p4 < lo) as u8 + (p12 < lo) as u8;
            if nb < 3 && nd < 3 {
                continue;
            }
            let ring = core::array::from_fn(|k| gray[(idx + offs[k]) as usize] as i32);
            let sc = fast9_score(c, &ring);
            if sc > thresh {
                scores[row + x] = sc.min(255) as u8;
            }
        }
    }
    for y in b..(h - b) {
        let r = y * w;
        for x in b..(w - b) {
            let v = scores[r + x];
            if v == 0 {
                continue;
            }
            if v < scores[r - w + x - 1]
                || v < scores[r - w + x]
                || v < scores[r - w + x + 1]
                || v < scores[r + x - 1]
                || v <= scores[r + x + 1]
                || v <= scores[r + w + x - 1]
                || v <= scores[r + w + x]
                || v <= scores[r + w + x + 1]
            {
                continue;
            }
            out.push(x as u32);
            out.push(y as u32);
            out.push(v as u32);
        }
    }
}

#[inline(always)]
fn sample_bilinear(img: &[u8], w: usize, h: usize, x: f32, y: f32) -> f32 {
    let x0 = (x.floor() as isize).clamp(0, w as isize - 2) as usize;
    let y0 = (y.floor() as isize).clamp(0, h as isize - 2) as usize;
    let fx = (x - x0 as f32).clamp(0.0, 1.0);
    let fy = (y - y0 as f32).clamp(0.0, 1.0);
    let r0 = y0 * w + x0;
    let r1 = r0 + w;
    let a = img[r0] as f32 * (1.0 - fx) + img[r0 + 1] as f32 * fx;
    let b = img[r1] as f32 * (1.0 - fx) + img[r1 + 1] as f32 * fx;
    a * (1.0 - fy) + b * fy
}

pub struct FlowFrames<'a> {
    pub prev: &'a [u8],
    pub curr: &'a [u8],
    pub w: usize,
    pub h: usize,
}

/// 3-level pyramidal Lucas-Kanade tracker.
/// Writes `next_xy` (2 * n f32s) and `status` (n u8s, 1 = tracked, 0 = lost).
pub fn lk_track(
    frames: FlowFrames<'_>,
    prev_xy: &[f32],
    next_xy: &mut [f32],
    status: &mut [u8],
    win_size: usize,
    max_iter: usize,
) {
    let FlowFrames { prev, curr, w, h } = frames;
    let mut p1 = Vec::new();
    let mut p2 = Vec::new();
    let mut c1 = Vec::new();
    let mut c2 = Vec::new();
    let (w1, h1) = downsample_half(prev, w, h, &mut p1);
    let (w2, h2) = downsample_half(&p1, w1, h1, &mut p2);
    downsample_half(curr, w, h, &mut c1);
    downsample_half(&c1, w1, h1, &mut c2);

    let p_lvls: [(&[u8], usize, usize); 3] = [(prev, w, h), (&p1, w1, h1), (&p2, w2, h2)];
    let c_lvls: [(&[u8], usize, usize); 3] = [(curr, w, h), (&c1, w1, h1), (&c2, w2, h2)];
    let half = (win_size / 2) as i32;
    let n = status.len();
    status.fill(1);
    let mut patch_i = vec![0.0f32; win_size * win_size];
    let mut patch_dx = vec![0.0f32; win_size * win_size];
    let mut patch_dy = vec![0.0f32; win_size * win_size];

    for i in 0..n {
        next_xy[2 * i] = prev_xy[2 * i] * 0.25;
        next_xy[2 * i + 1] = prev_xy[2 * i + 1] * 0.25;
    }

    for lvl in (0..3).rev() {
        let (pi, lw, lh) = p_lvls[lvl];
        let (ci, _, _) = c_lvls[lvl];
        let scale = 1.0 / (1usize << lvl) as f32;
        let max_x = (lw as f32) - (half as f32) - 3.0;
        let max_y = (lh as f32) - (half as f32) - 3.0;
        let min_p = (half as f32) + 2.0;
        if lw < win_size + 4 || lh < win_size + 4 {
            if lvl > 0 {
                for i in 0..n {
                    next_xy[2 * i] *= 2.0;
                    next_xy[2 * i + 1] *= 2.0;
                }
            } else {
                status.fill(0);
            }
            continue;
        }

        for i in 0..n {
            if status[i] == 0 {
                continue;
            }
            let px = prev_xy[2 * i] * scale;
            let py = prev_xy[2 * i + 1] * scale;
            if px < min_p || py < min_p || px > max_x || py > max_y {
                if lvl == 0 {
                    status[i] = 0;
                } else {
                    next_xy[2 * i] *= 2.0;
                    next_xy[2 * i + 1] *= 2.0;
                }
                continue;
            }
            let mut gxx = 0.0f32;
            let mut gxy = 0.0f32;
            let mut gyy = 0.0f32;
            let mut idx = 0usize;
            for wy in -half..=half {
                for wx in -half..=half {
                    let sx = px + wx as f32;
                    let sy = py + wy as f32;
                    let val = sample_bilinear(pi, lw, lh, sx, sy);
                    let ix = 0.5
                        * (sample_bilinear(pi, lw, lh, sx + 1.0, sy)
                            - sample_bilinear(pi, lw, lh, sx - 1.0, sy));
                    let iy = 0.5
                        * (sample_bilinear(pi, lw, lh, sx, sy + 1.0)
                            - sample_bilinear(pi, lw, lh, sx, sy - 1.0));
                    patch_i[idx] = val;
                    patch_dx[idx] = ix;
                    patch_dy[idx] = iy;
                    gxx += ix * ix;
                    gxy += ix * iy;
                    gyy += iy * iy;
                    idx += 1;
                }
            }
            let det = gxx * gyy - gxy * gxy;
            let area = (win_size * win_size) as f32;
            let min_eig =
                0.5 * ((gxx + gyy) - ((gxx - gyy).powi(2) + 4.0 * gxy * gxy).sqrt()) / area;
            if det < 1e-4 || min_eig < 0.0005 * 255.0 * 255.0 * 0.0001 {
                status[i] = 0;
                continue;
            }
            let mut nx = next_xy[2 * i];
            let mut ny = next_xy[2 * i + 1];
            for _ in 0..max_iter {
                if nx < min_p || ny < min_p || nx > max_x || ny > max_y {
                    status[i] = 0;
                    break;
                }
                let mut bx = 0.0f32;
                let mut by = 0.0f32;
                let mut k = 0usize;
                for wy in -half..=half {
                    for wx in -half..=half {
                        let di = patch_i[k]
                            - sample_bilinear(ci, lw, lh, nx + wx as f32, ny + wy as f32);
                        bx += di * patch_dx[k];
                        by += di * patch_dy[k];
                        k += 1;
                    }
                }
                let vx = (gyy * bx - gxy * by) / det;
                let vy = (gxx * by - gxy * bx) / det;
                nx += vx;
                ny += vy;
                if vx * vx + vy * vy < 1e-6 {
                    break;
                }
            }
            if status[i] == 1 {
                next_xy[2 * i] = if lvl > 0 { nx * 2.0 } else { nx };
                next_xy[2 * i + 1] = if lvl > 0 { ny * 2.0 } else { ny };
            }
        }
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    fn textured_frame(w: usize, h: usize, dx: f32, dy: f32) -> Vec<u8> {
        let mut out = vec![0u8; w * h];
        for y in 0..h {
            for x in 0..w {
                let sx = x as f32 - dx;
                let sy = y as f32 - dy;
                let v = 128.0
                    + 55.0 * (sx * 0.23).sin() * (sy * 0.19).cos()
                    + 45.0 * (sx * 0.41 + sy * 0.37).cos();
                out[y * w + x] = v.clamp(0.0, 255.0) as u8;
            }
        }
        out
    }

    #[test]
    fn detect_fast9_finds_square_corners_and_skips_flat() {
        let (w, h) = (48, 48);
        let flat = vec![100u8; w * h];
        let mut out = Vec::new();
        detect_fast9(&flat, w, h, 4, 20, &mut out);
        assert!(out.is_empty());

        let mut img = vec![20u8; w * h];
        // Four separated bright 3x3 dots so each dot has >= 3 compass ring points darker than center.
        for &(cx, cy) in &[(12usize, 12usize), (34, 12), (12, 34), (34, 34)] {
            for dy in 0..3 {
                for dx in 0..3 {
                    img[(cy + dy) * w + (cx + dx)] = 230;
                }
            }
        }
        detect_fast9(&img, w, h, 4, 20, &mut out);
        assert!(out.len() / 3 >= 4);
    }

    #[test]
    fn lk_track_recovers_translation_and_drops_flat_or_border_points() {
        let (w, h) = (128, 128);
        let prev = textured_frame(w, h, 0.0, 0.0);
        let curr = textured_frame(w, h, 3.0, -2.0);
        let prev_xy = [48.0, 48.0, 80.0, 72.0, 2.0, 2.0];
        let mut next_xy = [0.0f32; 6];
        let mut status = [0u8; 3];
        lk_track(
            FlowFrames {
                prev: &prev,
                curr: &curr,
                w,
                h,
            },
            &prev_xy,
            &mut next_xy,
            &mut status,
            15,
            20,
        );
        assert_eq!(status[0], 1);
        assert_eq!(status[1], 1);
        assert_eq!(status[2], 0);
        assert!((next_xy[0] - 51.0).abs() < 0.5);
        assert!((next_xy[1] - 46.0).abs() < 0.5);
        assert!((next_xy[2] - 83.0).abs() < 0.5);
        assert!((next_xy[3] - 70.0).abs() < 0.5);
    }
}

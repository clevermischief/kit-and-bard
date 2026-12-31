//! Coarse Hough centre voting (Lowe, 2004, https://doi.org/10.1023/B:VISI.0000029664.99615.94),
//! deterministic similarity RANSAC (Fischler & Bolles, 1981, https://doi.org/10.1145/358669.358692),
//! least-squares affine refinement, and 2-round normalised-DLT homography (Hartley, 1997,
//! https://doi.org/10.1109/34.601246). Mirrors `placements.ts`, `align.ts`, and `quad.ts`.

use crate::lsh::Pair;

const CELLS: f32 = 16.0;
const FLOOR: f32 = 8.0;
const MOST: usize = 4;

#[derive(Clone, Copy)]
pub struct Placement {
    pub inliers: u32,
    pub corners: [(f32, f32); 4], // percent of scene (0..100)
    pub tilted: Option<[(f32, f32); 4]>,
}

#[derive(Clone, Copy)]
struct Transform {
    a: f64,
    b: f64,
    c: f64,
    d: f64,
    e: f64,
    f: f64,
}

#[inline(always)]
fn predict(t: Transform, x: f64, y: f64) -> (f64, f64) {
    (t.a * x + t.b * y + t.e, t.c * x + t.d * y + t.f)
}

fn similar(p: Pair, q: Pair) -> Option<Transform> {
    let x = (p.x - q.x) as f64;
    let y = (p.y - q.y) as f64;
    let u = (p.u - q.u) as f64;
    let v = (p.v - q.v) as f64;
    let norm = x * x + y * y;
    if norm < 144.0 {
        return None;
    }
    let a = (x * u + y * v) / norm;
    let c = (x * v - y * u) / norm;
    let s2 = a * a + c * c;
    if !(0.05..=32.0).contains(&s2) {
        return None;
    }
    Some(Transform {
        a,
        b: -c,
        c,
        d: a,
        e: p.u as f64 - a * p.x as f64 + c * p.y as f64,
        f: p.v as f64 - c * p.x as f64 - a * p.y as f64,
    })
}

fn fit_affine(pts: &[Pair]) -> Option<Transform> {
    let n = pts.len() as f64;
    if n < 3.0 {
        return None;
    }
    let (mut mx, mut my, mut mu, mut mv) = (0.0, 0.0, 0.0, 0.0);
    for p in pts {
        mx += p.x as f64;
        my += p.y as f64;
        mu += p.u as f64;
        mv += p.v as f64;
    }
    mx /= n;
    my /= n;
    mu /= n;
    mv /= n;
    let (mut xx, mut xy, mut yy, mut xu, mut yu, mut xv, mut yv) =
        (0.0, 0.0, 0.0, 0.0, 0.0, 0.0, 0.0);
    for p in pts {
        let dx = p.x as f64 - mx;
        let dy = p.y as f64 - my;
        let du = p.u as f64 - mu;
        let dv = p.v as f64 - mv;
        xx += dx * dx;
        xy += dx * dy;
        yy += dy * dy;
        xu += dx * du;
        yu += dy * du;
        xv += dx * dv;
        yv += dy * dv;
    }
    let det = xx * yy - xy * xy;
    if det < 1.0 {
        return None;
    }
    let a = (xu * yy - yu * xy) / det;
    let b = (yu * xx - xu * xy) / det;
    let c = (xv * yy - yv * xy) / det;
    let d = (yv * xx - xv * xy) / det;
    if a * d - b * c <= 0.0 {
        return None;
    }
    Some(Transform {
        a,
        b,
        c,
        d,
        e: mu - a * mx - b * my,
        f: mv - c * mx - d * my,
    })
}

type Plane = [f64; 9];

fn move_plane(m: &Plane, x: f64, y: f64) -> (f64, f64) {
    let w = m[6] * x + m[7] * y + m[8];
    (
        (m[0] * x + m[1] * y + m[2]) / w,
        (m[3] * x + m[4] * y + m[5]) / w,
    )
}

fn compose(b: &Plane, a: &Plane) -> Plane {
    let mut out = [0.0; 9];
    for r in 0..3 {
        for c in 0..3 {
            out[r * 3 + c] = b[r * 3] * a[c] + b[r * 3 + 1] * a[3 + c] + b[r * 3 + 2] * a[6 + c];
        }
    }
    let s = if out[8].abs() > 1e-12 { out[8] } else { 1.0 };
    for v in &mut out {
        *v /= s;
    }
    out
}

fn norm_transform(xs: &[f64], ys: &[f64]) -> (Plane, Plane) {
    let n = xs.len() as f64;
    let mx: f64 = xs.iter().sum::<f64>() / n;
    let my: f64 = ys.iter().sum::<f64>() / n;
    let spread: f64 = xs.iter().zip(ys).map(|(x, y)| (x - mx).hypot(y - my)).sum();
    let s = if spread > 1e-9 {
        core::f64::consts::SQRT_2 * n / spread
    } else {
        1.0
    };
    let to = [s, 0.0, -s * mx, 0.0, s, -s * my, 0.0, 0.0, 1.0];
    let back = [1.0 / s, 0.0, mx, 0.0, 1.0 / s, my, 0.0, 0.0, 1.0];
    (to, back)
}

fn solve8(mut mat: [[f64; 9]; 8]) -> Option<[f64; 8]> {
    for col in 0..8 {
        let mut piv = col;
        for r in (col + 1)..8 {
            if mat[r][col].abs() > mat[piv][col].abs() {
                piv = r;
            }
        }
        if mat[piv][col].abs() < 1e-10 {
            return None;
        }
        mat.swap(col, piv);
        let lead = mat[col];
        for (r, row) in mat.iter_mut().enumerate() {
            if r == col {
                continue;
            }
            let f = row[col] / lead[col];
            if f != 0.0 {
                for k in col..9 {
                    row[k] -= f * lead[k];
                }
            }
        }
    }
    Some(core::array::from_fn(|i| mat[i][8] / mat[i][i]))
}

fn fit_homography(pts: &[Pair]) -> Option<Plane> {
    if pts.len() < 4 {
        return None;
    }
    let xs: Vec<f64> = pts.iter().map(|p| p.x as f64).collect();
    let ys: Vec<f64> = pts.iter().map(|p| p.y as f64).collect();
    let us: Vec<f64> = pts.iter().map(|p| p.u as f64).collect();
    let vs: Vec<f64> = pts.iter().map(|p| p.v as f64).collect();
    let (fto, _) = norm_transform(&xs, &ys);
    let (ito, iback) = norm_transform(&us, &vs);
    let mut normal = [[0.0f64; 9]; 8];
    for p in pts {
        let (ax, ay) = move_plane(&fto, p.x as f64, p.y as f64);
        let (bx, by) = move_plane(&ito, p.u as f64, p.v as f64);
        let eqs = [
            [ax, ay, 1.0, 0.0, 0.0, 0.0, -bx * ax, -bx * ay, bx],
            [0.0, 0.0, 0.0, ax, ay, 1.0, -by * ax, -by * ay, by],
        ];
        for eq in &eqs {
            for i in 0..8 {
                let l = eq[i];
                if l == 0.0 {
                    continue;
                }
                for k in 0..9 {
                    normal[i][k] += l * eq[k];
                }
            }
        }
    }
    let h = solve8(normal)?;
    let inner = [h[0], h[1], h[2], h[3], h[4], h[5], h[6], h[7], 1.0];
    Some(compose(&iback, &compose(&inner, &fto)))
}

fn sound_quad(c: &[(f64, f64); 4]) -> bool {
    let mut sign = 0.0f64;
    for i in 0..4 {
        let p0 = c[i];
        let p1 = c[(i + 1) & 3];
        let p2 = c[(i + 2) & 3];
        let cross = (p1.0 - p0.0) * (p2.1 - p1.1) - (p1.1 - p0.1) * (p2.0 - p1.0);
        if cross.abs() < 1e-6 || !cross.is_finite() {
            return false;
        }
        if sign == 0.0 {
            sign = cross;
        } else if cross * sign <= 0.0 {
            return false;
        }
    }
    true
}

fn spread_x(pts: &[Pair]) -> f64 {
    let (mut mn, mut mx) = (f32::INFINITY, f32::NEG_INFINITY);
    for p in pts {
        mn = mn.min(p.x);
        mx = mx.max(p.x);
    }
    (mx - mn) as f64
}

fn spread_y(pts: &[Pair]) -> f64 {
    let (mut mn, mut mx) = (f32::INFINITY, f32::NEG_INFINITY);
    for p in pts {
        mn = mn.min(p.y);
        mx = mx.max(p.y);
    }
    (mx - mn) as f64
}

fn tilted_corners(
    model: Transform,
    best: &[Pair],
    samples: &[Pair],
    fw: f64,
    fh: f64,
) -> Option<[(f64, f64); 4]> {
    let scale = model.a.hypot(model.c);
    let lim = (0.035 * fw * scale).max(4.0).powi(2);
    let mut hits: Vec<Pair> = best.to_vec();
    let mut plane: Option<Plane> = None;
    for _ in 0..2 {
        if hits.len() < 16 || spread_x(&hits) < 0.55 * fw || spread_y(&hits) < 0.55 * fh {
            return None;
        }
        let map = fit_homography(&hits)?;
        plane = Some(map);
        hits.clear();
        let mut seen: Vec<u32> = Vec::new();
        for &p in samples {
            let (ax, ay) = move_plane(&map, p.x as f64, p.y as f64);
            let du = ax - p.u as f64;
            let dv = ay - p.v as f64;
            if du * du + dv * dv <= lim {
                let key = ((p.x * 64.0) as u32) ^ (((p.y * 64.0) as u32).wrapping_mul(4096));
                if !seen.contains(&key) {
                    seen.push(key);
                    hits.push(p);
                }
            }
        }
    }
    let map = plane?;
    if hits.len() < best.len() {
        return None;
    }
    let raw = [(0.0, 0.0), (fw, 0.0), (fw, fh), (0.0, fh)];
    let corners: [(f64, f64); 4] = raw.map(|(x, y)| move_plane(&map, x, y));
    let allowed = 0.14 * fw * scale;
    for (i, &(cx, cy)) in corners.iter().enumerate() {
        let (fx, fy) = predict(model, raw[i].0, raw[i].1);
        if !cx.is_finite() || !cy.is_finite() || (cx - fx).hypot(cy - fy) > allowed {
            return None;
        }
    }
    sound_quad(&corners).then_some(corners)
}

fn align_group(group: &mut [Pair], fw: f64, fh: f64, sw: f64, sh: f64) -> Option<Placement> {
    group.sort_unstable_by_key(|p| p.error);
    let n = group.len().min(110);
    let samples = &group[..n];
    // Assign compact point IDs so each distinct reference point is counted once.
    let mut pt_id = [0u16; 110];
    let mut keys = [0u64; 110];
    let mut n_keys = 0usize;
    for i in 0..n {
        let k = (samples[i].x.to_bits() as u64) | ((samples[i].y.to_bits() as u64) << 32);
        let mut found = n_keys;
        for (j, &key) in keys.iter().enumerate().take(n_keys) {
            if key == k {
                found = j;
                break;
            }
        }
        if found == n_keys {
            keys[n_keys] = k;
            n_keys += 1;
        }
        pt_id[i] = found as u16;
    }
    let mut marks = [0u32; 110];
    let mut serial = 0u32;
    let mut best_cnt = 0usize;
    let mut best_model: Option<(Transform, f64)> = None;

    let ni = n.min(24);
    let nj = n.min(50);
    for i in 0..ni {
        for j in (i + 1)..nj {
            let Some(m) = similar(samples[i], samples[j]) else {
                continue;
            };
            let lim = (0.035 * fw * m.a.hypot(m.c)).max(4.0).powi(2);
            serial += 1;
            let mut cnt = 0usize;
            for s in 0..n {
                let p = samples[s];
                let du = m.a * p.x as f64 + m.b * p.y as f64 + m.e - p.u as f64;
                let dv = m.c * p.x as f64 + m.d * p.y as f64 + m.f - p.v as f64;
                let id = pt_id[s] as usize;
                if du * du + dv * dv <= lim && marks[id] != serial {
                    marks[id] = serial;
                    cnt += 1;
                }
            }
            if cnt > best_cnt {
                best_cnt = cnt;
                best_model = Some((m, lim));
            }
        }
    }
    let (bm, blim) = best_model?;
    if best_cnt < 7 {
        return None;
    }
    serial += 1;
    let mut best: Vec<Pair> = Vec::with_capacity(best_cnt);
    for s in 0..n {
        let p = samples[s];
        let du = bm.a * p.x as f64 + bm.b * p.y as f64 + bm.e - p.u as f64;
        let dv = bm.c * p.x as f64 + bm.d * p.y as f64 + bm.f - p.v as f64;
        let id = pt_id[s] as usize;
        if du * du + dv * dv <= blim && marks[id] != serial {
            marks[id] = serial;
            best.push(p);
        }
    }
    if spread_x(&best) < fw * 0.24 || spread_y(&best) < fh * 0.22 {
        return None;
    }
    let model = fit_affine(&best)?;
    let raw = [(0.0, 0.0), (fw, 0.0), (fw, fh), (0.0, fh)];
    let pct = |(x, y): (f64, f64)| ((100.0 * x / sw) as f32, (100.0 * y / sh) as f32);
    let corners = raw.map(|(x, y)| pct(predict(model, x, y)));
    let tilted = tilted_corners(model, &best, samples, fw, fh).map(|c| c.map(pct));
    Some(Placement {
        inliers: best.len() as u32,
        corners,
        tilted,
    })
}

fn bbox_iou(a: &[(f32, f32); 4], b: &[(f32, f32); 4]) -> f32 {
    let bounds = |c: &[(f32, f32); 4]| {
        let l = c[0].0.min(c[1].0).min(c[2].0).min(c[3].0).max(0.0);
        let r = c[0].0.max(c[1].0).max(c[2].0).max(c[3].0).min(100.0);
        let t = c[0].1.min(c[1].1).min(c[2].1).min(c[3].1).max(0.0);
        let bt = c[0].1.max(c[1].1).max(c[2].1).max(c[3].1).min(100.0);
        (l, t, r, bt)
    };
    let (al, at, ar, ab) = bounds(a);
    let (bl, bt, br, bb) = bounds(b);
    let iw = (ar.min(br) - al.max(bl)).max(0.0);
    let ih = (ab.min(bb) - at.max(bt)).max(0.0);
    let inter = iw * ih;
    let ua =
        (ar - al).max(0.0) * (ab - at).max(0.0) + (br - bl).max(0.0) * (bb - bt).max(0.0) - inter;
    if ua > 1e-6 { inter / ua } else { 0.0 }
}

pub fn find_placements(
    pairs: &[Pair],
    fw: f32,
    fh: f32,
    sw: f32,
    sh: f32,
    out: &mut Vec<Placement>,
) {
    out.clear();
    let size = sw.max(sh) / CELLS;
    let cols = (sw / size).ceil() as usize + 2;
    let rows = (sh / size).ceil() as usize + 2;
    let mut counts = vec![0u16; cols * rows];
    let mut cell = vec![-1i32; pairs.len()];
    let mut inside = 0usize;
    for (i, p) in pairs.iter().enumerate() {
        let cx = (p.cu / size).floor() as i32 + 1;
        let cy = (p.cv / size).floor() as i32 + 1;
        if cx < 0 || cy < 0 || cx >= cols as i32 || cy >= rows as i32 {
            continue;
        }
        let idx = cy as usize * cols + cx as usize;
        cell[i] = idx as i32;
        counts[idx] += 1;
        inside += 1;
    }
    let chance = (9 * inside) as f32 / counts.len() as f32;
    let floor = FLOOR.max(chance + 3.0 * chance.sqrt());
    let mut peaks: Vec<(usize, usize, u16)> = Vec::new();
    for y in 0..rows {
        for x in 0..cols {
            if counts[y * cols + x] == 0 {
                continue;
            }
            let mut votes = 0u16;
            for ny in y.saturating_sub(1)..=(y + 1).min(rows - 1) {
                for nx in x.saturating_sub(1)..=(x + 1).min(cols - 1) {
                    votes += counts[ny * cols + nx];
                }
            }
            if votes as f32 >= floor {
                peaks.push((x, y, votes));
            }
        }
    }
    peaks.sort_unstable_by_key(|a| std::cmp::Reverse(a.2));
    let mut taken: Vec<(usize, usize)> = Vec::with_capacity(MOST);
    let mut group: Vec<Pair> = Vec::new();
    for (px, py, _) in peaks {
        if taken.len() >= MOST {
            break;
        }
        if taken
            .iter()
            .any(|&(tx, ty)| px.abs_diff(tx) <= 1 && py.abs_diff(ty) <= 1)
        {
            continue;
        }
        taken.push((px, py));
        group.clear();
        for (i, &c) in cell.iter().enumerate() {
            if c >= 0 {
                let cx = c as usize % cols;
                let cy = c as usize / cols;
                if cx.abs_diff(px) <= 1 && cy.abs_diff(py) <= 1 {
                    group.push(pairs[i]);
                }
            }
        }
        if let Some(fit) = align_group(&mut group, fw as f64, fh as f64, sw as f64, sh as f64)
            && fit.inliers >= 10
            && !out.iter().any(|f| bbox_iou(&f.corners, &fit.corners) > 0.5)
        {
            out.push(fit);
        }
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn find_placements_recovers_card_quad_among_outliers() {
        let (fw, fh) = (200.0f32, 300.0f32);
        let (sw, sh) = (1000.0f32, 1000.0f32);
        let (scale, ox, oy) = (1.5f32, 200.0f32, 150.0f32);
        let (cu, cv) = (ox + fw * 0.5 * scale, oy + fh * 0.5 * scale);

        let mut pairs = Vec::new();
        for gy in 0..5 {
            for gx in 0..5 {
                let x = 15.0 + gx as f32 * 42.0;
                let y = 20.0 + gy as f32 * 65.0;
                pairs.push(Pair {
                    x,
                    y,
                    u: ox + x * scale,
                    v: oy + y * scale,
                    cu,
                    cv,
                    error: 4,
                });
            }
        }
        // Add random-looking outliers outside the card.
        for i in 0..8 {
            pairs.push(Pair {
                x: (i * 23 % 180) as f32 + 5.0,
                y: (i * 37 % 280) as f32 + 5.0,
                u: 900.0 - i as f32 * 30.0,
                v: 900.0 - i as f32 * 20.0,
                cu: 800.0,
                cv: 800.0,
                error: 30,
            });
        }

        let mut out = Vec::new();
        find_placements(&pairs, fw, fh, sw, sh, &mut out);
        assert_eq!(out.len(), 1);
        assert!(out[0].inliers >= 20);
        // Expected corners in percent of 1000x1000 scene: (20,15), (50,15), (50,60), (20,60).
        let expected = [(20.0, 15.0), (50.0, 15.0), (50.0, 60.0), (20.0, 60.0)];
        for (got, want) in out[0].corners.iter().zip(expected.iter()) {
            assert!(
                (got.0 - want.0).abs() < 0.5,
                "x mismatch: {got:?} vs {want:?}"
            );
            assert!(
                (got.1 - want.1).abs() < 0.5,
                "y mismatch: {got:?} vs {want:?}"
            );
        }
        assert!(out[0].tilted.is_some());
    }

    #[test]
    fn find_placements_rejects_too_few_correspondences() {
        let pairs: Vec<Pair> = (0..5)
            .map(|i| Pair {
                x: i as f32 * 30.0,
                y: i as f32 * 40.0,
                u: i as f32 * 30.0 + 100.0,
                v: i as f32 * 40.0 + 100.0,
                cu: 200.0,
                cv: 250.0,
                error: 2,
            })
            .collect();
        let mut out = Vec::new();
        find_placements(&pairs, 200.0, 300.0, 1000.0, 1000.0, &mut out);
        assert!(out.is_empty());
    }
}

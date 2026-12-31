//! WebAssembly module for Kit & Bard's on-device physical card scanner.
//! Single-threaded, zero external crates, compiled to `wasm32-unknown-unknown` with `+simd128`.

mod align;
mod features;
mod flow;
mod img;
mod lsh;
mod patterns;

use align::{Placement, find_placements};
use features::{FeatureScratch, LevelSpec, describe_level};
use flow::{FlowFrames, detect_fast9, lk_track};
use img::{downsample_q8, rgba_to_gray};
use lsh::{DEFAULT_GATE, LshIndex};
use std::alloc::{Layout, alloc as std_alloc, dealloc as std_dealloc};

#[unsafe(no_mangle)]
pub extern "C" fn alloc(len: usize) -> *mut u8 {
    let layout = Layout::from_size_align(len.max(1), 8).unwrap();
    unsafe { std_alloc(layout) }
}

/// # Safety
/// `ptr` must have been allocated by `alloc(len)` and not yet freed.
#[unsafe(no_mangle)]
pub unsafe extern "C" fn dealloc(ptr: *mut u8, len: usize) {
    let layout = Layout::from_size_align(len.max(1), 8).unwrap();
    unsafe { std_dealloc(ptr, layout) }
}

struct State {
    orig: Vec<u8>,
    lvl: Vec<u8>,
    feat: FeatureScratch,
    probe: Vec<u64>, // 6 u64s/pt: [x|y, angle|unit, b0, b1, b2, b3]
    index: LshIndex,
    places: Vec<Placement>,
    res: Vec<u32>,
    last_points: u32,
}

impl State {
    const fn new() -> Self {
        Self {
            orig: Vec::new(),
            lvl: Vec::new(),
            feat: FeatureScratch::new(),
            probe: Vec::new(),
            index: LshIndex::new(),
            places: Vec::new(),
            res: Vec::new(),
            last_points: 0,
        }
    }
}

// WASM linear memory is single-threaded per Web Worker instance.
static mut STATE: State = State::new();
fn state() -> &'static mut State {
    unsafe { &mut *std::ptr::addr_of_mut!(STATE) }
}

#[unsafe(no_mangle)]
pub extern "C" fn result_ptr() -> *const u32 {
    state().res.as_ptr()
}

#[unsafe(no_mangle)]
pub extern "C" fn result_len() -> usize {
    state().res.len()
}

#[unsafe(no_mangle)]
pub extern "C" fn last_points() -> u32 {
    state().last_points
}

/// Describe a single RGBA image at one scale (`unit`) into `res` as packed 12-u32 records:
/// `[x: f32, y: f32, angle: f32, unit: f32, b0..b7: u32]`.
///
/// # Safety
/// `ptr` must point to `w * h * 4` readable RGBA bytes.
#[unsafe(no_mangle)]
pub unsafe extern "C" fn describe_rgba(
    ptr: *const u8,
    w: usize,
    h: usize,
    dw: usize,
    dh: usize,
    limit: usize,
    unit: f32,
    cell: usize,
) -> u32 {
    let rgba = unsafe { std::slice::from_raw_parts(ptr, w * h * 4) };
    let s = state();
    rgba_to_gray(rgba, w * h, &mut s.orig);
    s.res.clear();
    let (orig, lvl, feat, res) = (&s.orig, &mut s.lvl, &mut s.feat, &mut s.res);
    let gray: &[u8] = if dw == w && dh == h {
        orig.as_slice()
    } else {
        downsample_q8(orig, w, h, dw, dh, lvl);
        lvl.as_slice()
    };
    describe_level(
        gray,
        dw,
        dh,
        LevelSpec { limit, unit, cell },
        feat,
        |x, y, a, u, bits| {
            res.push(x.to_bits());
            res.push(y.to_bits());
            res.push(a.to_bits());
            res.push(u.to_bits());
            for word in bits {
                res.push(word as u32);
                res.push((word >> 32) as u32);
            }
        },
    );
    (res.len() / 12) as u32
}

#[unsafe(no_mangle)]
pub extern "C" fn index_clear() {
    state().index.clear();
}

/// Add a pre-extracted cover to the WASM LSH index using packed arrays from JS/IndexedDB.
///
/// # Safety
/// When `n > 0`, `x_ptr`, `y_ptr`, `a_ptr`, `u_ptr` must each point to `n` readable `f32` values
/// and `bits_ptr` must point to `n * 8` readable `u32` values.
#[unsafe(no_mangle)]
pub unsafe extern "C" fn index_add_packed(
    w: f32,
    h: f32,
    n: usize,
    x_ptr: *const f32,
    y_ptr: *const f32,
    a_ptr: *const f32,
    u_ptr: *const f32,
    bits_ptr: *const u32,
) -> u32 {
    let s = state();
    let cid = s.index.begin_cover(w, h);
    if n == 0 {
        return cid as u32;
    }
    let xs = unsafe { std::slice::from_raw_parts(x_ptr, n) };
    let ys = unsafe { std::slice::from_raw_parts(y_ptr, n) };
    let angles = unsafe { std::slice::from_raw_parts(a_ptr, n) };
    let units = unsafe { std::slice::from_raw_parts(u_ptr, n) };
    let bits = unsafe { std::slice::from_raw_parts(bits_ptr, n * 8) };
    for i in 0..n {
        let b = i * 8;
        let packed = [
            bits[b] as u64 | ((bits[b + 1] as u64) << 32),
            bits[b + 2] as u64 | ((bits[b + 3] as u64) << 32),
            bits[b + 4] as u64 | ((bits[b + 5] as u64) << 32),
            bits[b + 6] as u64 | ((bits[b + 7] as u64) << 32),
        ];
        s.index
            .push_point(cid, xs[i], ys[i], angles[i], units[i], packed);
    }
    cid as u32
}

#[unsafe(no_mangle)]
pub extern "C" fn index_build() {
    state().index.build();
}

/// Run the 6-level TEBLID-256 pyramid, balanced LSH matching, Hough voting,
/// RANSAC similarity, affine refinement, and homography placement inside WASM.
/// Returns packed 19-u32 placements in `res`:
/// `[cover_idx: u32, inliers: u32, has_tilted: u32, c0x,c0y..c3x,c3y (8 f32), t0x,t0y..t3x,t3y (8 f32)]`.
///
/// # Safety
/// `ptr` must point to `w * h * 4` readable RGBA bytes.
#[unsafe(no_mangle)]
pub unsafe extern "C" fn locate_rgba(ptr: *const u8, w: usize, h: usize) -> u32 {
    let rgba = unsafe { std::slice::from_raw_parts(ptr, w * h * 4) };
    let s = state();
    rgba_to_gray(rgba, w * h, &mut s.orig);
    s.probe.clear();
    let max_dim = w.max(h) as f32;
    let sizes: &[f32] = &[1180.0, 900.0, 685.0, 520.0, 395.0, 300.0];
    let (orig, lvl, feat, probe) = (&s.orig, &mut s.lvl, &mut s.feat, &mut s.probe);
    for &sz in sizes {
        let scale = sz / max_dim;
        if scale > 1.0 {
            continue;
        }
        let dw = (w as f32 * scale).round() as usize;
        let dh = (h as f32 * scale).round() as usize;
        if dw < 42 || dh < 42 {
            continue;
        }
        downsample_q8(orig, w, h, dw, dh, lvl);
        let lim = ((dw * dh) / 125).min(2000);
        describe_level(
            lvl,
            dw,
            dh,
            LevelSpec {
                limit: lim,
                unit: 1.0 / scale,
                cell: 48,
            },
            feat,
            |x, y, a, u, bits| {
                probe.push((x.to_bits() as u64) | ((y.to_bits() as u64) << 32));
                probe.push((a.to_bits() as u64) | ((u.to_bits() as u64) << 32));
                probe.extend_from_slice(&bits);
            },
        );
    }
    s.last_points = (s.probe.len() / 6) as u32;
    s.index.match_probes(&s.probe, DEFAULT_GATE);
    s.res.clear();
    let (sw, sh) = (w as f32, h as f32);
    for &cid in &s.index.active_covers {
        let r = cid as usize;
        let pairs = &s.index.votes[r];
        if pairs.len() < 10 {
            continue;
        }
        let fw = s.index.cover_w[r];
        let fh = s.index.cover_h[r];
        find_placements(pairs, fw, fh, sw, sh, &mut s.places);
        for pl in &s.places {
            s.res.push(r as u32);
            s.res.push(pl.inliers);
            s.res.push(pl.tilted.is_some() as u32);
            for (x, y) in pl.corners {
                s.res.push(x.to_bits());
                s.res.push(y.to_bits());
            }
            let tc = pl.tilted.unwrap_or([(0.0, 0.0); 4]);
            for (x, y) in tc {
                s.res.push(x.to_bits());
                s.res.push(y.to_bits());
            }
        }
    }
    (s.res.len() / 19) as u32
}

/// Detect FAST-9 corners on a grayscale buffer, writing `(x, y, score)` u32 triples to `res`.
///
/// # Safety
/// `ptr` must point to `w * h` readable grayscale bytes.
#[unsafe(no_mangle)]
pub unsafe extern "C" fn fast9_gray(
    ptr: *const u8,
    w: usize,
    h: usize,
    border: usize,
    thresh: i32,
) -> u32 {
    let gray = unsafe { std::slice::from_raw_parts(ptr, w * h) };
    let s = state();
    detect_fast9(gray, w, h, border, thresh, &mut s.res);
    (s.res.len() / 3) as u32
}

/// Track `n` points between two grayscale frames with 3-level pyramidal Lucas-Kanade optical flow.
///
/// # Safety
/// When `n > 0`, `prev_ptr` and `curr_ptr` must point to `w * h` readable bytes, `prev_xy_ptr`
/// to `2 * n` readable `f32` values, `next_xy_ptr` to `2 * n` writable `f32` values, and
/// `status_ptr` to `n` writable bytes.
#[unsafe(no_mangle)]
pub unsafe extern "C" fn optical_flow_lk(
    prev_ptr: *const u8,
    curr_ptr: *const u8,
    w: usize,
    h: usize,
    prev_xy_ptr: *const f32,
    next_xy_ptr: *mut f32,
    status_ptr: *mut u8,
    n: usize,
    win_size: usize,
    max_iter: usize,
) {
    if n == 0 {
        return;
    }
    let prev = unsafe { std::slice::from_raw_parts(prev_ptr, w * h) };
    let curr = unsafe { std::slice::from_raw_parts(curr_ptr, w * h) };
    let prev_xy = unsafe { std::slice::from_raw_parts(prev_xy_ptr, n * 2) };
    let next_xy = unsafe { std::slice::from_raw_parts_mut(next_xy_ptr, n * 2) };
    let status = unsafe { std::slice::from_raw_parts_mut(status_ptr, n) };
    lk_track(
        FlowFrames { prev, curr, w, h },
        prev_xy,
        next_xy,
        status,
        win_size,
        max_iter,
    );
}

#[cfg(test)]
mod tests {
    use super::*;

    fn synthetic_cover_rgba(w: usize, h: usize) -> Vec<u8> {
        let mut rgba = vec![255u8; w * h * 4];
        for y in 0..h {
            for x in 0..w {
                // High-contrast non-repeating textured blocks so keypoints have distinct descriptors.
                let bx = (x / 14) as u32;
                let by = (y / 14) as u32;
                let hash = bx
                    .wrapping_mul(2654435761)
                    .wrapping_add(by.wrapping_mul(2246822519));
                let base = if (hash >> 24) & 1 == 1 { 235 } else { 25 };
                let grad = (((x * 3 + y * 5) % 32) as i32) - 16;
                let v = (base + grad).clamp(0, 255) as u8;
                let i = (y * w + x) * 4;
                rgba[i] = v;
                rgba[i + 1] = v;
                rgba[i + 2] = v;
            }
        }
        rgba
    }

    #[test]
    fn ffi_describe_index_and_locate_finds_embedded_cover() {
        let (cw, ch) = (220usize, 320usize);
        let cover = synthetic_cover_rgba(cw, ch);
        // 900x900 matches one of locate_rgba's pyramid scales at 1.0x.
        let (sw, sh) = (900usize, 900usize);
        let mut scene = vec![120u8; sw * sh * 4];
        for y in 0..ch {
            for x in 0..cw {
                let src = (y * cw + x) * 4;
                let dst = ((y + 240) * sw + (x + 270)) * 4;
                scene[dst..dst + 4].copy_from_slice(&cover[src..src + 4]);
            }
        }

        unsafe {
            let n = describe_rgba(cover.as_ptr(), cw, ch, cw, ch, 400, 1.0, 24) as usize;
            assert!(
                n >= 20,
                "expected >=20 keypoints on synthetic cover, got {n}"
            );
            let raw = std::slice::from_raw_parts(result_ptr(), result_len());
            assert_eq!(raw.len(), n * 12);

            let mut xs = Vec::with_capacity(n);
            let mut ys = Vec::with_capacity(n);
            let mut angles = Vec::with_capacity(n);
            let mut units = Vec::with_capacity(n);
            let mut bits = Vec::with_capacity(n * 8);
            for i in 0..n {
                let b = i * 12;
                xs.push(f32::from_bits(raw[b]));
                ys.push(f32::from_bits(raw[b + 1]));
                angles.push(f32::from_bits(raw[b + 2]));
                units.push(f32::from_bits(raw[b + 3]));
                bits.extend_from_slice(&raw[b + 4..b + 12]);
            }

            index_clear();
            let cid = index_add_packed(
                cw as f32,
                ch as f32,
                n,
                xs.as_ptr(),
                ys.as_ptr(),
                angles.as_ptr(),
                units.as_ptr(),
                bits.as_ptr(),
            );
            assert_eq!(cid, 0);
            index_build();

            let found = locate_rgba(scene.as_ptr(), sw, sh);
            assert!(last_points() >= 20);
            assert_eq!(found, 1, "expected 1 located cover");
            let out = std::slice::from_raw_parts(result_ptr(), result_len());
            assert_eq!(out[0], 0); // cover_idx
            assert!(out[1] >= 15); // inliers
            let tl_x = f32::from_bits(out[3]);
            let tl_y = f32::from_bits(out[4]);
            assert!((tl_x - (270.0 / 900.0 * 100.0)).abs() < 2.0);
            assert!((tl_y - (240.0 / 900.0 * 100.0)).abs() < 2.0);
            index_clear();
        }
    }
}

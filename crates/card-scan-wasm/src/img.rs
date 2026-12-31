//! Low-level grayscale, resampling, blur, and integral-image helpers.

pub fn rgba_to_gray(rgba: &[u8], n: usize, out: &mut Vec<u8>) {
    out.resize(n, 0);
    for (i, px) in out.iter_mut().enumerate().take(n) {
        let p = i * 4;
        let r = rgba[p] as u32;
        let g = rgba[p + 1] as u32;
        let b = rgba[p + 2] as u32;
        *px = ((77 * r + 150 * g + 29 * b + 128) >> 8) as u8;
    }
}

/// Q8 fixed-point bilinear downsample (zero integer division in the inner loop).
pub fn downsample_q8(src: &[u8], sw: usize, sh: usize, dw: usize, dh: usize, dst: &mut Vec<u8>) {
    dst.resize(dw * dh, 0);
    if sw == dw && sh == dh {
        dst.copy_from_slice(&src[..sw * sh]);
        return;
    }
    if sw < 2 || sh < 2 {
        dst.fill(src.first().copied().unwrap_or(0));
        return;
    }
    let mut x0s = [0u16; 2048];
    let mut wxs = [0u16; 2048];
    let sx = sw as f32 / dw as f32;
    let sy = sh as f32 / dh as f32;
    for x in 0..dw {
        let fx = ((x as f32 + 0.5) * sx - 0.5).clamp(0.0, (sw - 1) as f32);
        let x0 = (fx as usize).min(sw - 2);
        x0s[x] = x0 as u16;
        wxs[x] = ((fx - x0 as f32) * 256.0) as u16;
    }
    for y in 0..dh {
        let fy = ((y as f32 + 0.5) * sy - 0.5).clamp(0.0, (sh - 1) as f32);
        let y0 = (fy as usize).min(sh - 2);
        let wy = ((fy - y0 as f32) * 256.0) as u32;
        let iwy = 256 - wy;
        let r0 = y0 * sw;
        let r1 = (y0 + 1) * sw;
        let dr = y * dw;
        for x in 0..dw {
            let x0 = x0s[x] as usize;
            let wx = wxs[x] as u32;
            let iwx = 256 - wx;
            // SAFETY: x0 <= sw - 2 and y0 <= sh - 2, so all four indices are in bounds.
            unsafe {
                let top = (*src.get_unchecked(r0 + x0) as u32 * iwx
                    + *src.get_unchecked(r0 + x0 + 1) as u32 * wx)
                    >> 8;
                let bot = (*src.get_unchecked(r1 + x0) as u32 * iwx
                    + *src.get_unchecked(r1 + x0 + 1) as u32 * wx)
                    >> 8;
                *dst.get_unchecked_mut(dr + x) = ((top * iwy + bot * wy + 128) >> 8) as u8;
            }
        }
    }
}

/// Fast 2x2 box downsample for the Lucas-Kanade optical-flow pyramid.
pub fn downsample_half(src: &[u8], sw: usize, sh: usize, dst: &mut Vec<u8>) -> (usize, usize) {
    let dw = (sw / 2).max(1);
    let dh = (sh / 2).max(1);
    dst.resize(dw * dh, 0);
    for y in 0..dh {
        let r0 = (y * 2) * sw;
        let r1 = (y * 2 + 1).min(sh - 1) * sw;
        let dr = y * dw;
        for x in 0..dw {
            let x0 = x * 2;
            let x1 = (x0 + 1).min(sw - 1);
            let sum = src[r0 + x0] as u32
                + src[r0 + x1] as u32
                + src[r1 + x0] as u32
                + src[r1 + x1] as u32;
            dst[dr + x] = ((sum + 2) >> 2) as u8;
        }
    }
    (dw, dh)
}

/// Separable 3x3 Gaussian blur `[1, 2, 1] / 4` used to stabilise patch orientation.
pub fn blur3(src: &[u8], w: usize, h: usize, tmp: &mut Vec<u16>, dst: &mut Vec<u8>) {
    let n = w * h;
    tmp.resize(n, 0);
    dst.resize(n, 0);
    if w < 2 || h < 2 {
        dst.copy_from_slice(&src[..n]);
        return;
    }
    for y in 0..h {
        let r = y * w;
        tmp[r] = 3 * src[r] as u16 + src[r + 1] as u16;
        for x in 1..(w - 1) {
            // SAFETY: 1 <= x <= w - 2.
            unsafe {
                *tmp.get_unchecked_mut(r + x) = *src.get_unchecked(r + x - 1) as u16
                    + 2 * (*src.get_unchecked(r + x) as u16)
                    + *src.get_unchecked(r + x + 1) as u16;
            }
        }
        tmp[r + w - 1] = src[r + w - 2] as u16 + 3 * src[r + w - 1] as u16;
    }
    for y in 0..h {
        let ym1 = y.saturating_sub(1) * w;
        let y0 = y * w;
        let yp1 = (y + 1).min(h - 1) * w;
        for x in 0..w {
            // SAFETY: ym1, y0, yp1 are valid row starts and x < w.
            unsafe {
                let s = *tmp.get_unchecked(ym1 + x) as u32
                    + 2 * (*tmp.get_unchecked(y0 + x) as u32)
                    + *tmp.get_unchecked(yp1 + x) as u32;
                *dst.get_unchecked_mut(y0 + x) = ((s + 8) >> 4) as u8;
            }
        }
    }
}

/// Summed-area table of size `(w + 1) * (h + 1)`. Safe in `i32` up to ~8 MPix (`8e6 * 255 < 2^31`).
pub fn integral_image(gray: &[u8], w: usize, h: usize, ii: &mut Vec<i32>) {
    let iw = w + 1;
    ii.resize(iw * (h + 1), 0);
    ii[..iw].fill(0);
    for y in 0..h {
        let mut row_sum = 0i32;
        let grow = y * w;
        let prev = y * iw;
        let curr = (y + 1) * iw;
        ii[curr] = 0;
        for x in 0..w {
            // SAFETY: grow + x < w * h and curr + x + 1 < (w + 1) * (h + 1).
            unsafe {
                row_sum += *gray.get_unchecked(grow + x) as i32;
                *ii.get_unchecked_mut(curr + x + 1) = *ii.get_unchecked(prev + x + 1) + row_sum;
            }
        }
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn rgba_to_gray_computes_bt601_luma() {
        let rgba = [
            255, 0, 0, 10, // red
            0, 255, 0, 20, // green
            0, 0, 255, 30, // blue
            255, 255, 255, 0, // white, alpha ignored
        ];
        let mut out = Vec::new();
        rgba_to_gray(&rgba, 4, &mut out);
        assert_eq!(out, vec![77, 149, 29, 255]);
    }

    #[test]
    fn downsample_q8_preserves_identity_and_handles_small_inputs() {
        let src: Vec<u8> = (0..16).map(|v| (v * 15) as u8).collect();
        let mut dst = Vec::new();
        downsample_q8(&src, 4, 4, 4, 4, &mut dst);
        assert_eq!(dst, src);

        let constant = vec![120u8; 64];
        downsample_q8(&constant, 8, 8, 4, 4, &mut dst);
        assert_eq!(dst, vec![120u8; 16]);

        downsample_q8(&[42], 1, 1, 2, 2, &mut dst);
        assert_eq!(dst, vec![42; 4]);
    }

    #[test]
    fn downsample_half_and_blur3_preserve_uniform_field() {
        let uniform = vec![90u8; 64];
        let mut half = Vec::new();
        assert_eq!(downsample_half(&uniform, 8, 8, &mut half), (4, 4));
        assert_eq!(half, vec![90u8; 16]);

        let mut tmp = Vec::new();
        let mut blurred = Vec::new();
        blur3(&uniform, 8, 8, &mut tmp, &mut blurred);
        assert_eq!(blurred, uniform);
    }

    #[test]
    fn integral_image_matches_direct_rectangle_sums() {
        let (w, h) = (7, 5);
        let gray: Vec<u8> = (0..w * h).map(|i| ((i * 19 + 7) % 251) as u8).collect();
        let mut ii = Vec::new();
        integral_image(&gray, w, h, &mut ii);
        let iw = w + 1;
        for y1 in 0..h {
            for y2 in (y1 + 1)..=h {
                for x1 in 0..w {
                    for x2 in (x1 + 1)..=w {
                        let g = &gray;
                        let expected: i32 = (y1..y2)
                            .flat_map(|y| (x1..x2).map(move |x| g[y * w + x] as i32))
                            .sum();
                        let got = ii[y2 * iw + x2] - ii[y1 * iw + x2] - ii[y2 * iw + x1]
                            + ii[y1 * iw + x1];
                        assert_eq!(got, expected);
                    }
                }
            }
        }
    }
}

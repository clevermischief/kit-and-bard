//! Balanced 10-band x 13-bit LSH index with 64-bit inline pre-check and
//! visual stop-word bucket capping.
//!
//! Bit-sampling LSH follows Indyk & Motwani (1998), https://doi.org/10.1145/276698.276876.
//! Band keys are chosen solely from unlabelled reference descriptor bit balance
//! (`|p(bit=1) - 0.5|` closest to zero) at `build()` time, preventing bucket skew
//! on boosted descriptors such as TEBLID-256 without any labelled training data.

pub const BANDS: usize = 10;
pub const K_BITS: usize = 13;
pub const SLOTS: usize = 1 << K_BITS;
pub const DEFAULT_GATE: u32 = 54;
pub const DEFAULT_MAX_BUCKET: usize = 256;

#[repr(C)]
#[derive(Clone, Copy)]
struct Entry {
    rp: u32,
    cover: u16,
    _pad: u16,
    c0: u64,
}

#[derive(Clone, Copy)]
pub struct Pair {
    pub x: f32,
    pub y: f32,
    pub u: f32,
    pub v: f32,
    pub cu: f32,
    pub cv: f32,
    pub error: u8,
}

pub struct LshIndex {
    pub ref_x: Vec<f32>,
    pub ref_y: Vec<f32>,
    pub ref_angle: Vec<f32>,
    pub ref_unit: Vec<f32>,
    pub ref_bits: Vec<[u64; 4]>,
    pub ref_cover: Vec<u16>,
    pub cover_w: Vec<f32>,
    pub cover_h: Vec<f32>,
    band_bits: [[u8; K_BITS]; BANDS],
    starts: Vec<u32>,
    entries: Vec<Entry>,
    pub built: bool,
    best_err: Vec<u8>,
    best_pt: Vec<u32>,
    touched: Vec<u16>,
    // Per-cover vote lists (reused across frames without reallocating outer Vec).
    pub votes: Vec<Vec<Pair>>,
    pub active_covers: Vec<u16>,
}

impl LshIndex {
    pub const fn new() -> Self {
        Self {
            ref_x: Vec::new(),
            ref_y: Vec::new(),
            ref_angle: Vec::new(),
            ref_unit: Vec::new(),
            ref_bits: Vec::new(),
            ref_cover: Vec::new(),
            cover_w: Vec::new(),
            cover_h: Vec::new(),
            band_bits: [[0; K_BITS]; BANDS],
            starts: Vec::new(),
            entries: Vec::new(),
            built: false,
            best_err: Vec::new(),
            best_pt: Vec::new(),
            touched: Vec::new(),
            votes: Vec::new(),
            active_covers: Vec::new(),
        }
    }

    pub fn clear(&mut self) {
        self.ref_x.clear();
        self.ref_y.clear();
        self.ref_angle.clear();
        self.ref_unit.clear();
        self.ref_bits.clear();
        self.ref_cover.clear();
        self.cover_w.clear();
        self.cover_h.clear();
        self.starts.clear();
        self.entries.clear();
        self.built = false;
    }

    pub fn begin_cover(&mut self, w: f32, h: f32) -> u16 {
        let cid = self.cover_w.len() as u16;
        self.cover_w.push(w);
        self.cover_h.push(h);
        self.built = false;
        cid
    }

    #[inline(always)]
    pub fn push_point(&mut self, cid: u16, x: f32, y: f32, angle: f32, unit: f32, bits: [u64; 4]) {
        self.ref_x.push(x);
        self.ref_y.push(y);
        self.ref_angle.push(angle);
        self.ref_unit.push(unit);
        self.ref_bits.push(bits);
        self.ref_cover.push(cid);
    }

    pub fn build(&mut self) {
        let total = self.ref_x.len();
        self.band_bits = choose_balanced_bands(&self.ref_bits);
        self.starts.clear();
        self.starts.resize(BANDS * SLOTS + 1, 0);
        for p in 0..total {
            let b = &self.ref_bits[p];
            for band in 0..BANDS {
                let slot = band * SLOTS + hash_band(b, &self.band_bits[band]);
                self.starts[slot + 1] += 1;
            }
        }
        for slot in 0..(BANDS * SLOTS) {
            self.starts[slot + 1] += self.starts[slot];
        }
        self.entries.resize(
            total * BANDS,
            Entry {
                rp: 0,
                cover: 0,
                _pad: 0,
                c0: 0,
            },
        );
        let mut filled = self.starts[..BANDS * SLOTS].to_vec();
        for p in 0..total {
            let b = &self.ref_bits[p];
            let cov = self.ref_cover[p];
            for band in 0..BANDS {
                let slot = band * SLOTS + hash_band(b, &self.band_bits[band]);
                let pos = filled[slot] as usize;
                filled[slot] += 1;
                self.entries[pos] = Entry {
                    rp: p as u32,
                    cover: cov,
                    _pad: 0,
                    c0: b[band & 3],
                };
            }
        }
        let nc = self.cover_w.len();
        self.best_err.resize(nc, 255);
        self.best_err.fill(255);
        self.best_pt.resize(nc, 0);
        if self.votes.len() < nc {
            self.votes.resize_with(nc, Vec::new);
        }
        self.built = true;
    }

    pub fn reset_votes(&mut self) {
        for &cid in &self.active_covers {
            self.votes[cid as usize].clear();
        }
        self.active_covers.clear();
    }

    pub fn match_probes(&mut self, probes: &[u64], gate: u32) {
        if !self.built {
            self.build();
        }
        self.reset_votes();
        let n_probe = probes.len() / 6;
        let p_share = gate as f32 / 256.0;
        let check_lim =
            (64.0 * p_share + 2.6 * (64.0 * p_share * (1.0 - p_share)).sqrt()).floor() as u32;
        for i in 0..n_probe {
            let base = i * 6;
            let xy = probes[base];
            let au = probes[base + 1];
            let pb = [
                probes[base + 2],
                probes[base + 3],
                probes[base + 4],
                probes[base + 5],
            ];
            self.touched.clear();
            for band in 0..BANDS {
                let slot = band * SLOTS + hash_band(&pb, &self.band_bits[band]);
                let a = self.starts[slot] as usize;
                let b = self.starts[slot + 1] as usize;
                if b - a > DEFAULT_MAX_BUCKET {
                    continue;
                }
                let pc = pb[band & 3];
                for e_idx in a..b {
                    let ent = unsafe { *self.entries.get_unchecked(e_idx) };
                    let apart = (pc ^ ent.c0).count_ones();
                    if apart <= check_lim {
                        let r = ent.cover as usize;
                        let prior = unsafe { *self.best_err.get_unchecked(r) } as u32;
                        let lim = gate.min(prior.saturating_sub(1));
                        if apart > lim {
                            continue;
                        }
                        let rb = unsafe { *self.ref_bits.get_unchecked(ent.rp as usize) };
                        let d = (pb[0] ^ rb[0]).count_ones()
                            + (pb[1] ^ rb[1]).count_ones()
                            + (pb[2] ^ rb[2]).count_ones()
                            + (pb[3] ^ rb[3]).count_ones();
                        if d <= lim {
                            if prior == 255 {
                                self.touched.push(ent.cover);
                            }
                            unsafe {
                                *self.best_err.get_unchecked_mut(r) = d as u8;
                                *self.best_pt.get_unchecked_mut(r) = ent.rp;
                            }
                        }
                    }
                }
            }
            if !self.touched.is_empty() {
                let u = f32::from_bits(xy as u32);
                let v = f32::from_bits((xy >> 32) as u32);
                let pa = f32::from_bits(au as u32);
                let pu = f32::from_bits((au >> 32) as u32);
                for &cid in &self.touched {
                    let r = cid as usize;
                    let error = self.best_err[r];
                    let rp = self.best_pt[r] as usize;
                    self.best_err[r] = 255;
                    let rx = self.ref_x[rp];
                    let ry = self.ref_y[rp];
                    let sz = pu / self.ref_unit[rp];
                    let (sin, cos) = (pa - self.ref_angle[rp]).sin_cos();
                    let dx = sz * (self.cover_w[r] * 0.5 - rx);
                    let dy = sz * (self.cover_h[r] * 0.5 - ry);
                    let list = &mut self.votes[r];
                    if list.is_empty() {
                        self.active_covers.push(cid);
                    }
                    list.push(Pair {
                        x: rx,
                        y: ry,
                        u,
                        v,
                        cu: u + dx * cos - dy * sin,
                        cv: v + dx * sin + dy * cos,
                        error,
                    });
                }
            }
        }
    }
}

#[inline(always)]
fn hash_band(bits: &[u64; 4], map: &[u8; K_BITS]) -> usize {
    let mut h = 0usize;
    for (k, &bi) in map.iter().enumerate() {
        let idx = bi as usize;
        h |= (((bits[idx >> 6] >> (idx & 63)) & 1) as usize) << k;
    }
    h
}

fn choose_balanced_bands(bits: &[[u64; 4]]) -> [[u8; K_BITS]; BANDS] {
    let n = bits.len();
    let mut ones = [0u32; 256];
    let step = (n / 8192).max(1);
    let mut sampled = 0u32;
    let mut i = 0usize;
    while i < n {
        let b = bits[i];
        for (w, &word) in b.iter().enumerate() {
            let mut v = word;
            while v != 0 {
                let tz = v.trailing_zeros() as usize;
                ones[w * 64 + tz] += 1;
                v &= v - 1;
            }
        }
        sampled += 1;
        i += step;
    }
    let half = sampled as i32 / 2;
    let mut order: [u8; 256] = core::array::from_fn(|idx| idx as u8);
    order.sort_unstable_by_key(|&bi| (ones[bi as usize] as i32 - half).abs());
    let mut map = [[0u8; K_BITS]; BANDS];
    for k in 0..K_BITS {
        for band in 0..BANDS {
            map[band][k] = order[k * BANDS + band];
        }
    }
    map
}

#[cfg(test)]
mod tests {
    use super::*;

    fn hash_pattern(seed: u64) -> [u64; 4] {
        let mut x = seed.wrapping_add(0x9e37_79b9_7f4a_7c15);
        let mut next = || {
            x ^= x >> 12;
            x ^= x << 25;
            x ^= x >> 27;
            x.wrapping_mul(0x2545_f491_4f6c_dd1d)
        };
        [next(), next(), next(), next()]
    }

    fn pack_probe(x: f32, y: f32, angle: f32, unit: f32, bits: [u64; 4]) -> [u64; 6] {
        [
            (x.to_bits() as u64) | ((y.to_bits() as u64) << 32),
            (angle.to_bits() as u64) | ((unit.to_bits() as u64) << 32),
            bits[0],
            bits[1],
            bits[2],
            bits[3],
        ]
    }

    #[test]
    fn lsh_matches_exact_and_near_descriptors_and_rejects_distant_ones() {
        let mut idx = LshIndex::new();
        let c0 = idx.begin_cover(200.0, 300.0);
        let c1 = idx.begin_cover(200.0, 300.0);

        let target = hash_pattern(1);
        idx.push_point(c0, 50.0, 75.0, 0.25, 1.0, target);
        for s in 2..=32 {
            idx.push_point(
                c1,
                10.0 + s as f32,
                20.0 + s as f32,
                0.0,
                1.0,
                hash_pattern(s),
            );
        }
        idx.build();

        // Exact match -> error 0 on cover 0.
        let exact = pack_probe(150.0, 175.0, 0.25, 1.0, target);
        idx.match_probes(&exact, DEFAULT_GATE);
        assert_eq!(idx.active_covers, vec![c0]);
        assert_eq!(idx.votes[c0 as usize].len(), 1);
        assert_eq!(idx.votes[c0 as usize][0].error, 0);

        // 4 flipped bits -> still matched with exact Hamming distance 4.
        let mut near = target;
        near[0] ^= 0b1010_0101;
        let near_probe = pack_probe(150.0, 175.0, 0.25, 1.0, near);
        idx.match_probes(&near_probe, DEFAULT_GATE);
        assert_eq!(idx.votes[c0 as usize].len(), 1);
        assert_eq!(idx.votes[c0 as usize][0].error, 4);

        // Inverted descriptor (Hamming 256) -> rejected.
        let far = [!target[0], !target[1], !target[2], !target[3]];
        let far_probe = pack_probe(150.0, 175.0, 0.25, 1.0, far);
        idx.match_probes(&far_probe, DEFAULT_GATE);
        assert!(idx.votes[c0 as usize].is_empty());

        idx.clear();
        assert!(!idx.built);
        assert!(idx.cover_w.is_empty());
    }
}

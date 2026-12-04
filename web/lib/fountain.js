// Fountain code for beam: every code the receiver reads is useful, whichever ones it misses.
//
// A file is cut into K blocks. Seeds below K carry block <seed> as is (the first pass costs
// nothing extra when no code is missed). Higher seeds carry the XOR of <deg> blocks that a PRNG
// picks from the seed; the sender writes deg into the frame, so only prng() and indices() have
// to match between sender and receiver. beam.go mirrors them exactly; keep them in step.
// The receiver runs Gaussian elimination over GF(2) as codes arrive, so it needs barely more
// than K distinct codes in total, in any order, from any starting point.
(function (root) {
  'use strict';

  // mulberry32
  function prng(seed) {
    let s = seed >>> 0;
    return () => {
      s = (s + 0x6D2B79F5) >>> 0;
      let t = s;
      t = Math.imul(t ^ (t >>> 15), t | 1);
      t ^= t + Math.imul(t ^ (t >>> 7), t | 61);
      return (t ^ (t >>> 14)) >>> 0;
    };
  }

  function indices(K, seed, deg) {
    if (seed < K) return [seed];
    deg = Math.max(1, Math.min(deg, K));
    const r = prng(seed), out = [], seen = new Set();
    while (out.length < deg) { const i = r() % K; if (!seen.has(i)) { seen.add(i); out.push(i); } }
    return out;
  }

  // Sender side only, so it may use Math.random. Small files: a random half of the blocks,
  // which is ideal for elimination. Bigger ones: 10 to 40 blocks, or up to K/20, sparse enough to stay fast
  // and dense enough that a code almost always covers something the receiver lacks.
  function degree(K) {
    if (K <= 64) { let d = 0; for (let i = 0; i < K; i++) d += Math.random() < 0.5; return Math.max(1, d); }
    return 10 + (Math.random() * Math.max(31, K / 20) | 0);
  }

  function xorInto(a, b) {
    const n = a.length, w = n >> 2;
    if (!(a.byteOffset & 3) && !(b.byteOffset & 3)) {
      const a32 = new Uint32Array(a.buffer, a.byteOffset, w), b32 = new Uint32Array(b.buffer, b.byteOffset, w);
      for (let i = 0; i < w; i++) a32[i] ^= b32[i];
      for (let i = w << 2; i < n; i++) a[i] ^= b[i];
    } else for (let i = 0; i < n; i++) a[i] ^= b[i];
  }

  // Sender for one file: K blocks of B bytes, the last one zero-padded.
  function Encoder(data, B) {
    const K = Math.max(1, Math.ceil(data.length / B)), blocks = [];
    for (let i = 0; i < K; i++) { const b = new Uint8Array(B); b.set(data.subarray(i * B, (i + 1) * B)); blocks.push(b); }
    let next = 0;
    return {
      K,
      symbol() {
        const seed = next++;
        if (seed < K) return { seed, deg: 1, data: blocks[seed] };
        const deg = degree(K), out = new Uint8Array(B);
        for (const i of indices(K, seed, deg)) xorInto(out, blocks[i]);
        return { seed, deg, data: out };
      },
    };
  }

  // Receiver for one file. rows[c] is a pivot row whose lowest set bit is c (row echelon form).
  function Decoder(K, B) {
    this.K = K; this.B = B; this.W = (K + 31) >> 5;
    this.rows = new Array(K); this.data = new Array(K);
    this.rank = 0; this.seen = new Set(); this.blocks = null;
  }
  function low(r, from, W) {
    for (let w = from; w < W; w++) if (r[w]) return (w << 5) + 31 - Math.clz32(r[w] & -r[w]);
    return -1;
  }
  Decoder.prototype.done = function () { return this.rank === this.K; };
  // Returns true if this code had not been read before.
  Decoder.prototype.add = function (seed, deg, payload) {
    if (this.done() || this.seen.has(seed)) return false;
    this.seen.add(seed);
    const W = this.W, r = new Uint32Array(W), d = payload.slice();
    for (const i of indices(this.K, seed, deg)) r[i >> 5] |= 1 << (i & 31);
    for (let c = low(r, 0, W); c >= 0; c = low(r, c >> 5, W)) {
      const p = this.rows[c];
      if (!p) {
        this.rows[c] = r; this.data[c] = d;
        if (++this.rank === this.K) this.finish();
        return true;
      }
      for (let w = c >> 5; w < W; w++) r[w] ^= p[w];
      xorInto(d, this.data[c]);
    }
    return true; // nothing new in it, but it was a fresh read
  };
  // Back-substitution, top block down. With copy, it leaves the rows alone (for partial saves).
  Decoder.prototype.solve = function (copy) {
    const K = this.K, W = this.W, out = new Array(K);
    for (let c = K - 1; c >= 0; c--) {
      const r = this.rows[c];
      if (!r) continue;
      const d = copy ? this.data[c].slice() : this.data[c];
      let ok = true;
      for (let w = c >> 5; w < W && ok; w++) {
        let m = r[w];
        if (w === c >> 5) m &= (c & 31) === 31 ? 0 : ~((2 << (c & 31)) - 1);
        while (m) {
          const j = (w << 5) + 31 - Math.clz32(m & -m); m &= m - 1;
          if (!out[j]) { ok = false; break; }
          xorInto(d, out[j]);
        }
      }
      if (ok) out[c] = d;
    }
    return out;
  };
  Decoder.prototype.finish = function () {
    this.blocks = this.solve(false);
    this.rows = this.data = null;
  };
  // The file, or as much of it from the start as is already known.
  Decoder.prototype.bytes = function (size) {
    const blocks = this.blocks || this.solve(true);
    let n = 0; while (n < this.K && blocks[n]) n++;
    const len = Math.min(size, n * this.B), out = new Uint8Array(len);
    for (let i = 0; i * this.B < len; i++) out.set(blocks[i].subarray(0, Math.min(this.B, len - i * this.B)), i * this.B);
    return out;
  };

  root.Fountain = { prng, indices, degree, Encoder, Decoder, xorInto };
})(typeof self !== 'undefined' ? self : globalThis);

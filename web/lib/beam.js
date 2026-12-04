// Beam protocol: files -> stream of equally sized QR codes -> files.
//
// Every frame has exactly the byte length its QR version holds, so every code on screen is the
// same size and the camera never has to re-find it. Bytes travel as base45 in QR alphanumeric
// mode, which every decoder returns intact and which packs 97% as tight as raw bytes.
//
// Frame bytes (big-endian):
//   0  0xB2 (protocol 2)   1-2 session id   3 type: 0 = meta, 1 = data
//   meta: 4 part  5 parts  6-7 length  8.. JSON {"B":block,"f":[[name,size,mime],..],"t":text?}
//   data: 4 file  5-7 K  8-11 seed  12-13 degree  14.. block (see fountain.js)
// Bytes from 4 on are XORed with a fixed keystream, so even padding and plain text come out
// as noise: no stripes or blank areas for the camera to trip over.
// beam.go writes the same frames; keep them in step.
(function (root) {
  'use strict';
  const F = root.Fountain;
  const B45 = '0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZ $%*+-./:';
  const B45I = new Int16Array(128).fill(-1); for (let i = 0; i < 45; i++) B45I[B45.charCodeAt(i)] = i;
  // QR version -> bytes per frame at error level L in alphanumeric mode.
  const SIZES = { 20: 832, 27: 1421, 33: 2006, 40: 2864 };
  const HEAD = 14, MAGIC = 0xB2;
  const pads = {};
  function whiten(b) {
    let k = pads[b.length];
    if (!k) { const r = F.prng(0x10B0B2); k = pads[b.length] = new Uint8Array(b.length); for (let i = 4; i < b.length; i++) k[i] = r() & 255; }
    for (let i = 4; i < b.length; i++) b[i] ^= k[i];
    return b;
  }

  function b45enc(b) {
    let s = '';
    for (let i = 0; i + 1 < b.length; i += 2) { const n = b[i] * 256 + b[i + 1]; s += B45[n % 45] + B45[(n / 45 | 0) % 45] + B45[n / 2025 | 0]; }
    if (b.length & 1) { const n = b[b.length - 1]; s += B45[n % 45] + B45[n / 45 | 0]; }
    return s;
  }
  function b45dec(s) {
    if (s.length % 3 === 1) return null;
    const out = new Uint8Array((s.length / 3 | 0) * 2 + (s.length % 3 ? 1 : 0)); let o = 0;
    for (let i = 0; i < s.length; i += 3) {
      const c = B45I[s.charCodeAt(i)], d = B45I[s.charCodeAt(i + 1)];
      if (c < 0 || d < 0) return null;
      if (i + 2 < s.length) {
        const e = B45I[s.charCodeAt(i + 2)]; if (e < 0) return null;
        const n = c + d * 45 + e * 2025; if (n > 65535) return null;
        out[o++] = n >> 8; out[o++] = n & 255;
      } else { const n = c + d * 45; if (n > 255) return null; out[o++] = n; }
    }
    return out;
  }

  // files: [{name, mime, data: Uint8Array}]
  function Sender(files, version, text) {
    const size = SIZES[version], B = size - HEAD, sid = (Math.random() * 65536) | 0;
    const encs = files.map(f => F.Encoder(f.data, B));
    const json = new TextEncoder().encode(JSON.stringify({ B, f: files.map(f => [f.name, f.data.length, f.mime || '']), t: text ? 1 : 0 }));
    const per = size - 8, parts = Math.max(1, Math.ceil(json.length / per));
    if (parts > 255) throw new Error('Too many files to beam at once.');
    const head = (type) => { const b = new Uint8Array(size); b[0] = MAGIC; b[1] = sid >> 8; b[2] = sid & 255; b[3] = type; return b; };
    const meta = [];
    for (let p = 0; p < parts; p++) {
      const b = head(0), chunk = json.subarray(p * per, (p + 1) * per);
      b[4] = p; b[5] = parts; b[6] = chunk.length >> 8; b[7] = chunk.length & 255; b.set(chunk, 8);
      meta.push(b45enc(whiten(b)));
    }
    const totalK = encs.reduce((a, e) => a + e.K, 0), sent = encs.map(() => 0);
    // Mixed codes go out in proportion to file size. A small file gets a bigger share for its
    // first few mixed codes, so a missed one comes round soon instead of once per whole loop.
    const weight = i => sent[i] < 2 * encs[i].K + 8 ? Math.max(encs[i].K, totalK / 16) : encs[i].K;
    // The plain pass goes smallest file first, so small files are ready to save early.
    const order = encs.map((e, i) => i).sort((a, b) => encs[a].K - encs[b].K || a - b);
    let n = 0, m = 0, plain = 0;
    return {
      version, totalK, bytesPerCode: B,
      meta: i => meta[i % parts],
      shown: () => n,
      // Next frame: a meta frame now and then for late arrivals, the plain blocks of every
      // file (smallest first), then fresh mixed codes forever, shared out by file size.
      next() {
        if (n++ % 24 === 0) return meta[m++ % parts];
        let fi;
        if (plain < totalK) { let j = 0, k = plain++; while (k >= encs[order[j]].K) k -= encs[order[j++]].K; fi = order[j]; }
        else { fi = 0; for (let i = 1; i < encs.length; i++) if (sent[i] / weight(i) < sent[fi] / weight(fi)) fi = i; }
        sent[fi]++;
        const e = encs[fi], s = e.symbol(), b = head(1);
        b[4] = fi; b[5] = e.K >> 16; b[6] = (e.K >> 8) & 255; b[7] = e.K & 255;
        b[8] = s.seed >>> 24; b[9] = (s.seed >> 16) & 255; b[10] = (s.seed >> 8) & 255; b[11] = s.seed & 255;
        b[12] = s.deg >> 8; b[13] = s.deg & 255; b.set(s.data, HEAD);
        return b45enc(whiten(b));
      },
    };
  }

  // Receiver: feed it decoded QR text with take(); read the state from its fields.
  function Receiver() { this.reset(-1); }
  Receiver.prototype.reset = function (sid) {
    this.sid = sid; this.parts = []; this.meta = null; this.decs = []; this.reads = 0; this.fresh = 0;
  };
  // Returns 'meta', 'data', 'dup' or null for a code that isn't a beam frame.
  Receiver.prototype.take = function (text) {
    if (typeof text !== 'string' || text.length < 24) return null;
    const b = b45dec(text);
    if (!b || b[0] !== MAGIC || b.length < HEAD + 1) return null;
    const sid = b[1] << 8 | b[2];
    if (sid !== this.sid) this.reset(sid);
    whiten(b);
    this.reads++;
    if (b[3] === 0) {
      const p = b[4], parts = b[5], len = b[6] << 8 | b[7];
      if (!this.meta && !this.parts[p]) {
        this.parts[p] = b.subarray(8, 8 + len);
        if (this.parts.filter(Boolean).length === parts) {
          const all = new Uint8Array(this.parts.reduce((a, x) => a + x.length, 0)); let o = 0;
          for (const x of this.parts) { all.set(x, o); o += x.length; }
          try { this.meta = JSON.parse(new TextDecoder().decode(all)); } catch { this.parts = []; }
        }
      }
      return 'meta';
    }
    const fi = b[4], K = b[5] << 16 | b[6] << 8 | b[7], seed = (b[8] << 24 | b[9] << 16 | b[10] << 8 | b[11]) >>> 0, deg = b[12] << 8 | b[13];
    const dec = this.decs[fi] || (this.decs[fi] = new F.Decoder(K, b.length - HEAD));
    if (!dec.add(seed, deg, b.subarray(HEAD))) return 'dup';
    this.fresh++;
    return 'data';
  };
  // Per file: {name, size, mime, have (0..1), done}
  Receiver.prototype.files = function () {
    if (!this.meta) return [];
    return this.meta.f.map(([name, size, mime], i) => {
      const d = this.decs[i];
      return { i, name, size, mime, have: d ? d.rank / d.K : 0, done: !!d && d.done() };
    });
  };
  Receiver.prototype.bytes = function (i) {
    const d = this.decs[i], size = this.meta.f[i][1];
    return d ? d.bytes(size) : new Uint8Array(0);
  };
  Receiver.prototype.done = function () {
    return !!this.meta && this.meta.f.every((_, i) => this.decs[i] && this.decs[i].done());
  };

  root.Beam = { SIZES, Sender, Receiver, b45enc, b45dec };
})(typeof self !== 'undefined' ? self : globalThis);

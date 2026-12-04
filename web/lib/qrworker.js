// Decodes camera frames off the main thread with zxing-cpp (WebAssembly build, bundled).
importScripts('zxing-reader.js');
ZXingWASM.prepareZXingModule({
  overrides: { locateFile: (path, prefix) => path.endsWith('.wasm') ? new URL('zxing_reader.wasm', self.location).href : prefix + path },
  fireImmediately: true,
});
const opts = { formats: ['QRCode'], tryHarder: false, tryRotate: false, tryInvert: false, maxNumberOfSymbols: 1 };
let canvas = null, g = null;
onmessage = async e => {
  const bmp = e.data;
  try {
    if (!canvas || canvas.width !== bmp.width || canvas.height !== bmp.height) {
      canvas = new OffscreenCanvas(bmp.width, bmp.height); g = canvas.getContext('2d', { willReadFrequently: true });
    }
    g.drawImage(bmp, 0, 0); bmp.close();
    const r = await ZXingWASM.readBarcodes(g.getImageData(0, 0, canvas.width, canvas.height), opts);
    postMessage(r.length && r[0].isValid ? r[0].text : null);
  } catch (err) {
    postMessage(null);
  }
};

const HEADER_BYTES = 6;
const ENTRY_BYTES = 16;
const ICON_TYPE = 1;
const COLOR_PLANES = 1;
const BITS_PER_PIXEL = 32;

export type IconImage = { size: number; png: Uint8Array };

export function packIcon(images: IconImage[]): Uint8Array {
  const directory = new DataView(new ArrayBuffer(HEADER_BYTES + ENTRY_BYTES * images.length));
  directory.setUint16(2, ICON_TYPE, true);
  directory.setUint16(4, images.length, true);
  let offset = directory.byteLength;
  for (const [index, { size, png }] of images.entries()) {
    const entry = HEADER_BYTES + ENTRY_BYTES * index;
    directory.setUint8(entry, size % 256);
    directory.setUint8(entry + 1, size % 256);
    directory.setUint16(entry + 4, COLOR_PLANES, true);
    directory.setUint16(entry + 6, BITS_PER_PIXEL, true);
    directory.setUint32(entry + 8, png.byteLength, true);
    directory.setUint32(entry + 12, offset, true);
    offset += png.byteLength;
  }
  return Buffer.concat([new Uint8Array(directory.buffer), ...images.map(({ png }) => png)]);
}

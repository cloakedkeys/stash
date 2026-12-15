export interface IDimension {
  width: number;
  height: number;
}

export interface IMediaDimensions extends IDimension {
  src: string;
}

// Chrome can decode a large image at a lower resolution. Keep its original
// layout size if the aspect ratio matches (allow one pixel of rounding),
// but trust the browser for missing or differently oriented metadata.
export function mediaDimensions(
  file: IMediaDimensions,
  loaded?: IMediaDimensions
) {
  if (loaded?.src !== file.src || !loaded.width || !loaded.height) return file;
  if (!file.width || !file.height) return loaded;
  const difference = Math.abs(
    file.width * loaded.height - file.height * loaded.width
  );
  return difference <= Math.max(file.width, file.height) ? file : loaded;
}

// A centered wrapper can pan by half the scaled overflow in each direction.
export function panBounds(
  length: number,
  viewport: number,
  scale: number
): [number, number] {
  const overflow = length * scale - viewport;
  return overflow > 0 ? [-overflow / 2, overflow / 2] : [0, 0];
}

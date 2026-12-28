import { CSSProperties } from "react";

const HEX_COLOR = /^#[0-9a-f]{6}$/i;

/** The relative luminance of a color, as defined by WCAG 2.2. */
function luminance(hex: string) {
  const [r, g, b] = [1, 3, 5].map((i) => {
    const c = Number.parseInt(hex.slice(i, i + 2), 16) / 255;
    return c <= 0.04045 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4;
  });
  return 0.2126 * r + 0.7152 * g + 0.0722 * b;
}

/** Black or white, whichever can be read better on the color. */
export function textColorOn(hex: string) {
  const l = luminance(hex);
  const onWhite = 1.05 / (l + 0.05);
  const onBlack = (l + 0.05) / 0.05;
  return onBlack >= onWhite ? "#000000" : "#ffffff";
}

/**
 * What makes a tag have its color. The color is a CSS variable, so that themes
 * and custom CSS can change it.
 */
export function tagColorProps(color: string | null | undefined) {
  if (!color || !HEX_COLOR.test(color)) return {};
  return {
    "data-color": color,
    style: {
      "--tag-color": color,
      "--tag-text-color": textColorOn(color),
    } as CSSProperties,
  };
}

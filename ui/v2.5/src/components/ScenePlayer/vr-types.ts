import { StereoMode, VideoProjection } from "src/core/generated-graphql";

export enum VRType {
  LR180 = "180 LR",
  Mono180 = "180 Mono",
  LR360 = "360 LR",
  TB360 = "360 TB",
  Mono360 = "360 Mono",
  Off = "Off",
}

interface IVRDetails {
  projection?: VideoProjection | null;
  stereo_mode?: StereoMode | null;
}

const flatProjections = [VideoProjection.Flat, VideoProjection.Rectilinear];

const sideBySide = [
  StereoMode.Sbs,
  StereoMode.SbsRight,
  StereoMode.SbsSqueezedLeft,
  StereoMode.SbsSqueezedRight,
];
const topBottom = [
  StereoMode.Tb,
  StereoMode.TbRight,
  StereoMode.TbSqueezedLeft,
  StereoMode.TbSqueezedRight,
];

/**
 * The mode of the VR player that fits the details of a file. Off for a file
 * which isn't VR, and undefined if the details don't say, or if the player has
 * no such mode.
 */
export function getFileVRType(file?: IVRDetails): VRType | undefined {
  const { projection, stereo_mode: stereo } = file ?? {};
  if (projection && flatProjections.includes(projection)) return VRType.Off;
  if (projection === VideoProjection.Cubemap) return undefined;

  if (stereo && sideBySide.includes(stereo)) {
    return projection === VideoProjection.Sphere ? VRType.LR360 : VRType.LR180;
  }

  // the only 360 projections. The others are half of a sphere or a bit more
  const is360 =
    projection === VideoProjection.Sphere ||
    projection === VideoProjection.Equirectangular;

  if (stereo && topBottom.includes(stereo)) {
    return is360 || !projection ? VRType.TB360 : undefined;
  }
  if (!projection || (stereo && stereo !== StereoMode.Mono)) return undefined;

  if (is360) return VRType.Mono360;
  return stereo === StereoMode.Mono ? VRType.Mono180 : VRType.LR180;
}

/**
 * The mode to open a scene in, or undefined to leave the player as it is.
 * @param autoType the mode from the settings, for scenes whose file doesn't say
 */
export function getAutoVRType(
  file: IVRDetails | undefined,
  hasVRTag: boolean,
  autoType: string | undefined
): VRType | undefined {
  if (!autoType) return undefined;

  const fallback = Object.values(VRType).find((t) => t === autoType);
  return getFileVRType(file) ?? (hasVRTag ? fallback : undefined);
}

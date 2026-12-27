import { StereoMode, VideoProjection } from "src/core/generated-graphql";

export enum VRType {
  LR180 = "180 LR",
  Mono180 = "180 Mono",
  LR360 = "360 LR",
  TB360 = "360 TB",
  Mono360 = "360 Mono",
  FisheyeLR180 = "Fisheye 180 LR",
  FisheyeLR200 = "Fisheye 200 LR",
  FisheyeLR220 = "Fisheye 220 LR",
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

// The field of view of each lens, or the closest one that the player has
const fisheyeTypes = new Map([
  [VideoProjection.Fisheye, VRType.FisheyeLR180],
  [VideoProjection.Fisheye_190, VRType.FisheyeLR180],
  [VideoProjection.Rf52, VRType.FisheyeLR180],
  [VideoProjection.Mkx200, VRType.FisheyeLR200],
  [VideoProjection.Mkx200Raw, VRType.FisheyeLR200],
  [VideoProjection.Mkx220, VRType.FisheyeLR220],
  [VideoProjection.Vrca220, VRType.FisheyeLR220],
]);

/**
 * The mode of the VR player that fits the details of a file. Off for a file
 * which isn't VR, and undefined if the details don't say, or if the player has
 * no such mode.
 */
export function getFileVRType(file?: IVRDetails): VRType | undefined {
  const { projection, stereo_mode: stereo } = file ?? {};
  // 3D films have a stereo mode as well, so that isn't enough
  if (!projection || projection === VideoProjection.Cubemap) return undefined;
  if (flatProjections.includes(projection)) return VRType.Off;

  const isSideBySide = !!stereo && sideBySide.includes(stereo);
  const fisheye = fisheyeTypes.get(projection);
  // these lenses film side by side
  if (fisheye) return !stereo || isSideBySide ? fisheye : undefined;

  if (isSideBySide) {
    return projection === VideoProjection.Sphere ? VRType.LR360 : VRType.LR180;
  }

  // the only 360 projections. The others are half of a sphere
  const is360 =
    projection === VideoProjection.Sphere ||
    projection === VideoProjection.Equirectangular;

  if (stereo && topBottom.includes(stereo)) {
    return is360 ? VRType.TB360 : undefined;
  }
  if (stereo && stereo !== StereoMode.Mono) return undefined;

  if (is360) return VRType.Mono360;
  return stereo === StereoMode.Mono ? VRType.Mono180 : VRType.LR180;
}

/** For a scene that is VR because of its tag, and whose file only has this. */
function getStereoVRType(stereo?: StereoMode | null): VRType | undefined {
  if (stereo && sideBySide.includes(stereo)) return VRType.LR180;
  if (stereo && topBottom.includes(stereo)) return VRType.TB360;
  return undefined;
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
  const fileType = getFileVRType(file);
  if (fileType || !hasVRTag) return fileType;

  const stereoType = file?.projection
    ? undefined
    : getStereoVRType(file?.stereo_mode);
  return stereoType ?? fallback;
}

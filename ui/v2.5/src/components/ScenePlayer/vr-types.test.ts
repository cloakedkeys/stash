import { describe, expect, it } from "vitest";
import { StereoMode, VideoProjection } from "src/core/generated-graphql";
import { getAutoVRType, getFileVRType, VRType } from "./vr-types";

const file = (
  projection: VideoProjection | null,
  stereo_mode: StereoMode | null
) => ({ projection, stereo_mode });

describe("getFileVRType", () => {
  it.each([
    [VideoProjection.Dome, StereoMode.Sbs, VRType.LR180],
    [VideoProjection.Fisheye, StereoMode.Sbs, VRType.FisheyeLR180],
    [VideoProjection.Fisheye_190, StereoMode.Sbs, VRType.FisheyeLR180],
    [VideoProjection.Rf52, null, VRType.FisheyeLR180],
    [VideoProjection.Mkx200, null, VRType.FisheyeLR200],
    [VideoProjection.Mkx200Raw, StereoMode.Sbs, VRType.FisheyeLR200],
    [VideoProjection.Mkx220, StereoMode.Sbs, VRType.FisheyeLR220],
    [VideoProjection.Vrca220, StereoMode.Sbs, VRType.FisheyeLR220],
    [VideoProjection.Dome, StereoMode.Mono, VRType.Mono180],
    [VideoProjection.Sphere, StereoMode.Sbs, VRType.LR360],
    [VideoProjection.Sphere, StereoMode.TbSqueezedLeft, VRType.TB360],
    [VideoProjection.Sphere, null, VRType.Mono360],
    [VideoProjection.Equirectangular, StereoMode.SbsRight, VRType.LR180],
    [VideoProjection.Equirectangular, StereoMode.Tb, VRType.TB360],
    [VideoProjection.Flat, null, VRType.Off],
  ])("%s with %s is %s", (projection, stereo, want) => {
    expect(getFileVRType(file(projection, stereo))).toBe(want);
  });

  it("doesn't guess", () => {
    expect(getFileVRType(undefined)).toBeUndefined();
    expect(getFileVRType(file(null, null))).toBeUndefined();
    expect(getFileVRType(file(null, StereoMode.Mono))).toBeUndefined();
    expect(getFileVRType(file(VideoProjection.Cubemap, null))).toBeUndefined();
    // a 3D film
    expect(getFileVRType(file(null, StereoMode.Sbs))).toBeUndefined();
    // the player has no such mode
    expect(
      getFileVRType(file(VideoProjection.Fisheye, StereoMode.Tb))
    ).toBeUndefined();
    expect(
      getFileVRType(file(VideoProjection.Dome, StereoMode.Tb))
    ).toBeUndefined();
  });
});

describe("getAutoVRType", () => {
  const dome = file(VideoProjection.Dome, StereoMode.Sbs);

  it("does nothing unless it's turned on", () => {
    expect(getAutoVRType(dome, true, undefined)).toBeUndefined();
    expect(getAutoVRType(dome, true, "")).toBeUndefined();
  });

  it("uses the file first, then the setting for scenes with a tag", () => {
    expect(getAutoVRType(dome, true, "360 Mono")).toBe(VRType.LR180);
    expect(getAutoVRType(undefined, true, "360 Mono")).toBe(VRType.Mono360);
    expect(getAutoVRType(undefined, false, "360 Mono")).toBeUndefined();
  });

  it("uses the stereo mode only with a tag", () => {
    const sbs = file(null, StereoMode.Sbs);
    expect(getAutoVRType(sbs, true, "360 Mono")).toBe(VRType.LR180);
    expect(getAutoVRType(file(null, StereoMode.Tb), true, "180 LR")).toBe(
      VRType.TB360
    );
    expect(getAutoVRType(sbs, false, "360 Mono")).toBeUndefined();
  });

  it("doesn't open a flat file in VR, even with a tag", () => {
    const flat = file(VideoProjection.Flat, null);
    expect(getAutoVRType(flat, true, "360 Mono")).toBe(VRType.Off);
  });
});

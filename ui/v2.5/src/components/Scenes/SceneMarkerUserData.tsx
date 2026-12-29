import React from "react";
import * as GQL from "src/core/generated-graphql";
import { RatingSystem } from "src/components/Shared/Rating/RatingSystem";
import { OCounterButton } from "src/components/Scenes/SceneDetails/OCounterButton";
import {
  useSceneMarkerDecrementO,
  useSceneMarkerIncrementO,
  useSceneMarkerResetO,
  useSceneMarkerUserDataUpdate,
} from "src/core/StashService";
import { useToast } from "src/hooks/Toast";

interface ISceneMarkerUserDataProps {
  marker: Pick<GQL.SceneMarkerDataFragment, "id" | "rating100" | "o_counter">;
}

// SceneMarkerUserData shows the current user's rating and O-count of a marker,
// for them to change. Viewers may use it: these are their own.
export const SceneMarkerUserData: React.FC<ISceneMarkerUserDataProps> = ({
  marker,
}) => {
  const Toast = useToast();
  const [updateUserData] = useSceneMarkerUserDataUpdate();
  const [incrementO] = useSceneMarkerIncrementO(marker.id);
  const [decrementO] = useSceneMarkerDecrementO(marker.id);
  const [resetO] = useSceneMarkerResetO(marker.id);

  async function run(fn: () => Promise<unknown>) {
    try {
      await fn();
    } catch (e) {
      Toast.error(e);
    }
  }

  return (
    <span className="scene-marker-user-data">
      <RatingSystem
        value={marker.rating100}
        onSetRating={(rating100) =>
          run(() =>
            updateUserData({
              variables: { input: { id: marker.id, rating100 } },
            })
          )
        }
        clickToRate
        withoutContext
      />
      <OCounterButton
        value={marker.o_counter}
        onIncrement={() => run(() => incrementO())}
        onDecrement={() => run(() => decrementO())}
        onReset={() => run(() => resetO())}
      />
    </span>
  );
};

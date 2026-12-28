import React from "react";
import { Route, Switch } from "react-router-dom";
import { ModifyRoute } from "src/components/Shared/ModifyRoute";
import { Helmet } from "react-helmet";
import { useTitleProps } from "src/hooks/title";
import { lazyComponent } from "src/utils/lazyComponent";
import { View } from "../List/views";
import { SortDirectionEnum } from "src/core/generated-graphql";
import { playedScenesFilterHook } from "./playedScenes";

const SceneList = lazyComponent(() => import("./SceneList"));
const SceneMarkerList = lazyComponent(() => import("./SceneMarkerList"));
const Scene = lazyComponent(() => import("./SceneDetails/Scene"));
const SceneCreate = lazyComponent(() => import("./SceneDetails/SceneCreate"));

const Scenes: React.FC = () => {
  return <SceneList view={View.Scenes} />;
};

// The scenes that were played, the latest first.
const SceneHistory: React.FC = () => {
  const titleProps = useTitleProps({ id: "watch_history" });
  return (
    <>
      <Helmet {...titleProps} />
      <SceneList
        view={View.SceneHistory}
        filterHook={playedScenesFilterHook}
        defaultSort="last_played_at"
        defaultSortDir={SortDirectionEnum.Desc}
      />
    </>
  );
};

const SceneMarkers: React.FC = () => {
  const titleProps = useTitleProps({ id: "markers" });
  return (
    <>
      <Helmet {...titleProps} />
      <SceneMarkerList view={View.SceneMarkers} />
    </>
  );
};

const SceneRoutes: React.FC = () => {
  const titleProps = useTitleProps({ id: "scenes" });
  return (
    <>
      <Helmet {...titleProps} />
      <Switch>
        <Route exact path="/scenes" component={Scenes} />
        <Route exact path="/scenes/markers" component={SceneMarkers} />
        <Route exact path="/scenes/history" component={SceneHistory} />
        <ModifyRoute exact path="/scenes/new" component={SceneCreate} />
        <Route path="/scenes/:id" component={Scene} />
      </Switch>
    </>
  );
};

export default SceneRoutes;

import React, {
  useEffect,
  useRef,
  useState,
  useCallback,
  useMemo,
} from "react";
import { defineMessages, FormattedMessage, useIntl } from "react-intl";
import { Nav, Navbar, Button } from "react-bootstrap";
import { LinkContainer } from "react-router-bootstrap";
import { Link, NavLink, useLocation, useHistory } from "react-router-dom";
import Mousetrap from "mousetrap";

import SessionUtils from "src/utils/session";
import { useCanModify, useLibraryLimited } from "src/hooks/CurrentUser";
import { Icon } from "src/components/Shared/Icon";
import { useConfigurationContext } from "src/hooks/Config";
import * as GQL from "src/core/generated-graphql";
import { ManualStateContext } from "./Help/context";
import { SettingsButton } from "./SettingsButton";
import {
  buildMainNavbarMenuItems,
  isMenuItemActive,
  splitHref,
  type INavbarMenuItem,
} from "./MainNavbar/menuItems";
import {
  faBars,
  faBook,
  faChartColumn,
  faFilm,
  faFolderTree,
  faHeart,
  faHome,
  faImage,
  faImages,
  faMapMarkerAlt,
  faMicrophone,
  faPlayCircle,
  faQuestionCircle,
  faSignOutAlt,
  faTag,
  faTimes,
  faUser,
  faVideo,
  faClockRotateLeft,
} from "@fortawesome/free-solid-svg-icons";
import { baseURL } from "src/core/createClient";
import { PatchComponent } from "src/patch";

const messages = defineMessages({
  voiceActors: { id: "voice_actors", defaultMessage: "Voice actors" },
  scenes: {
    id: "scenes",
    defaultMessage: "Scenes",
  },
  audios: {
    id: "audios",
    defaultMessage: "Audio",
  },
  images: {
    id: "images",
    defaultMessage: "Images",
  },
  groups: {
    id: "groups",
    defaultMessage: "Groups",
  },
  markers: {
    id: "markers",
    defaultMessage: "Markers",
  },
  history: {
    id: "watch_history",
    defaultMessage: "Watch history",
  },
  performers: {
    id: "performers",
    defaultMessage: "Performers",
  },
  studios: {
    id: "studios",
    defaultMessage: "Studios",
  },
  tags: {
    id: "tags",
    defaultMessage: "Tags",
  },
  galleries: {
    id: "galleries",
    defaultMessage: "Galleries",
  },
  stories: {
    id: "stories",
    defaultMessage: "Stories",
  },
  folders: {
    id: "folders",
    defaultMessage: "Folders",
  },
  sceneTagger: {
    id: "sceneTagger",
    defaultMessage: "Scene Tagger",
  },
  donate: {
    id: "donate",
    defaultMessage: "Donate",
  },
  statistics: {
    id: "statistics",
    defaultMessage: "Statistics",
  },
});

const allMenuItems: INavbarMenuItem[] = [
  {
    name: "scenes",
    message: messages.scenes,
    href: "/scenes",
    icon: faPlayCircle,
    hotkey: "g s",
    userCreatable: true,
  },
  {
    name: "audios",
    message: messages.audios,
    href: "/audios",
    icon: faMicrophone,
    hotkey: "g a",
  },
  {
    name: "images",
    message: messages.images,
    href: "/images",
    icon: faImage,
    hotkey: "g i",
  },
  {
    name: "groups",
    message: messages.groups,
    href: "/groups",
    icon: faFilm,
    hotkey: "g v",
    userCreatable: true,
  },
  {
    name: "markers",
    message: messages.markers,
    href: "/scenes/markers",
    icon: faMapMarkerAlt,
    hotkey: "g k",
  },
  {
    name: "history",
    message: messages.history,
    href: "/scenes/history",
    icon: faClockRotateLeft,
  },
  {
    name: "galleries",
    message: messages.galleries,
    href: "/galleries",
    icon: faImages,
    hotkey: "g l",
    userCreatable: true,
  },
  {
    name: "stories",
    message: messages.stories,
    href: "/stories",
    icon: faBook,
  },
  {
    name: "folders",
    message: messages.folders,
    href: "/folders",
    icon: faFolderTree,
    hotkey: "g f",
  },
  {
    name: "performers",
    message: messages.performers,
    href: "/performers",
    icon: faUser,
    hotkey: "g p",
    userCreatable: true,
  },
  {
    name: "voice-actors",
    message: messages.voiceActors,
    href: "/voice-actors",
    icon: faUser,
    userCreatable: true,
  },
  {
    name: "studios",
    message: messages.studios,
    href: "/studios",
    icon: faVideo,
    hotkey: "g u",
    userCreatable: true,
  },
  {
    name: "tags",
    message: messages.tags,
    href: "/tags",
    icon: faTag,
    hotkey: "g t",
    userCreatable: true,
  },
];

const newPathsList = allMenuItems
  .filter((item) => item.userCreatable)
  .map((item) => item.href);

const MainNavbarMenuItems = PatchComponent(
  "MainNavBar.MenuItems",
  (props: React.PropsWithChildren<unknown>) => {
    return <Nav>{props.children}</Nav>;
  }
);

const MainNavbarUtilityItems = PatchComponent(
  "MainNavBar.UtilityItems",
  (props: React.PropsWithChildren<unknown>) => {
    return <>{props.children}</>;
  }
);

export const MainNavbar: React.FC = () => {
  const history = useHistory();
  const location = useLocation();
  const { configuration } = useConfigurationContext();
  const { openManual } = React.useContext(ManualStateContext);
  const { savedFilterMenuItems } = configuration.ui;
  const { data: savedFilterData } = GQL.useFindSavedFiltersQuery({
    variables: { mode: GQL.FilterMode.Galleries },
    skip: !savedFilterMenuItems?.length,
  });

  const [expanded, setExpanded] = useState(false);

  // Show all menu items by default, unless config says otherwise
  const libraryLimited = useLibraryLimited();
  const menuItems = useMemo(() => {
    return buildMainNavbarMenuItems(
      libraryLimited
        ? allMenuItems.filter((item) => item.name !== "folders")
        : allMenuItems,
      configuration?.interface.menuItems,
      savedFilterMenuItems,
      savedFilterData?.findSavedFilters ?? [],
      configuration
    );
  }, [
    configuration,
    libraryLimited,
    savedFilterData?.findSavedFilters,
    savedFilterMenuItems,
  ]);

  // react-bootstrap typing bug
  const navbarRef = useRef<HTMLElement | null>(null);
  const intl = useIntl();

  const maybeCollapse = useCallback((event: Event) => {
    if (
      navbarRef.current &&
      event.target instanceof Node &&
      !navbarRef.current.contains(event.target)
    ) {
      setExpanded(false);
    }
  }, []);

  useEffect(() => {
    if (expanded) {
      document.addEventListener("click", maybeCollapse);
      document.addEventListener("touchstart", maybeCollapse);
    }
    return () => {
      document.removeEventListener("click", maybeCollapse);
      document.removeEventListener("touchstart", maybeCollapse);
    };
  }, [expanded, maybeCollapse]);

  const goto = useCallback(
    (page: string) => {
      history.push(page);
      if (document.activeElement instanceof HTMLElement) {
        document.activeElement.blur();
      }
    },
    [history]
  );

  const canModify = useCanModify();
  const pathname = location.pathname.replace(/\/$/, "");
  let newPath =
    canModify && newPathsList.includes(pathname) ? `${pathname}/new` : null;
  if (newPath !== null) {
    const queryParam = new URLSearchParams(location.search).get("q");
    if (queryParam) {
      newPath += "?q=" + encodeURIComponent(queryParam);
    }
  }

  // set up hotkeys
  useEffect(() => {
    Mousetrap.bind("?", () => openManual());
    Mousetrap.bind("g z", () => goto("/settings"));

    menuItems.forEach((item) => {
      if (item.hotkey) {
        Mousetrap.bind(item.hotkey, () => goto(item.href));
      }
    });

    if (newPath) {
      Mousetrap.bind("n", () => history.push(String(newPath)));
    }

    return () => {
      Mousetrap.unbind("?");
      Mousetrap.unbind("g z");
      menuItems.forEach((item) => {
        if (item.hotkey) {
          Mousetrap.unbind(item.hotkey);
        }
      });

      if (newPath) {
        Mousetrap.unbind("n");
      }
    };
  });

  function maybeRenderLogout() {
    if (SessionUtils.isLoggedIn()) {
      return (
        <form
          className="nav-utility logout-form"
          method="post"
          action={`${baseURL}logout`}
        >
          <Button
            type="submit"
            className="minimal logout-button d-flex align-items-center"
            title={intl.formatMessage({ id: "actions.logout" })}
          >
            <Icon icon={faSignOutAlt} />
          </Button>
        </form>
      );
    }
  }

  const handleDismiss = useCallback(() => setExpanded(false), []);

  function renderUtilityButtons() {
    return (
      <>
        <Nav.Link
          className="nav-utility"
          href="https://opencollective.com/stashapp"
          target="_blank"
          onClick={handleDismiss}
        >
          <Button
            className="minimal donate"
            title={intl.formatMessage({ id: "donate" })}
          >
            <Icon icon={faHeart} />
            <span className="d-none d-sm-inline">
              {intl.formatMessage(messages.donate)}
            </span>
          </Button>
        </Nav.Link>
        <NavLink
          className="nav-utility"
          exact
          to="/stats"
          onClick={handleDismiss}
        >
          <Button
            className="minimal d-flex align-items-center h-100"
            title={intl.formatMessage({ id: "statistics" })}
          >
            <Icon icon={faChartColumn} />
          </Button>
        </NavLink>
        <NavLink
          className="nav-utility"
          exact
          to="/settings"
          onClick={handleDismiss}
        >
          <SettingsButton />
        </NavLink>
        <Button
          className="nav-utility minimal"
          onClick={() => openManual()}
          title={intl.formatMessage({ id: "help" })}
        >
          <Icon icon={faQuestionCircle} />
        </Button>
        {maybeRenderLogout()}
      </>
    );
  }

  return (
    <Navbar
      collapseOnSelect
      fixed="top"
      variant="dark"
      bg="dark"
      className="top-nav"
      expand="xl"
      expanded={expanded}
      onToggle={setExpanded}
      ref={navbarRef}
    >
      <Navbar.Collapse className="bg-dark order-sm-1">
        <MainNavbarMenuItems>
          {menuItems.map((item) => (
            <Nav.Link
              eventKey={item.href}
              as="div"
              key={item.name}
              className="col-4 col-sm-3 col-md-2 col-lg-auto"
            >
              <LinkContainer
                activeClassName="active"
                to={splitHref(item.href)}
                isActive={(_match, loc) =>
                  isMenuItemActive(item, menuItems, loc.pathname, loc.search)
                }
              >
                <Button
                  className="minimal p-4 p-xl-2 d-flex d-xl-inline-block flex-column justify-content-between align-items-center"
                  onFocus={(event) =>
                    event.currentTarget.scrollIntoView({
                      block: "nearest",
                      inline: "nearest",
                    })
                  }
                >
                  <Icon
                    icon={item.icon}
                    className="nav-menu-icon mb-2 mb-xl-0"
                  />
                  <span>
                    {item.message
                      ? intl.formatMessage(item.message)
                      : item.label}
                  </span>
                </Button>
              </LinkContainer>
            </Nav.Link>
          ))}
        </MainNavbarMenuItems>
        <Nav>
          <MainNavbarUtilityItems>
            {renderUtilityButtons()}
          </MainNavbarUtilityItems>
        </Nav>
      </Navbar.Collapse>

      <Navbar.Brand as="div" onClick={handleDismiss}>
        <Link to="/">
          <Button className="minimal brand-link d-inline-flex align-items-center">
            <Icon icon={faHome} className="mr-2" />
            Stash
          </Button>
        </Link>
      </Navbar.Brand>

      <Nav className="navbar-buttons flex-row ml-auto order-xl-2">
        {!!newPath && (
          <div className="mr-2">
            <Link to={newPath}>
              <Button variant="primary" data-action="new">
                <FormattedMessage id="new" defaultMessage="New" />
              </Button>
            </Link>
          </div>
        )}
        <MainNavbarUtilityItems>
          {renderUtilityButtons()}
        </MainNavbarUtilityItems>
        <Navbar.Toggle className="nav-menu-toggle ml-sm-2">
          <Icon icon={expanded ? faTimes : faBars} />
        </Navbar.Toggle>
      </Nav>
    </Navbar>
  );
};

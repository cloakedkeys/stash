// biome-ignore-all lint/complexity/noBannedTypes: intentionally using Function type
import React from "react";
import { getCallingPlugin, reportPluginError } from "./pluginErrors";

export const components: Record<string, Function> = {};

interface IPatch {
  fn: Function;
  // the ID of the plugin that registered it
  plugin?: string;
}

const beforeFns: Record<string, IPatch[]> = {};
const insteadFns: Record<string, IPatch[]> = {};
const afterFns: Record<string, IPatch[]> = {};

function addPatch(
  patches: Record<string, IPatch[]>,
  component: string,
  fn: Function
) {
  if (!patches[component]) {
    patches[component] = [];
  }
  patches[component].push({ fn, plugin: getCallingPlugin() });
}

// patch functions
// registers a patch to a function. Before functions are expected to return the
// new arguments to be passed to the function.
export function before(component: string, fn: Function) {
  addPatch(beforeFns, component, fn);
}

// registers a patch to a function. Instead functions receive the original arguments,
// plus the next function to call. In order for all instead functions to be called,
// it is expected that the provided next() function will be called.
export function instead(component: string, fn: Function) {
  addPatch(insteadFns, component, fn);
}

export function after(component: string, fn: Function) {
  addPatch(afterFns, component, fn);
}

export function RegisterComponent<T extends Function>(
  component: string,
  fn: T
) {
  // register with the plugin api
  if (components[component]) {
    // only throw an error in production, in development we allow
    // multiple registrations to allow for hot reloading of components
    if (!import.meta.env.DEV) {
      throw new Error(
        "Component " + component + " has already been registered"
      );
    }
  }

  components[component] = fn;

  return fn;
}

// Errors of Stash's own functions, which mustn't be blamed on a plugin that
// calls them.
const ownErrors = new WeakSet<object>();

// biome-ignore-start lint/suspicious/noExplicitAny: intentional
function markOwnErrors(targetFn: Function) {
  return new Proxy(targetFn, {
    apply(target, ctx, args) {
      try {
        return target.apply(ctx, args);
      } catch (e) {
        if (typeof e === "object" && e !== null) ownErrors.add(e);
        throw e;
      }
    },
  });
}

// Runs a patch. If it fails, the plugin is reported and fallback runs instead.
function runPatch<T>(
  target: string,
  { plugin }: IPatch,
  run: () => T,
  fallback: () => T
): T {
  try {
    return run();
  } catch (error) {
    const isOwnError =
      typeof error === "object" && error !== null && ownErrors.has(error);
    // React throws a promise while it waits for something
    const isWaiting = typeof (error as any)?.then === "function";
    if (isOwnError || isWaiting) throw error;

    reportPluginError({ plugin, target, error });
    return fallback();
  }
}

// Returns a function for each patch, which passes the one after it to the
// patch. The last one is the original function.
// Plugins use the next function of a component as a component, too. After an
// error, React calls components without anything, to find out where they come
// from. Patches would fail then, and be blamed for it.
function makeChain(
  name: string,
  patches: IPatch[],
  original: Function,
  isComponent: boolean
) {
  const chain = [original];
  for (const patch of [...patches].reverse()) {
    const next = chain[0];
    chain.unshift(
      new Proxy(patch.fn, {
        apply: (target, ctx, args) =>
          isComponent && !args.length
            ? original.apply(ctx, args)
            : runPatch(
                name,
                patch,
                () => target.apply(ctx, args.concat(next)),
                // skip only this one
                () => next.apply(ctx, args)
              ),
      })
    );
  }
  return chain;
}

function runBefore(name: string, patch: IPatch, thisArg: any, args: any[]) {
  return runPatch(
    name,
    patch,
    () => {
      const ret = patch.fn.apply(thisArg, args);
      if (ret === null || typeof ret !== "object" || !("length" in ret)) {
        throw new Error("a before function must return the arguments");
      }
      return Array.from(ret as ArrayLike<any>);
    },
    () => args
  );
}
// biome-ignore-end lint/suspicious/noExplicitAny: intentional

// Patches a function to implement the before/instead/after functionality. A
// patch that fails is skipped, so a broken plugin doesn't break the page.
export function PatchFunction<T extends Function>(name: string, fn: T) {
  return patchFunction(name, fn, false);
}

function patchFunction<T extends Function>(
  name: string,
  fn: T,
  isComponent: boolean
) {
  // These are only made again if there are more patches. Plugins use them as
  // components, and React would start over with a new component each time.
  const original = markOwnErrors(fn);
  let chain = [original];

  return new Proxy(fn, {
    apply(_target, ctx, args) {
      if (isComponent && !args.length) return fn.apply(ctx, args);

      const insteads = insteadFns[name] || [];
      if (chain.length !== insteads.length + 1) {
        chain = makeChain(name, insteads, original, isComponent);
      }

      for (const patch of beforeFns[name] || []) {
        args = runBefore(name, patch, ctx, args);
      }

      let result = chain[0].apply(ctx, args);

      for (const patch of afterFns[name] || []) {
        const current = result;
        result = runPatch(
          name,
          patch,
          () => patch.fn.apply(ctx, args.concat(current)),
          () => current
        );
      }
      return result;
    },
  });
}

interface IPatchBoundaryProps {
  name: string;
  original: React.ReactElement;
}

// Plugins can return elements that fail later, when React renders them. Then
// this shows the component without any patches.
class PatchBoundary extends React.Component<
  React.PropsWithChildren<IPatchBoundaryProps>,
  { failed: boolean }
> {
  state = { failed: false };

  static getDerivedStateFromError() {
    return { failed: true };
  }

  componentDidCatch(error: unknown) {
    const { name } = this.props;
    const plugins = [beforeFns, insteadFns, afterFns]
      .flatMap((patches) => patches[name] ?? [])
      .map((p) => p.plugin);
    // it can't be told which of them it was
    const names = [...new Set(plugins)].map((p) => p ?? "?");
    reportPluginError({ plugin: names.join(" / "), target: name, error });
  }

  render() {
    return this.state.failed ? this.props.original : this.props.children;
  }
}

// patches a component and registers it in the pluginapi components object
export function PatchComponent<T>(
  component: string,
  fn: React.FC<T>
): React.FC<T> {
  // This is a component of its own inside the boundary. When a patch is skipped,
  // other hooks run than before, which is an error of React in this component.
  const Patched = patchFunction(
    component,
    fn as Function,
    true
  ) as unknown as React.FC<T>;
  const Original = fn;

  const ret = new Proxy(fn as Function, {
    apply(_target, _ctx, args) {
      const result = <Patched {...args[0]} />;
      if (
        !beforeFns[component] &&
        !insteadFns[component] &&
        !afterFns[component]
      )
        return result;

      return (
        <PatchBoundary name={component} original={<Original {...args[0]} />}>
          {result}
        </PatchBoundary>
      );
    },
  });

  // register with the plugin api
  RegisterComponent(component, ret);
  return ret as React.FC<T>;
}

// patches a component and registers it in the pluginapi components object
export function PatchContainerComponent<T = unknown>(
  component: string
): React.FC<React.PropsWithChildren<T>> {
  const fn: React.FC<React.PropsWithChildren<T>> = (
    props: React.PropsWithChildren<T>
  ) => {
    return <>{props.children}</>;
  };

  return PatchComponent(component, fn);
}

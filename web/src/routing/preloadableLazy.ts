import { lazy, type ComponentType, type LazyExoticComponent } from 'react';

type PageModule = { default: ComponentType };

export interface PreloadableLazy {
  Component: LazyExoticComponent<ComponentType>;
  preload: () => Promise<void>;
}

/** A lazy component that renders without suspending if `preload` resolved before its first render. */
export function preloadableLazy(load: () => Promise<PageModule>): PreloadableLazy {
  let loaded: PageModule | undefined;

  async function preload(): Promise<void> {
    loaded = await load();
  }

  const Component = lazy(() => {
    if (!loaded) {
      return load();
    }
    // React.lazy suspends on any real promise, even a resolved one. It reads a
    // thenable that settles synchronously in the same render pass.
    const module = loaded;
    return { then: (resolve: (value: PageModule) => void) => resolve(module) } as Promise<PageModule>;
  });

  return { Component, preload };
}

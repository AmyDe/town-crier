import { Suspense } from 'react';
import { createRoot } from 'react-dom/client';
import { flushSync } from 'react-dom';
import { afterEach, describe, it, expect } from 'vitest';
import { preloadableLazy } from '../preloadableLazy';

const containers: HTMLElement[] = [];

function firstPaintOf(Component: React.ComponentType): string {
  const container = document.createElement('div');
  containers.push(container);
  const root = createRoot(container);
  flushSync(() => {
    root.render(
      <Suspense fallback="loading">
        <Component />
      </Suspense>,
    );
  });
  return container.textContent ?? '';
}

function Page() {
  return <p>the page</p>;
}

describe('preloadableLazy', () => {
  afterEach(() => {
    containers.length = 0;
  });

  it('suspends on first render when it was not preloaded', () => {
    const { Component } = preloadableLazy(async () => ({ default: Page }));

    expect(firstPaintOf(Component)).toBe('loading');
  });

  it('renders in the first pass once preloaded, without loading again', async () => {
    let loads = 0;
    const { Component, preload } = preloadableLazy(async () => {
      loads += 1;
      return { default: Page };
    });

    await preload();

    expect(firstPaintOf(Component)).toBe('the page');
    expect(loads).toBe(1);
  });

  it('loads again after a failed preload', async () => {
    let loads = 0;
    const { preload } = preloadableLazy(async () => {
      loads += 1;
      if (loads === 1) {
        throw new Error('chunk failed');
      }
      return { default: Page };
    });

    await expect(preload()).rejects.toThrow('chunk failed');
    await preload();

    expect(loads).toBe(2);
  });
});

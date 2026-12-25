import { describe, it, expect } from 'vitest';
import { renderWhenReady } from '../renderWhenReady';

class SpyBootstrap {
  events: string[] = [];
  preloadError: Error | null = null;
  finishPreload: () => void = () => {};

  preload = (): Promise<void> => {
    this.events.push('preload');
    return new Promise((resolve, reject) => {
      this.finishPreload = () => {
        this.events.push('preload settled');
        if (this.preloadError) {
          reject(this.preloadError);
        } else {
          resolve();
        }
      };
    });
  };

  render = (): void => {
    this.events.push('render');
  };
}

describe('renderWhenReady', () => {
  it.each(['/developers/webhooks', '/developers/webhooks/', '/account-deletion'])(
    'waits for the page chunk before the first render at %s',
    async (pathname) => {
      const spy = new SpyBootstrap();

      const done = renderWhenReady(pathname, spy.render, spy.preload);
      await Promise.resolve();
      expect(spy.events).toEqual(['preload']);

      spy.finishPreload();
      await done;
      expect(spy.events).toEqual(['preload', 'preload settled', 'render']);
    },
  );

  it.each(['/', '/search', '/developers', '/developers/webhooks/other'])(
    'renders without the docs chunk at %s',
    async (pathname) => {
      const spy = new SpyBootstrap();

      await renderWhenReady(pathname, spy.render, spy.preload);

      expect(spy.events).toEqual(['render']);
    },
  );

  it('still renders when the docs chunk fails to load', async () => {
    const spy = new SpyBootstrap();
    spy.preloadError = new Error('chunk failed');

    const done = renderWhenReady('/developers/webhooks', spy.render, spy.preload);
    spy.finishPreload();
    await done;

    expect(spy.events).toEqual(['preload', 'preload settled', 'render']);
  });
});

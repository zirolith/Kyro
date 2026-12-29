import { createSessionClient } from '../../shared/api/sessionClient';
import { createFetchTransport, type FetchTransportOptions } from '../../shared/api/transport';
import { createBootstrapLock, type BrowserLockOptions } from './browserLock';
import { createSessionCoordinator } from './coordinator';
import type { SessionCoordinator } from './types';

export interface BrowserSessionCoordinatorOptions {
  lock?: BrowserLockOptions;
  fetch?: FetchTransportOptions;
}

export function createBrowserSessionCoordinator(
  options: BrowserSessionCoordinatorOptions = {},
): SessionCoordinator {
  const transport = createFetchTransport(options.fetch);
  const client = createSessionClient(transport);
  const lock = createBootstrapLock(options.lock);
  return createSessionCoordinator({
    lock,
    bootstrap: (signal) => client.bootstrap({ signal }),
  });
}

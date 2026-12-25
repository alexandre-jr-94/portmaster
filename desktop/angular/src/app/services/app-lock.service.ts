import { HttpClient, HttpErrorResponse } from '@angular/common/http';
import { Injectable, NgZone, inject } from '@angular/core';
import { PORTMASTER_HTTP_API_ENDPOINT, PortapiService, Record } from '@safing/portmaster-api';
import { BehaviorSubject, EMPTY, Observable, fromEvent, merge } from 'rxjs';
import { catchError, distinctUntilChanged, exhaustMap, map, retry, switchMap, tap, throttleTime } from 'rxjs/operators';

/** The current status of the app lock, as reported by the Portmaster. */
export interface AppLockStatus extends Record {
  /** Whether a password is set. */
  Enabled: boolean;

  /** Whether the Portmaster currently denies any changes. */
  Locked: boolean;
}

export type AppLockError = 'wrong-password' | 'too-many-attempts' | 'invalid-password' | 'unavailable' | 'unknown';

/** Minimum time between reporting user activity to the Portmaster. */
const KEEP_ALIVE_INTERVAL = 30 * 1000;

/** Time to wait before requesting the status again after the connection was lost. */
const STATUS_RETRY_DELAY = 1000;

/**
 * AppLockService protects the Portmaster from unintended changes with a password.
 *
 * The lock is enforced by the Portmaster core service, which denies any changes
 * while locked. The user interface only reflects this.
 */
@Injectable({ providedIn: 'root' })
export class AppLockService {
  private readonly http = inject(HttpClient);
  private readonly portapi = inject(PortapiService);
  private readonly ngZone = inject(NgZone);
  private readonly httpEndpoint = inject(PORTMASTER_HTTP_API_ENDPOINT);

  private readonly status = new BehaviorSubject<AppLockStatus | null>(null);

  /** Emits the current status. It is null until it is known. */
  readonly status$ = this.status.asObservable();

  /** Emits whether the Portmaster is known to be locked. */
  readonly locked$ = this.status$.pipe(
    map(status => status?.Locked === true),
    distinctUntilChanged(),
  );

  /** Whether the Portmaster is known to be locked. */
  get locked(): boolean { return this.status.value?.Locked === true; }

  constructor() {
    this.portapi.request<'qsub', AppLockStatus>('qsub', { query: 'runtime:applock/status' })
      .pipe(
        tap({
          next: reply => this.status.next(reply.data),
          error: err => {
            // Errors that are sent by the Portmaster are strings, everything else is
            // a connection issue. In this case, it does not support the app lock.
            if (typeof err === 'string' && this.status.value === null) {
              this.status.next({ Enabled: false, Locked: false });
            }
          },
        }),
        retry({ delay: STATUS_RETRY_DELAY }),
      )
      .subscribe();

    // Keep the Portmaster unlocked for as long as the user interface is used.
    this.status$
      .pipe(
        map(status => !!status && status.Enabled && !status.Locked),
        distinctUntilChanged(),
        switchMap(unlocked => unlocked ? this.userActivity() : EMPTY),
        exhaustMap(() => this.post('keep-alive').pipe(catchError(() => EMPTY))),
      )
      .subscribe();
  }

  /** Unlocks the Portmaster, until it is locked again or not used for a while. */
  unlock(password: string): Observable<void> {
    return this.post('unlock', { password });
  }

  /** Locks the Portmaster. */
  lock(): Observable<void> {
    return this.post('lock');
  }

  /** Locks the Portmaster, if a password is set. */
  lockIfEnabled() {
    if (this.status.value?.Enabled) {
      this.lock().subscribe({
        error: err => console.error('failed to lock', err),
      });
    }
  }

  /** Sets a new password. The current one is required, if there is any. */
  setPassword(newPassword: string, current = ''): Observable<void> {
    return this.post('password/set', { current, new: newPassword });
  }

  /** Removes the password and with it the protection. */
  removePassword(current: string): Observable<void> {
    return this.post('password/remove', { current });
  }

  /** Returns the reason why one of the above failed. */
  static getError(err: unknown): AppLockError {
    if (!(err instanceof HttpErrorResponse)) {
      return 'unknown';
    }

    switch (err.status) {
      case 0:
        return 'unavailable';
      case 400:
        return 'invalid-password';
      case 403:
        return 'wrong-password';
      case 429:
        return 'too-many-attempts';
      default:
        return 'unknown';
    }
  }

  /**
   * Emits when the user is active, but not more often than needed.
   * Listens outside of the angular zone, as every single mouse movement would
   * trigger a change detection otherwise.
   */
  private userActivity(): Observable<Event> {
    return new Observable<Event>(observer => this.ngZone.runOutsideAngular(
      () => merge(
        ...['pointerdown', 'pointermove', 'keydown', 'wheel']
          .map(name => fromEvent(document, name, { capture: true, passive: true }))
      )
        .pipe(throttleTime(KEEP_ALIVE_INTERVAL))
        .subscribe(observer)
    ));
  }

  private post(action: string, body?: object): Observable<void> {
    return this.http.post(`${this.httpEndpoint}/v1/applock/${action}`, body, { responseType: 'text' })
      .pipe(map(() => undefined));
  }
}

import { CommonModule } from '@angular/common';
import { AfterViewInit, ChangeDetectionStrategy, ChangeDetectorRef, Component, DestroyRef, ElementRef, inject } from '@angular/core';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
import { FormsModule } from '@angular/forms';
import { SFNG_DIALOG_REF, SfngDialogRef } from '@safing/ui';
import { filter, finalize, take } from 'rxjs/operators';
import { AppLockService } from 'src/app/services';
import { ActionIndicatorService } from '../action-indicator';
import { appLockTexts } from './app-lock.texts';

/** What the dialog is used for. */
export type AppLockDialogMode = 'set' | 'change' | 'remove';

const MIN_PASSWORD_LENGTH = 4;

/** A dialog to set, change or remove the password of the app lock. */
@Component({
  standalone: true,
  templateUrl: './app-lock-dialog.component.html',
  styles: [
    `
      :host {
        @apply flex flex-col gap-4;
        width: 26rem;
      }

      form input {
        @apply mt-1 bg-gray-200 border-gray-500;
      }
    `,
  ],
  imports: [CommonModule, FormsModule],
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class AppLockDialogComponent implements AfterViewInit {
  private readonly dialogRef: SfngDialogRef<AppLockDialogComponent, unknown, AppLockDialogMode> = inject(SFNG_DIALOG_REF);
  private readonly appLock = inject(AppLockService);
  private readonly uai = inject(ActionIndicatorService);
  private readonly cdr = inject(ChangeDetectorRef);
  private readonly destroyRef = inject(DestroyRef);
  private readonly elementRef: ElementRef<HTMLElement> = inject(ElementRef);

  readonly texts = appLockTexts;
  readonly mode = this.dialogRef.data;
  readonly title = {
    set: this.texts.setPassword,
    change: this.texts.changePassword,
    remove: this.texts.removePassword,
  }[this.mode];

  current = '';
  password = '';
  repeated = '';
  error = '';
  busy = false;

  constructor() {
    // Do not wait behind the lock screen.
    this.appLock.locked$
      .pipe(filter(locked => locked), take(1), takeUntilDestroyed())
      .subscribe(() => this.dialogRef.close());
  }

  /** Returns why the entered data cannot be submitted yet, if it makes sense to tell the user. */
  get hint(): string {
    if (this.mode === 'remove' || !this.password || !this.repeated) {
      return '';
    }
    if ([...this.password].length < MIN_PASSWORD_LENGTH) {
      return this.texts.tooShort;
    }
    return this.password !== this.repeated ? this.texts.mismatch : '';
  }

  get canSubmit(): boolean {
    return !this.busy
      && (this.mode === 'set' || !!this.current)
      && (this.mode === 'remove' || (!!this.password && !!this.repeated))
      && !this.hint;
  }

  ngAfterViewInit() {
    this.focusFirstInput();
  }

  submit() {
    if (!this.canSubmit) {
      return;
    }

    this.busy = true;
    this.error = '';

    const request = this.mode === 'remove'
      ? this.appLock.removePassword(this.current)
      : this.appLock.setPassword(this.password, this.current);

    request
      .pipe(
        finalize(() => {
          this.busy = false;
          this.cdr.markForCheck();
        }),
        takeUntilDestroyed(this.destroyRef),
      )
      .subscribe({
        next: () => {
          this.uai.success({
            set: this.texts.passwordSet,
            change: this.texts.passwordChanged,
            remove: this.texts.passwordRemoved,
          }[this.mode]);
          this.dialogRef.close();
        },
        error: err => {
          this.error = this.texts.errors[AppLockService.getError(err)];
          this.current = '';
          this.focusFirstInput();
        },
      });
  }

  cancel() {
    this.dialogRef.close();
  }

  private focusFirstInput() {
    this.elementRef.nativeElement.querySelector('input')?.focus();
  }
}

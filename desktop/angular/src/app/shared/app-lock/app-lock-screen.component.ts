import { CommonModule } from '@angular/common';
import { AfterViewInit, ChangeDetectionStrategy, ChangeDetectorRef, Component, ElementRef, ViewChild, inject } from '@angular/core';
import { FormsModule } from '@angular/forms';
import { finalize } from 'rxjs/operators';
import { INTEGRATION_SERVICE } from 'src/app/integration';
import { AppLockService } from 'src/app/services';
import { appLockTexts } from './app-lock.texts';

/**
 * The lock screen covers the whole user interface while the Portmaster is locked.
 *
 * It is made to not confuse or alarm people that did not mean to open the
 * Portmaster: They are told that they can just close it again.
 */
@Component({
  standalone: true,
  selector: 'app-lock-screen',
  templateUrl: './app-lock-screen.component.html',
  styleUrls: ['./app-lock-screen.component.scss'],
  imports: [CommonModule, FormsModule],
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class AppLockScreenComponent implements AfterViewInit {
  private readonly appLock = inject(AppLockService);
  private readonly integration = inject(INTEGRATION_SERVICE);
  private readonly cdr = inject(ChangeDetectorRef);

  readonly texts = appLockTexts;

  password = '';
  error = '';
  busy = false;

  @ViewChild('passwordInput', { static: true })
  passwordInput!: ElementRef<HTMLInputElement>;

  ngAfterViewInit() {
    this.passwordInput.nativeElement.focus();
  }

  unlock() {
    if (!this.password || this.busy) {
      return;
    }

    this.busy = true;
    this.error = '';

    // If successful, the lock screen is removed when the status is updated.
    this.appLock.unlock(this.password)
      .pipe(finalize(() => {
        this.busy = false;
        this.password = '';
        this.cdr.markForCheck();
      }))
      .subscribe({
        error: err => {
          this.error = this.texts.errors[AppLockService.getError(err)];
          this.passwordInput.nativeElement.focus();
        },
      });
  }

  closeWindow() {
    this.password = '';
    this.error = '';
    this.integration.exitApp();
  }
}

use serde::*;

/// Database key of the app lock status.
pub const APP_LOCK_STATUS_KEY: &str = "runtime:applock/status";

/// Status of the app lock, which protects Portmaster from unintended changes
/// with a password.
///
/// The core service enforces the lock. User interfaces only use this in order to
/// not offer actions that would be denied anyway.
#[derive(Serialize, Deserialize, Debug, PartialEq, Clone, Default)]
pub struct AppLockStatus {
    /// Whether a password is set.
    #[serde(rename = "Enabled")]
    pub enabled: bool,

    /// Whether any changes are currently denied.
    #[serde(rename = "Locked")]
    pub locked: bool,
}

use crate::portapi::client::*;
use crate::portapi::message::*;
use crate::portapi::models::app_lock::*;
use crate::portapi::models::notification::*;
use crate::portapi::types::*;
use log::error;
use serde_json::json;
use tauri::async_runtime;

pub async fn notification_handler(cli: PortAPI) {
    let res = cli
        .request(Request::QuerySubscribe("query notifications:".to_string()))
        .await;

    if let Ok(mut rx) = res {
        while let Some(msg) = rx.recv().await {
            let res = match msg {
                Response::Ok(key, payload) => Some((key, payload)),
                Response::New(key, payload) => Some((key, payload)),
                Response::Update(key, payload) => Some((key, payload)),
                _ => None,
            };

            if let Some((key, payload)) = res {
                match payload.parse::<Notification>() {
                    Ok(mut n) => {
                        // Skip if this one should not be shown using the system notifications
                        if !n.show_on_system {
                            continue;
                        }

                        // Skip if this action has already been acted on
                        if !n.selected_action_id.is_empty() {
                            continue;
                        }

                        // While locked, responses to notifications are denied:
                        // Do not ask for a decision and do not show any buttons.
                        // Everything is still available in the UI after unlocking.
                        if is_app_locked(&cli).await {
                            if n.notification_type == PROMPT {
                                continue;
                            }
                            n.actions.clear();
                        }

                        show_notification(&cli, key, n).await;
                    }
                    Err(err) => match err {
                        ParseError::Json(err) => {
                            error!("failed to parse notification: {}", err);
                        }
                        _ => {
                            error!("unknown error when parsing notifications payload");
                        }
                    },
                }
            }
        }
    }
}

/// Returns whether Portmaster is currently locked with a password.
async fn is_app_locked(cli: &PortAPI) -> bool {
    let response = match cli
        .request(Request::Get(APP_LOCK_STATUS_KEY.to_string()))
        .await
    {
        Ok(mut rx) => rx.recv().await,
        Err(err) => {
            error!("failed to request app lock status: {}", err);
            None
        }
    };

    match response {
        Some(Response::Ok(_, payload)) => match payload.parse::<AppLockStatus>() {
            Ok(status) => status.locked,
            Err(err) => {
                error!("failed to parse app lock status: {}", err);
                false
            }
        },
        _ => false,
    }
}

#[cfg(target_os = "linux")]
pub async fn show_notification(cli: &PortAPI, key: String, n: Notification) {
    let mut notif = notify_rust::Notification::new();
    notif.body(&n.message);
    notif.timeout(notify_rust::Timeout::Never); // TODO(ppacher): use n.expires to calculate the timeout.
    notif.summary(&n.title);
    notif.icon("portmaster");

    for action in n.actions {
        if !action.visibility.is_empty() {
            continue
        }
        notif.action(&action.id, &action.text);
    }

    {
        let cli_clone = cli.clone();
        async_runtime::spawn(async move {
            let res = notif.show();
            // TODO(ppacher): keep a reference of open notifications and close them
            // if the user reacted inside the UI:
            match res {
                Ok(handle) => {
                    handle.wait_for_action(|action| {
                        match action {
                            "__closed" => {
                                // timeout
                            }

                            value => {
                                let value = value.to_string().clone();

                                async_runtime::spawn(async move {
                                    let _ = cli_clone
                                        .request(Request::Update(
                                            key,
                                            Payload::Json(
                                                json!({
                                                    "SelectedActionID": value
                                                })
                                                .to_string(),
                                            ),
                                        ))
                                        .await;
                                });
                            }
                        }
                    })
                }
                Err(err) => {
                    error!("failed to display notification: {}", err);
                }
            }
        });
    }
}

#[cfg(target_os = "windows")]
pub async fn show_notification(cli: &PortAPI, key: String, n: Notification) {
    use tauri_winrt_notification::{Duration, Sound, Toast};

    let mut toast = Toast::new("io.safing.portmaster")
        .title(&n.title)
        .text1(&n.message)
        .sound(Some(Sound::Default))
        .duration(Duration::Long);

    for action in n.actions {
        if !action.visibility.is_empty() {
            continue
        }
        toast = toast.add_button(&action.text, &action.id);
    }
    {
        let cli = cli.clone();
        toast = toast.on_activated(move |action| -> windows::core::Result<()> {
            if let Some(value) = action {
                let cli = cli.clone();
                let key = key.clone();
                async_runtime::spawn(async move {
                    let _ = cli
                        .request(Request::Update(
                            key,
                            Payload::Json(
                                json!({
                                    "SelectedActionID": value
                                })
                                .to_string(),
                            ),
                        ))
                        .await;
                });
            } else {               
                error!("Notification clicked but no action associated.");
                // TODO(vladimir): If Action is None, the user clicked on the notification. Focus on the UI.
            }
            Ok(())
        });
    }
    toast.show().expect("unable to send notification");
    // TODO(vladimir): keep a reference of open notifications and close them
    // if the user reacted inside the UI:
}

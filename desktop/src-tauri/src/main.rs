#![cfg_attr(not(debug_assertions), windows_subsystem = "windows")]

use std::io::{BufRead, BufReader};
use std::path::PathBuf;
use std::process::{Child, Command, Stdio};
use std::sync::atomic::{AtomicBool, Ordering};
use std::sync::{Arc, Mutex};
use std::thread;
use std::time::{Duration, Instant};
use tauri::{Manager, RunEvent};
use tauri_plugin_dialog::{DialogExt, MessageDialogButtons, MessageDialogKind};
use tauri_plugin_updater::UpdaterExt;

#[cfg(target_os = "windows")]
use std::os::windows::process::CommandExt;

#[cfg(target_os = "windows")]
const CREATE_NO_WINDOW: u32 = 0x08000000;

fn sidecar_path() -> Result<PathBuf, String> {
    let exe = std::env::current_exe().map_err(|e| format!("current_exe failed: {e}"))?;
    let dir = exe
        .parent()
        .ok_or_else(|| "cannot resolve executable parent dir".to_string())?;
    let name = if cfg!(target_os = "windows") {
        "gitarc.exe"
    } else {
        "gitarc"
    };
    let direct = dir.join(name);
    if direct.exists() {
        return Ok(direct);
    }
    Err(format!("bundled sidecar not found at {}", direct.display()))
}

fn spawn_sidecar(
    app_handle: tauri::AppHandle,
    updater_slot: Arc<Mutex<Option<Child>>>,
) -> Result<(Child, String), String> {
    let bin = sidecar_path()?;
    let mut cmd = Command::new(&bin);
    cmd.args(["-addr", "127.0.0.1:7432", "-open=false"])
        .env("GITARC_DESKTOP", "1")
        .stdout(Stdio::piped())
        .stderr(Stdio::null());

    #[cfg(target_os = "windows")]
    {
        cmd.creation_flags(CREATE_NO_WINDOW);
    }

    let mut child = cmd
        .spawn()
        .map_err(|e| format!("failed to launch {}: {e}", bin.display()))?;

    let stdout = child
        .stdout
        .take()
        .ok_or_else(|| "sidecar stdout unavailable".to_string())?;

    let (tx, rx) = std::sync::mpsc::channel::<String>();
    thread::spawn(move || {
        let reader = BufReader::new(stdout);
        let mut sent_url = false;
        let update_in_flight = Arc::new(AtomicBool::new(false));
        for line in reader.lines().map_while(Result::ok) {
            if !sent_url {
                if let Some(idx) = line.find("http://127.0.0.1:") {
                    let raw = line[idx..].trim();
                    let url = raw.split_whitespace().next().unwrap_or(raw).to_string();
                    let _ = tx.send(url);
                    sent_url = true;
                    continue;
                }
            }
            if line.trim() == "::GITARC_TAURI_UPDATE::" {
                if update_in_flight
                    .compare_exchange(false, true, Ordering::SeqCst, Ordering::SeqCst)
                    .is_ok()
                {
                    let h = app_handle.clone();
                    let s = Arc::clone(&updater_slot);
                    let flag = Arc::clone(&update_in_flight);
                    tauri::async_runtime::spawn(async move {
                        run_tauri_updater(h, s, false).await;
                        flag.store(false, Ordering::SeqCst);
                    });
                }
            }
        }
    });

    let deadline = Instant::now() + Duration::from_secs(15);
    loop {
        match rx.recv_timeout(Duration::from_millis(100)) {
            Ok(url) => return Ok((child, url)),
            Err(std::sync::mpsc::RecvTimeoutError::Timeout) => {
                if let Ok(Some(status)) = child.try_wait() {
                    return Err(format!("gitarc sidecar exited early with {status}"));
                }
                if Instant::now() >= deadline {
                    let _ = child.kill();
                    return Err("timed out waiting for gitarc sidecar URL".to_string());
                }
            }
            Err(std::sync::mpsc::RecvTimeoutError::Disconnected) => {
                let _ = child.kill();
                return Err("gitarc sidecar closed stdout before printing URL".to_string());
            }
        }
    }
}

fn stop_sidecar(slot: &Arc<Mutex<Option<Child>>>) {
    if let Ok(mut guard) = slot.lock() {
        if let Some(mut child) = guard.take() {
            let _ = child.kill();
            let _ = child.wait();
        }
    }
}

fn read_update_channel() -> String {
    let home = std::env::var_os("HOME")
        .or_else(|| std::env::var_os("USERPROFILE"))
        .map(PathBuf::from);
    if let Some(dir) = home {
        if let Ok(raw) = std::fs::read_to_string(dir.join(".gitarc").join("update-channel")) {
            if raw.trim().eq_ignore_ascii_case("beta") {
                return "beta".to_string();
            }
        }
    }
    "stable".to_string()
}

async fn run_tauri_updater(
    handle: tauri::AppHandle,
    slot_for_restart: Arc<Mutex<Option<Child>>>,
    ask_confirm: bool,
) {
    let channel = read_update_channel();
    let updater = if channel == "beta" {
        let beta_url = match url::Url::parse(
            "https://github.com/syhgorath/gitarc/releases/download/beta-latest/latest-beta.json",
        ) {
            Ok(u) => u,
            Err(_) => return,
        };
        match handle.updater_builder().endpoints(vec![beta_url]) {
            Ok(b) => match b.build() {
                Ok(u) => u,
                Err(_) => return,
            },
            Err(_) => return,
        }
    } else {
        match handle.updater() {
            Ok(u) => u,
            Err(_) => return,
        }
    };
    let update = match updater.check().await {
        Ok(Some(u)) => u,
        _ => {
            if !ask_confirm {
                handle
                    .dialog()
                    .message("Yeni masaüstü paketi (latest.json) henüz yayında değil. Release derlemesi bitince tekrar deneyin.")
                    .title("GitArc Güncelleme")
                    .kind(MessageDialogKind::Info)
                    .blocking_show();
            }
            return;
        }
    };
    if ask_confirm {
        let ver = update.version.clone();
        let notes = update.body.clone().unwrap_or_default();
        let prompt = if notes.trim().is_empty() {
            format!(
                "GitArc v{ver} is available (signed release).\n\nDownload, verify signature, and restart GitArc now?"
            )
        } else {
            let preview: String = notes.chars().take(400).collect();
            format!(
                "GitArc v{ver} is available (signed release).\n\n{preview}\n\nDownload, verify signature, and restart GitArc now?"
            )
        };
        let accepted = handle
            .dialog()
            .message(prompt)
            .title("GitArc Update Available")
            .kind(MessageDialogKind::Info)
            .buttons(MessageDialogButtons::OkCancelCustom(
                "Update & Restart".to_string(),
                "Later".to_string(),
            ))
            .blocking_show();
        if !accepted {
            return;
        }
    }
    match update.download_and_install(|_, _| {}, || {}).await {
        Ok(_) => {
            stop_sidecar(&slot_for_restart);
            handle.restart();
        }
        Err(err) => {
            if !ask_confirm {
                handle
                    .dialog()
                    .message(format!("Güncelleme kurulamadı: {err}"))
                    .title("GitArc Güncelleme Hatası")
                    .kind(MessageDialogKind::Error)
                    .blocking_show();
            }
        }
    }
}

fn main() {
    let sidecar_slot: Arc<Mutex<Option<Child>>> = Arc::new(Mutex::new(None));
    let setup_slot = Arc::clone(&sidecar_slot);
    let updater_slot = Arc::clone(&sidecar_slot);
    let exit_slot = Arc::clone(&sidecar_slot);

    let app = tauri::Builder::default()
        .plugin(tauri_plugin_dialog::init())
        .plugin(tauri_plugin_updater::Builder::new().build())
        .setup(move |app| {
            let (child, url_str) =
                spawn_sidecar(app.handle().clone(), Arc::clone(&updater_slot))
                    .map_err(std::io::Error::other)?;
            if let Ok(mut guard) = setup_slot.lock() {
                *guard = Some(child);
            }
            let parsed = url::Url::parse(&url_str).map_err(std::io::Error::other)?;
            if let Some(win) = app.get_webview_window("main") {
                win.navigate(parsed)?;
            }

            // Background signed update check (non-blocking; silent when offline or up-to-date).
            let handle = app.handle().clone();
            let slot_for_restart = Arc::clone(&updater_slot);
            tauri::async_runtime::spawn(async move {
                run_tauri_updater(handle, slot_for_restart, true).await;
            });

            Ok(())
        })
        .build(tauri::generate_context!())
        .expect("error while building GitArc desktop application");

    app.run(move |_handle, event| {
        if let RunEvent::Exit = event {
            stop_sidecar(&exit_slot);
        }
    });
}

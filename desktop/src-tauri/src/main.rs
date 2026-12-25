#![cfg_attr(not(debug_assertions), windows_subsystem = "windows")]

use std::cmp::Ordering;
use std::io::{BufRead, BufReader};
use std::path::PathBuf;
use std::process::{Child, Command, Stdio};
use std::sync::atomic::{AtomicBool, Ordering as AtomicOrdering};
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
    update_in_flight: Arc<AtomicBool>,
) -> Result<(Child, String), String> {
    let bin = sidecar_path()?;
    let mut cmd = Command::new(&bin);
    cmd.args(["-addr", "127.0.0.1:7432", "-open=false"])
        .env("GITARC_DESKTOP", "1")
        .stdout(Stdio::piped())
        .stderr(Stdio::piped());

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
    let stderr_tail: Arc<Mutex<Vec<String>>> = Arc::new(Mutex::new(Vec::new()));
    if let Some(stderr) = child.stderr.take() {
        let tail = Arc::clone(&stderr_tail);
        thread::spawn(move || {
            let reader = BufReader::new(stderr);
            for line in reader.lines().map_while(Result::ok) {
                eprintln!("[gitarc-sidecar] {line}");
                if let Ok(mut guard) = tail.lock() {
                    guard.push(line);
                    if guard.len() > 20 {
                        let excess = guard.len() - 20;
                        guard.drain(0..excess);
                    }
                }
            }
        });
    }

    let (tx, rx) = std::sync::mpsc::channel::<String>();
    thread::spawn(move || {
        let reader = BufReader::new(stdout);
        let mut sent_url = false;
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
                    .compare_exchange(false, true, AtomicOrdering::SeqCst, AtomicOrdering::SeqCst)
                    .is_ok()
                {
                    let h = app_handle.clone();
                    let s = Arc::clone(&updater_slot);
                    let flag = Arc::clone(&update_in_flight);
                    tauri::async_runtime::spawn(async move {
                        run_tauri_updater(h, s, false).await;
                        flag.store(false, AtomicOrdering::SeqCst);
                    });
                }
            }
        }
    });

    let format_stderr = || -> String {
        if let Ok(guard) = stderr_tail.lock() {
            if !guard.is_empty() {
                return format!(" (stderr: {})", guard.join(" | "));
            }
        }
        String::new()
    };

    let deadline = Instant::now() + Duration::from_secs(15);
    loop {
        match rx.recv_timeout(Duration::from_millis(100)) {
            Ok(url) => return Ok((child, url)),
            Err(std::sync::mpsc::RecvTimeoutError::Timeout) => {
                if let Ok(Some(status)) = child.try_wait() {
                    return Err(format!(
                        "gitarc sidecar exited early with {status}{}",
                        format_stderr()
                    ));
                }
                if Instant::now() >= deadline {
                    let _ = child.kill();
                    return Err(format!(
                        "timed out waiting for gitarc sidecar URL{}",
                        format_stderr()
                    ));
                }
            }
            Err(std::sync::mpsc::RecvTimeoutError::Disconnected) => {
                let _ = child.kill();
                return Err(format!(
                    "gitarc sidecar closed stdout before printing URL{}",
                    format_stderr()
                ));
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

fn parse_semver(raw: &str) -> ([u64; 3], String) {
    let trimmed = raw.trim().trim_start_matches(['v', 'V']);
    let (core_part, pre_part) = match trimmed.split_once('-') {
        Some((c, p)) => (c, p.split('+').next().unwrap_or(p).to_string()),
        None => (trimmed.split('+').next().unwrap_or(trimmed), String::new()),
    };
    let mut core = [0u64; 3];
    for (i, seg) in core_part.split('.').take(3).enumerate() {
        core[i] = seg.parse::<u64>().unwrap_or(0);
    }
    (core, pre_part)
}

fn compare_semver(a: &str, b: &str) -> Ordering {
    let (ca, pa) = parse_semver(a);
    let (cb, pb) = parse_semver(b);
    match ca.cmp(&cb) {
        Ordering::Equal => {}
        ord => return ord,
    }
    match (pa.is_empty(), pb.is_empty()) {
        (true, true) => Ordering::Equal,
        (true, false) => Ordering::Greater,
        (false, true) => Ordering::Less,
        (false, false) => {
            let mut ia = pa.split('.');
            let mut ib = pb.split('.');
            loop {
                match (ia.next(), ib.next()) {
                    (None, None) => return Ordering::Equal,
                    (Some(_), None) => return Ordering::Greater,
                    (None, Some(_)) => return Ordering::Less,
                    (Some(sa), Some(sb)) => {
                        if sa == sb {
                            continue;
                        }
                        match (sa.parse::<u64>(), sb.parse::<u64>()) {
                            (Ok(na), Ok(nb)) => return na.cmp(&nb),
                            (Ok(_), Err(_)) => return Ordering::Less,
                            (Err(_), Ok(_)) => return Ordering::Greater,
                            (Err(_), Err(_)) => return sa.cmp(sb),
                        }
                    }
                }
            }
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
    let mut best: Option<tauri_plugin_updater::Update> = None;
    let mut last_err: Option<String> = None;
    let mut any_ok = false;

    // Kararlı kanal yalnızca latest.json'a bakar; Beta kanalı hem latest-beta.json hem latest.json'dan EN YENİSİNİ seçer.
    if channel == "beta" {
        if let Ok(beta_url) = url::Url::parse(
            "https://github.com/syhgorath/gitarc/releases/download/beta-latest/latest-beta.json",
        ) {
            match handle.updater_builder().endpoints(vec![beta_url]).and_then(|b| b.build()) {
                Ok(beta_updater) => match beta_updater.check().await {
                    Ok(opt) => {
                        any_ok = true;
                        best = opt;
                    }
                    Err(e) => last_err = Some(e.to_string()),
                },
                Err(e) => last_err = Some(e.to_string()),
            }
        }
    }

    match handle.updater() {
        Ok(stable_updater) => match stable_updater.check().await {
            Ok(opt) => {
                any_ok = true;
                if let Some(stable_u) = opt {
                    match &best {
                        Some(cur) => {
                            if compare_semver(&stable_u.version, &cur.version) == Ordering::Greater {
                                best = Some(stable_u);
                            }
                        }
                        None => best = Some(stable_u),
                    }
                }
            }
            Err(e) => last_err = Some(e.to_string()),
        },
        Err(e) => last_err = Some(e.to_string()),
    }

    let update = match best {
        Some(u) => u,
        None => {
            if !ask_confirm {
                let (title, msg, kind) = if !any_ok {
                    let err_txt = last_err.unwrap_or_else(|| "bilinmeyen hata".to_string());
                    (
                        "GitArc Güncelleme Hatası",
                        format!("Güncelleme denetlenemedi: {err_txt}"),
                        MessageDialogKind::Error,
                    )
                } else {
                    (
                        "GitArc Güncelleme",
                        "Yeni masaüstü paketi henüz yayında değil. Release derlemesi bitince tekrar deneyin."
                            .to_string(),
                        MessageDialogKind::Info,
                    )
                };
                handle
                    .dialog()
                    .message(msg)
                    .title(title)
                    .kind(kind)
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
    let slot_before_install = Arc::clone(&slot_for_restart);
    match update
        .download_and_install(
            |_, _| {},
            move || {
                stop_sidecar(&slot_before_install);
            },
        )
        .await
    {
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
    let update_in_flight = Arc::new(AtomicBool::new(false));
    let setup_slot = Arc::clone(&sidecar_slot);
    let updater_slot = Arc::clone(&sidecar_slot);
    let exit_slot = Arc::clone(&sidecar_slot);
    let sidecar_update_flag = Arc::clone(&update_in_flight);
    let startup_update_flag = Arc::clone(&update_in_flight);

    let app = tauri::Builder::default()
        .plugin(tauri_plugin_dialog::init())
        .plugin(tauri_plugin_updater::Builder::new().build())
        .setup(move |app| {
            let (child, url_str) = spawn_sidecar(
                app.handle().clone(),
                Arc::clone(&updater_slot),
                Arc::clone(&sidecar_update_flag),
            )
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
                if startup_update_flag
                    .compare_exchange(false, true, AtomicOrdering::SeqCst, AtomicOrdering::SeqCst)
                    .is_ok()
                {
                    run_tauri_updater(handle, slot_for_restart, true).await;
                    startup_update_flag.store(false, AtomicOrdering::SeqCst);
                }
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

#[cfg(test)]
mod tests {
    use super::compare_semver;
    use std::cmp::Ordering;

    #[test]
    fn semver_ordering_matches_prerelease_rules() {
        assert_eq!(compare_semver("0.10.18", "0.10.17-beta.1"), Ordering::Greater);
        assert_eq!(compare_semver("0.10.19-beta.2", "0.10.19-beta.1"), Ordering::Greater);
        assert_eq!(compare_semver("0.10.19", "0.10.19-beta.9"), Ordering::Greater);
        assert_eq!(compare_semver("0.10.19-beta.10", "0.10.19-beta.2"), Ordering::Greater);
        assert_eq!(compare_semver("v0.10.19", "0.10.19"), Ordering::Equal);
    }
}

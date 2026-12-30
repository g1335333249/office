use std::sync::atomic::{AtomicBool, Ordering};
use std::time::Duration;
use tauri::{Url, WebviewWindow};
use tauri_plugin_updater::UpdaterExt;
use windows_sys::Win32::UI::WindowsAndMessaging::{
    MessageBoxW, IDYES, MB_ICONQUESTION, MB_YESNO,
};

static BUSY: AtomicBool = AtomicBool::new(false);
const LIMIT: usize = 128 * 1024 * 1024;

fn report(window: &WebviewWindow, state: &str, percent: usize) {
    // Only constant status codes and bounded integers are sent to the WebView.
    let _ = window.eval(&format!(
        "window.dispatchEvent(new CustomEvent('lanchat-update',{{detail:['{state}',{percent}]}}))"
    ));
}

fn valid(url: &Url) -> bool {
    matches!(url.scheme(), "http" | "https")
        && url.has_host()
        && url.username().is_empty()
        && url.password().is_none()
        && url.fragment().is_none()
}

async fn fetch(
    client: &reqwest::Client,
    url: Url,
    limit: usize,
    window: &WebviewWindow,
) -> Result<Vec<u8>, &'static str> {
    let mut response = client
        .get(url)
        .send()
        .await
        .map_err(|_| "network")?
        .error_for_status()
        .map_err(|_| "network")?;
    let size = response.content_length().unwrap_or(0);
    if size > limit as u64 {
        return Err("size");
    }
    let mut bytes = Vec::new();
    let mut last = 0;
    while let Some(chunk) = response.chunk().await.map_err(|_| "network")? {
        if bytes.len() + chunk.len() > limit {
            return Err("size");
        }
        bytes.extend_from_slice(&chunk);
        if limit == LIMIT && size > 0 {
            let progress = (bytes.len() * 100 / size as usize).min(100);
            if progress >= last + 2 {
                report(window, "download", progress);
                last = progress;
            }
        }
    }
    Ok(bytes)
}

async fn install(window: &WebviewWindow, expected: &str) -> Result<(), &'static str> {
    let source = window.url().map_err(|_| "source")?;
    if !valid(&source) || source.host_str() == Some("tauri.localhost") {
        return Err("source");
    }
    let endpoint = source.join("/api/update/windows").map_err(|_| "source")?;
    let updater = window
        .updater_builder()
        .endpoints(vec![endpoint])
        .map_err(|_| "source")?
        .timeout(Duration::from_secs(15))
        .build()
        .map_err(|_| "source")?;
    let mut update = updater
        .check()
        .await
        .map_err(|_| "network")?
        .ok_or("changed")?;
    let url = update.download_url.clone();
    if update.version != expected || !valid(&url) || !url.path().to_lowercase().ends_with(".exe") {
        return Err("changed");
    }
    // The page cannot supply executable bytes, a verification key or an installation command.
    report(window, "confirm", 0);
    let caption: Vec<u16> = "蓝信客户端更新\0".encode_utf16().collect();
    let text: Vec<u16> = format!("下载并安装蓝信 v{}？\n安装时将关闭客户端，正在进行的文件传输会中断。\0",update.version).encode_utf16().collect();
    let answer = unsafe {
        MessageBoxW(
            window.hwnd().map_err(|_| "source")?.0 as _,
            text.as_ptr(),
            caption.as_ptr(),
            MB_YESNO | MB_ICONQUESTION,
        )
    };
    if answer != IDYES {
        return Err("cancel");
    }
    let client = reqwest::Client::builder()
        .timeout(Duration::from_secs(180))
        .redirect(reqwest::redirect::Policy::limited(4))
        .build()
        .map_err(|_| "network")?;
    let mut sig = url.clone();
    sig.set_path(&format!("{}.sig", url.path()));
    report(window, "signature", 0);
    let signature = fetch(&client, sig, 16384, window)
        .await
        .map_err(|_| "signatureError")?;
    update.signature = String::from_utf8(signature)
        .map_err(|_| "invalid")?
        .trim()
        .to_owned();
    report(window, "download", 0);
    let bytes = fetch(&client, url.clone(), LIMIT, window).await?;
    report(window, "verify", 100);
    update.verify(&bytes).map_err(|_| "invalid")?;
    // A withdrawn or replaced release must not be installed after a long download.
    let current = updater
        .check()
        .await
        .map_err(|_| "network")?
        .ok_or("changed")?;
    if current.version != expected
        || current.download_url != url
        || window.url().map_err(|_| "source")?.origin() != source.origin()
    {
        return Err("changed");
    }
    report(window, "install", 100);
    update.install(bytes).map_err(|_| "failed")
}

pub fn start(window: WebviewWindow, version: String) {
    if BUSY.swap(true, Ordering::AcqRel) {
        return;
    }
    tauri::async_runtime::spawn(async move {
        if let Err(code) = install(&window, &version).await {
            report(&window, code, 0);
        }
        BUSY.store(false, Ordering::Release);
    });
}

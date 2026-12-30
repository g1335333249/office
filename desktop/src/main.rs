#![cfg_attr(not(debug_assertions), windows_subsystem = "windows")]

#[cfg(windows)]
mod minimize;

use std::sync::Mutex;
use std::time::{Duration, Instant};
use tauri::{
    image::Image,
    menu::{CheckMenuItem, Menu, MenuItem},
    tray::{MouseButton, MouseButtonState, TrayIconBuilder, TrayIconEvent},
    AppHandle, Manager, WebviewWindowBuilder, WindowEvent,
};
use tauri_plugin_notification::NotificationExt;

const TITLE: &str = "澜信 · LanChat";

fn restore(app: &AppHandle) {
    if let Some(window) = app.get_webview_window("main") {
        let _ = window.unminimize();
        let _ = window.show();
        let _ = window.set_focus();
    }
}

// The server UI has no Tauri permissions. Only accept a bounded unread count,
// never remote text or paths, for system UI.
fn unread(title: &str) -> Option<u32> {
    if title == TITLE {
        return Some(0);
    }
    let n = title.strip_prefix('(')?.strip_suffix(") 澜信 · LanChat")?;
    n.parse().ok()
}

fn badge(icon: &Image<'_>) -> Image<'static> {
    let (w, h) = (icon.width(), icon.height());
    let mut pixels = icon.rgba().to_vec();
    for y in 0..h {
        for x in 0..w {
            let dx = x as f32 / w as f32 - 0.78;
            let dy = y as f32 / h as f32 - 0.22;
            let d = dx * dx + dy * dy;
            if d < 0.0484 {
                let i = ((y * w + x) * 4) as usize;
                let color = if d < 0.0324 { [240, 58, 70, 255] } else { [255; 4] };
                pixels[i..i + 4].copy_from_slice(&color);
            }
        }
    }
    Image::new_owned(pixels, w, h)
}

fn main() {
    tauri::Builder::default()
        .plugin(tauri_plugin_notification::init())
        .setup(|app| {
            let open = MenuItem::with_id(app, "open", "打开澜信", true, None::<&str>)?;
            let alerts = CheckMenuItem::with_id(app, "alerts", "消息提醒", true, true, None::<&str>)?;
            let exit = MenuItem::with_id(app, "quit", "退出澜信", true, None::<&str>)?;
            let menu = Menu::with_items(app, &[&open, &alerts, &exit])?;
            let image = app.default_window_icon().expect("missing icon");
            let icon = Image::new_owned(image.rgba().to_vec(), image.width(), image.height());
            let active = badge(&icon);
            let tray = TrayIconBuilder::with_id("lanchat")
                .icon(icon.clone())
                .tooltip(TITLE)
                .menu(&menu)
                .show_menu_on_left_click(false)
                .on_menu_event(|app, event| match event.id.as_ref() {
                    "open" => restore(app),
                    "quit" => app.exit(0),
                    _ => {}
                })
                .on_tray_icon_event(|tray, event| {
                    if let TrayIconEvent::Click {
                        button: MouseButton::Left,
                        button_state: MouseButtonState::Up,
                        ..
                    } = event {
                        restore(tray.app_handle());
                    }
                })
                .build(app)?;
            let state = Mutex::new((0u32, None::<Instant>));
            let window = WebviewWindowBuilder::from_config(app, &app.config().app.windows[0])?
                .visible(false)
                .on_document_title_changed(move |window, title| {
                    let Some(n) = unread(&title) else { return };
                    let notify = {
                        let mut s = state.lock().unwrap();
                        if n == s.0 { return; }
                        let send = n > s.0 && s.1.map_or(true, |t| t.elapsed() >= Duration::from_secs(4));
                        s.0 = n;
                        if send { s.1 = Some(Instant::now()); }
                        send
                    };
                    let _ = tray.set_icon(Some(if n > 0 { active.clone() } else { icon.clone() }));
                    let _ = tray.set_tooltip(Some(&title));
                    if notify && alerts.is_checked().unwrap_or(false) {
                        let _ = window.app_handle().notification().builder()
                            .title("澜信")
                            .body(format!("你有 {n} 条未读消息，点击托盘图标查看"))
                            .show();
                    }
                })
                .build()?;
            #[cfg(windows)]
            minimize::install(&window)?;
            window.show()?;
            window.set_focus()?;
            Ok(())
        })
        .on_window_event(|window, event| {
            if window.label() != "main" { return; }
            match event {
                WindowEvent::CloseRequested { api, .. } => {
                    api.prevent_close();
                    let _ = window.hide();
                }
                _ => {}
            }
        })
        .run(tauri::generate_context!())
        .expect("LanChat could not start");
}

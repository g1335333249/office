#![cfg_attr(not(debug_assertions), windows_subsystem = "windows")]

#[cfg(windows)]
mod minimize;
mod updates;

use std::collections::HashMap;
use std::sync::Mutex;
use std::time::{Duration, Instant};
use tauri::{
    image::Image,
    menu::{CheckMenuItem, Menu, MenuItem},
    tray::{MouseButton, TrayIconBuilder, TrayIconEvent},
    AppHandle, Manager, WebviewWindowBuilder, WindowEvent,
};
use tauri_winrt_notification::Toast;

const TITLE: &str = "蓝信 · LanChat";

fn restore(_app: &AppHandle) {
    minimize::restore();
}

fn route(title: &str) -> Option<(u32, i64)> {
    let mut fields = title.strip_prefix("LanChat:event:")?.split(':');
    let page = fields.next()?.parse::<u32>().ok()?;
    let chat = fields.next()?.parse::<i64>().ok()?;
    fields.next()?.parse::<u64>().ok()?;
    if fields.next().is_some() || page == 0 || chat == 0 || chat.unsigned_abs() > 9007199254740991 {
        return None;
    }
    Some((page, chat))
}

fn notify(app: AppHandle, page: u32, chat: i64) {
    let body = if chat < 0 { "收到新群消息，点击打开群聊" } else { "收到新消息，点击打开会话" };
    let _ = Toast::new("local.lanchat.desktop")
        .title("蓝信")
        .text1(body)
        .on_activated(move |_| {
            restore(&app);
            if let Some(window) = app.get_webview_window("main") {
                // Numeric values only. Stale callbacks cannot navigate a different page.
                let _ = window.eval(&format!(
                    "window.dispatchEvent(new CustomEvent('lanchat-open',{{detail:[{page},{chat}]}}))"
                ));
            }
            Ok(())
        })
        .show();
}

// The server UI has no Tauri permissions. Only accept a bounded unread count,
// never remote text or paths, for system UI.
fn unread(title: &str) -> Option<u32> {
    if title == TITLE {
        return Some(0);
    }
    let n = title.strip_prefix('(')?.strip_suffix(") 蓝信 · LanChat")?;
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
        .plugin(tauri_plugin_single_instance::init(|app, _, _| restore(app)))
        .plugin(tauri_plugin_updater::Builder::new().build())
        .setup(|app| {
            let open = MenuItem::with_id(app, "open", "打开蓝信", true, None::<&str>)?;
            let settings = MenuItem::with_id(app, "settings", "更换服务器", true, None::<&str>)?;
            let alerts = CheckMenuItem::with_id(app, "alerts", "消息提醒", true, true, None::<&str>)?;
            let exit = MenuItem::with_id(app, "quit", "退出蓝信", true, None::<&str>)?;
            let menu = Menu::with_items(app, &[&open, &alerts, &settings, &exit])?;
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
                    "settings" => {
                        restore(app);
                        if let Some(window) = app.get_webview_window("main") {
                            if let Ok(url) = tauri::Url::parse("http://tauri.localhost/index.html?settings=1") {
                                let _ = window.navigate(url);
                            }
                        }
                    }
                    "quit" => app.exit(0),
                    _ => {}
                })
                .on_tray_icon_event(|tray, event| {
                    if matches!(event,
                        TrayIconEvent::Click { button: MouseButton::Left, .. } |
                        TrayIconEvent::DoubleClick { button: MouseButton::Left, .. }
                    ) {
                        restore(tray.app_handle());
                    }
                })
                .build(app)?;
            let recent = Mutex::new(HashMap::<(u32,i64),Instant>::new());
            let window = WebviewWindowBuilder::from_config(app, &app.config().app.windows[0])?
                .visible(false)
                .user_agent(concat!("LanChatDesktop/",env!("CARGO_PKG_VERSION")))
                .initialization_script(concat!(
                    "Object.defineProperty(window,'__LANCHAT_DESKTOP__',{value:true});",
                    "Object.defineProperty(window,'__LANCHAT_VERSION__',{value:'",env!("CARGO_PKG_VERSION"),"'});",
                    "document.addEventListener('contextmenu',e=>{if(!e.target.closest?.('input,textarea,[contenteditable=true]'))e.preventDefault()},true);"
                ))
                .on_document_title_changed(move |window, title| {
                    if let Some(v)=title.strip_prefix("LanChat:install:") {
                        if v.len()<=20 && v.bytes().all(|b|b.is_ascii_digit()||b==b'.'){
                            updates::start(window,v.to_owned());
                        }
                    } else if let Some((page, chat)) = route(&title) {
                        if !alerts.is_checked().unwrap_or(false) { return; }
                        let mut sent = recent.lock().unwrap();
                        sent.retain(|_, t| t.elapsed() < Duration::from_secs(3));
                        if sent.insert((page, chat), Instant::now()).is_none() {
                            let app = window.app_handle().clone();
                            std::thread::spawn(move || notify(app, page, chat));
                        }
                    } else if let Some(n) = unread(&title) {
                        let _ = tray.set_icon(Some(if n > 0 { active.clone() } else { icon.clone() }));
                        let _ = tray.set_tooltip(Some(&title));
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

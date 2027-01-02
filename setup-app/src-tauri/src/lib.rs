//! The commands for the user interface, src/api.ts has the other side of them.

use client::{Connected, Device, Error, Network, Result, Session, Settings};
use tauri::{State, async_runtime::Mutex};

type Current = Mutex<Option<Session>>;

fn not_connected() -> Error {
    Error {
        message: "There is no Bluetooth connection".into(),
        lost: true,
    }
}

#[tauri::command]
async fn discover() -> Result<Vec<Device>> {
    client::discover().await
}

#[tauri::command]
async fn open(current: State<'_, Current>, address: String) -> Result<Settings> {
    let mut current = current.lock().await;
    *current = None;
    let session = Session::open(&address).await?;
    Ok(current.insert(session).settings.clone())
}

#[tauri::command]
async fn networks(current: State<'_, Current>) -> Result<Vec<Network>> {
    let mut current = current.lock().await;
    current.as_mut().ok_or_else(not_connected)?.networks().await
}

#[tauri::command]
async fn connect(
    current: State<'_, Current>,
    ssid: String,
    password: String,
    settings: Settings,
) -> Result<Connected> {
    let mut current = current.lock().await;
    let session = current.as_mut().ok_or_else(not_connected)?;
    session.connect(&ssid, &password, &settings).await
}

#[tauri::command]
async fn close(current: State<'_, Current>) -> Result<()> {
    *current.lock().await = None;
    client::close().await;
    Ok(())
}

#[cfg_attr(mobile, tauri::mobile_entry_point)]
pub fn run() {
    tauri::Builder::default()
        .plugin(tauri_plugin_blec::init())
        .manage(Current::default())
        .invoke_handler(tauri::generate_handler![
            discover, open, networks, connect, close
        ])
        .run(tauri::generate_context!())
        .expect("error while running the app");
}

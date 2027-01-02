//! Finds a Raspberry Pi that waits for its setup and does the setup over
//! Bluetooth LE.

mod protocol;

use std::{collections::BTreeMap, time::Duration};

use blec::{
    OnDisconnectHandler, SubscriptionHandler,
    models::{ScanFilter, WriteType},
};
use protocol::{Assembler, KIND_HELLO, KIND_RECORD, Keys, chunks};
use serde::{Deserialize, Serialize};
use tokio::{
    sync::mpsc,
    time::{Instant, timeout_at},
};
use uuid::{Uuid, uuid};
use x25519_dalek::{PublicKey, StaticSecret};

// The same as in setup/setup.go
pub const SERVICE: Uuid = uuid!("5a1e0001-7c3d-4f0e-9b52-6d1f0c8a4e27");
pub const REQUEST: Uuid = uuid!("5a1e0002-7c3d-4f0e-9b52-6d1f0c8a4e27");
pub const REPLY: Uuid = uuid!("5a1e0003-7c3d-4f0e-9b52-6d1f0c8a4e27");

const SCAN_MS: u64 = 6000;
// The Raspberry Pi itself gives up after 30 and 100 seconds
const HELLO_TIMEOUT: Duration = Duration::from_secs(15);
const NETWORKS_TIMEOUT: Duration = Duration::from_secs(40);
const CONNECT_TIMEOUT: Duration = Duration::from_secs(115);

#[derive(Debug, Serialize)]
pub struct Error {
    pub message: String,
    /// There is no connection any more, start again
    pub lost: bool,
}

pub type Result<T> = std::result::Result<T, Error>;

fn lost(message: impl ToString) -> Error {
    Error {
        message: message.to_string(),
        lost: true,
    }
}

#[derive(Debug, Serialize)]
pub struct Device {
    pub address: String,
    pub name: String,
}

#[derive(Debug, Deserialize, Serialize)]
pub struct Network {
    pub ssid: String,
    pub signal: u8,
    pub security: String,
}

#[derive(Debug, Deserialize, Serialize)]
pub struct Connected {
    pub address: String,
    pub ethernet: String,
    pub url: String,
}

/// What makes this Raspberry Pi different from another one with the same image
#[derive(Clone, Debug, Deserialize, PartialEq, Serialize)]
#[serde(rename_all = "camelCase")]
pub struct Settings {
    pub hostname: String,
    pub mmsi: String,
    /// The Raspberry Pi never sends it. Empty leaves it as it is.
    #[serde(default)]
    pub login_password: String,
}

#[derive(Serialize)]
#[serde(tag = "type", rename_all = "lowercase")]
enum Request<'a> {
    Networks,
    Connect {
        ssid: &'a str,
        password: &'a str,
        #[serde(flatten)]
        settings: &'a Settings,
    },
}

#[derive(Deserialize)]
#[serde(tag = "type", rename_all = "lowercase")]
enum Reply {
    Ready {
        settings: Settings,
    },
    Networks {
        #[serde(default)]
        networks: Vec<Network>,
    },
    Connected {
        result: Connected,
    },
    Error {
        error: String,
    },
}

/// Searches for a few seconds
pub async fn discover() -> Result<Vec<Device>> {
    if !blec::check_permissions(true).await.map_err(lost)? {
        return Err(lost("The app needs the permission for nearby devices"));
    }
    blec::enable_bluetooth().await.map_err(lost)?;
    let (tx, mut rx) = mpsc::channel(8);
    blec::get_handler()
        .map_err(lost)?
        .discover(Some(tx), SCAN_MS, ScanFilter::Service(SERVICE), false)
        .await
        .map_err(lost)?;
    let mut found = BTreeMap::new();
    while let Some(devices) = rx.recv().await {
        for device in devices {
            found.insert(device.address, device.name);
        }
    }
    Ok(found
        .into_iter()
        .map(|(address, name)| Device { address, name })
        .collect())
}

/// An encrypted connection with a Raspberry Pi. Only its light shows the user which
/// one it is, do not send a password before that.
pub struct Session {
    /// The settings of the Raspberry Pi before the setup
    pub settings: Settings,
    address: String,
    keys: Keys,
    chunks: Chunks,
}

struct Chunks {
    /// None when the connection is lost
    received: mpsc::UnboundedReceiver<Option<Vec<u8>>>,
    assembler: Assembler,
}

impl Chunks {
    async fn message(&mut self, kind: u8, deadline: Instant) -> Result<Vec<u8>> {
        loop {
            let chunk = timeout_at(deadline, self.received.recv())
                .await
                .map_err(|_| lost("The Raspberry Pi does not answer"))?
                .flatten()
                .ok_or_else(|| lost("The Bluetooth connection is lost"))?;
            if let Some(mut message) = self.assembler.add(&chunk) {
                // An answer to an earlier connection can come before the hello
                if message.remove(0) == kind {
                    return Ok(message);
                }
            }
        }
    }
}

async fn send(address: &str, message: &[u8]) -> Result<()> {
    let handler = blec::get_handler().map_err(lost)?;
    for chunk in chunks(message) {
        handler
            .send_data_to(
                address,
                REQUEST,
                Some(SERVICE),
                &chunk,
                WriteType::WithResponse,
            )
            .await
            .map_err(|_| lost("The Bluetooth connection is lost"))?;
    }
    Ok(())
}

/// The next reply, or None when it is not made with the same keys
async fn reply(chunks: &mut Chunks, keys: &mut Keys, deadline: Instant) -> Result<Option<Reply>> {
    let record = chunks.message(KIND_RECORD, deadline).await?;
    let Some(text) = keys.decrypt(&record) else {
        return Ok(None);
    };
    serde_json::from_slice(&text).map(Some).map_err(lost)
}

impl Session {
    pub async fn open(address: &str) -> Result<Self> {
        close().await;
        let session = Self::handshake(address).await;
        if session.is_err() {
            close().await;
        }
        session
    }

    async fn handshake(address: &str) -> Result<Self> {
        let handler = blec::get_handler().map_err(lost)?;
        let (tx, received) = mpsc::unbounded_channel();
        let disconnected = tx.clone();
        handler
            .connect(
                address,
                OnDisconnectHandler::from_sync(move || {
                    let _ = disconnected.send(None);
                }),
                false,
            )
            .await
            .map_err(lost)?;
        let notified = SubscriptionHandler::Sync(Box::new(move |chunk| {
            let _ = tx.send(Some(chunk));
        }));
        handler
            .subscribe_to(address, REPLY, Some(SERVICE), notified)
            .await
            .map_err(lost)?;

        let mut chunks = Chunks {
            received,
            assembler: Assembler::default(),
        };
        let deadline = Instant::now() + HELLO_TIMEOUT;
        let secret = StaticSecret::random();
        let public = PublicKey::from(&secret);
        send(
            address,
            &[&[KIND_HELLO], public.as_bytes().as_slice()].concat(),
        )
        .await?;
        let hello = chunks.message(KIND_HELLO, deadline).await?;
        let mut keys = Keys::new(&secret, &hello).ok_or_else(|| lost("The key exchange failed"))?;
        match reply(&mut chunks, &mut keys, deadline).await? {
            Some(Reply::Ready { settings }) => Ok(Self {
                settings,
                address: address.to_string(),
                keys,
                chunks,
            }),
            _ => Err(unexpected()),
        }
    }

    async fn request(&mut self, request: Request<'_>, timeout: Duration) -> Result<Reply> {
        let text = serde_json::to_vec(&request).map_err(lost)?;
        let record = self.keys.encrypt(&text).ok_or_else(unexpected)?;
        send(&self.address, &record).await?;
        match reply(&mut self.chunks, &mut self.keys, Instant::now() + timeout).await? {
            Some(Reply::Error { error }) => Err(Error {
                message: error,
                lost: false,
            }),
            Some(reply) => Ok(reply),
            None => Err(unexpected()),
        }
    }

    /// The WiFi networks the Raspberry Pi can see
    pub async fn networks(&mut self) -> Result<Vec<Network>> {
        match self.request(Request::Networks, NETWORKS_TIMEOUT).await? {
            Reply::Networks { networks } => Ok(networks),
            _ => Err(unexpected()),
        }
    }

    /// Returns when the Raspberry Pi is on the WiFi, the setup is done after that
    pub async fn connect(
        &mut self,
        ssid: &str,
        password: &str,
        settings: &Settings,
    ) -> Result<Connected> {
        let request = Request::Connect {
            ssid,
            password,
            settings,
        };
        match self.request(request, CONNECT_TIMEOUT).await? {
            Reply::Connected { result } => Ok(result),
            _ => Err(unexpected()),
        }
    }
}

fn unexpected() -> Error {
    lost("The Raspberry Pi gave an answer that is not right")
}

/// Ends the connection, if there is one
pub async fn close() {
    if let Ok(handler) = blec::get_handler() {
        let _ = handler.disconnect_all().await;
    }
}

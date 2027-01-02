//! The protocol with the Raspberry Pi, `setup/protocol.go` describes it and has
//! the other side of it.

use aes_gcm::{
    Aes256Gcm, Nonce,
    aead::{Aead, KeyInit},
};
use hkdf::Hkdf;
use sha2::Sha256;
use x25519_dalek::{PublicKey, StaticSecret};

pub const KIND_HELLO: u8 = 1;
pub const KIND_RECORD: u8 = 2;

const CHUNK_FIRST: u8 = 0x80;
const CHUNK_LAST: u8 = 0x40;
const CHUNK_SEQ: u8 = 0x3f;
const CHUNK_SIZE: usize = 20;
const MAX_MESSAGE: usize = 4096;

const KEY_INFO: &[u8] = b"signalk-setup 2";

pub fn chunks(message: &[u8]) -> Vec<Vec<u8>> {
    let parts = message.chunks(CHUNK_SIZE - 1);
    let last = parts.len().saturating_sub(1);
    parts
        .enumerate()
        .map(|(seq, part)| {
            let mut header = seq as u8 & CHUNK_SEQ;
            if seq == 0 {
                header |= CHUNK_FIRST;
            }
            if seq == last {
                header |= CHUNK_LAST;
            }
            [&[header], part].concat()
        })
        .collect()
}

/// Puts the chunks together again
#[derive(Default)]
pub struct Assembler {
    message: Vec<u8>,
    seq: u8,
    active: bool,
}

impl Assembler {
    /// Returns the message when `chunk` is the last one of it. What does not fit
    /// is dropped up to the next first chunk.
    pub fn add(&mut self, chunk: &[u8]) -> Option<Vec<u8>> {
        let (&header, part) = chunk.split_first().filter(|(_, part)| !part.is_empty())?;
        if header & CHUNK_FIRST != 0 {
            *self = Self {
                active: true,
                ..Self::default()
            };
        }
        if !self.active
            || header & CHUNK_SEQ != self.seq
            || self.message.len() + part.len() > MAX_MESSAGE
        {
            self.active = false;
            return None;
        }
        self.message.extend_from_slice(part);
        self.seq = (self.seq + 1) & CHUNK_SEQ;
        if header & CHUNK_LAST == 0 {
            return None;
        }
        self.active = false;
        Some(std::mem::take(&mut self.message))
    }
}

/// The keys of one connection
pub struct Keys {
    seal: Aes256Gcm,
    open: Aes256Gcm,
    seal_count: u64,
    open_count: u64,
}

impl Keys {
    /// Does the key exchange with the public key of the Raspberry Pi
    pub fn new(secret: &StaticSecret, device: &[u8]) -> Option<Self> {
        let device = PublicKey::from(<[u8; 32]>::try_from(device).ok()?);
        let shared = secret.diffie_hellman(&device);
        if !shared.was_contributory() {
            return None;
        }
        let app = PublicKey::from(secret);
        let info = [KEY_INFO, app.as_bytes(), device.as_bytes()].concat();
        let mut keys = [0; 64];
        Hkdf::<Sha256>::new(None, shared.as_bytes())
            .expand(&info, &mut keys)
            .ok()?;
        Some(Self {
            seal: Aes256Gcm::new_from_slice(&keys[..32]).ok()?,
            open: Aes256Gcm::new_from_slice(&keys[32..]).ok()?,
            seal_count: 0,
            open_count: 0,
        })
    }

    /// Returns the record with `text` in it
    pub fn encrypt(&mut self, text: &[u8]) -> Option<Vec<u8>> {
        let sealed = self.seal.encrypt(&nonce(&mut self.seal_count), text).ok()?;
        Some([&[KIND_RECORD], sealed.as_slice()].concat())
    }

    /// Returns the text of a record, without its kind
    pub fn decrypt(&mut self, record: &[u8]) -> Option<Vec<u8>> {
        self.open.decrypt(&nonce(&mut self.open_count), record).ok()
    }
}

fn nonce(count: &mut u64) -> Nonce<aes_gcm::aead::consts::U12> {
    let mut nonce = [0; 12];
    nonce[4..].copy_from_slice(&count.to_be_bytes());
    *count += 1;
    nonce.into()
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn chunks_and_back() {
        for n in [1, 19, 20, 38, 39, 500, MAX_MESSAGE] {
            let message = vec![7; n];
            let mut assembler = Assembler::default();
            assert_eq!(assembler.add(&[5, 1, 2]), None);
            let chunks = chunks(&message);
            let (last, rest) = chunks.split_last().unwrap();
            for chunk in rest {
                assert_eq!(chunk.len(), CHUNK_SIZE);
                assert_eq!(assembler.add(chunk), None);
            }
            assert_eq!(assembler.add(last), Some(message));
        }
        let mut assembler = Assembler::default();
        let chunks = chunks(&[7; 50]);
        for i in [0, 2, 1, 2] {
            assert_eq!(assembler.add(&chunks[i]), None);
        }
    }

    /// `setup/protocol_test.go` has the same exchange
    #[test]
    fn known_exchange() {
        let device = PublicKey::from(&StaticSecret::from([1; 32]));
        let mut keys = Keys::new(&StaticSecret::from([2; 32]), device.as_bytes()).unwrap();
        let hex = |bytes: &[u8]| bytes.iter().map(|b| format!("{b:02x}")).collect::<String>();
        assert_eq!(
            hex(&keys.encrypt(b"to the device").unwrap()),
            "02747ac5ad6ddb19b2c6e817c019c38c7329115e9e80504baa1d7e34905a"
        );
        let record = "af265d2253efea4dcc027bb1f1dcf1b3cedf8c7527504030b484";
        let mut record: Vec<u8> = (0..record.len())
            .step_by(2)
            .map(|i| u8::from_str_radix(&record[i..i + 2], 16).unwrap())
            .collect();
        // It is the second one
        assert_eq!(keys.decrypt(&record), None);
        assert_eq!(keys.decrypt(&record).as_deref(), Some(&b"to the app"[..]));
        keys.open_count = 1;
        record[0] ^= 1;
        assert_eq!(keys.decrypt(&record), None);
        assert!(Keys::new(&StaticSecret::from([2; 32]), &[0; 32]).is_none());
    }
}

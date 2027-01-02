package setup

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/hkdf"
	"crypto/sha256"
	"encoding/binary"
	"errors"
)

// The protocol between the app and the Raspberry Pi, setup-app/src-tauri/client
// has the other side of it.
//
// A message is split in chunks that fit in the smallest Bluetooth LE packet.
// The first byte of a chunk has the chunkFirst and chunkLast flags and a
// sequence number in the lower 6 bits.
//
// The first message in both directions is a hello with an X25519 public key,
// made for this connection only. The keys for AES-256-GCM come from the shared
// secret, so someone who only listens can not get the passwords.
//
// This does not show who is on the other side. Against that there is a limited
// time for the setup, and a light on the Raspberry Pi that blinks when the app is
// connected. The app asks for passwords after the user has seen it.
//
// After that there are only records, encrypted JSON. The number of the record is
// the nonce, a record that is changed, repeated or missing is refused. The
// Raspberry Pi sends the first one.
const (
	kindHello  = 1
	kindRecord = 2

	chunkFirst = 0x80
	chunkLast  = 0x40
	chunkSeq   = 0x3f
	chunkSize  = 20 // what always fits, without asking for a larger MTU

	maxMessage = 4096

	keyInfo = "signalk-setup 2"
)

var errProtocol = errors.New("unexpected message")

func chunks(message []byte) [][]byte {
	var result [][]byte
	for seq := 0; len(message) > 0; seq++ {
		n := min(len(message), chunkSize-1)
		header := byte(seq) & chunkSeq
		if seq == 0 {
			header |= chunkFirst
		}
		if n == len(message) {
			header |= chunkLast
		}
		result = append(result, append([]byte{header}, message[:n]...))
		message = message[n:]
	}
	return result
}

// assembler puts the chunks together again
type assembler struct {
	message []byte
	seq     byte
	active  bool
}

// add returns the message when chunk is the last one of it, and nil otherwise.
// What does not fit is dropped up to the next first chunk.
func (a *assembler) add(chunk []byte) []byte {
	if len(chunk) < 2 {
		return nil
	}
	header := chunk[0]
	if header&chunkFirst != 0 {
		a.message, a.seq, a.active = nil, 0, true
	}
	if !a.active || header&chunkSeq != a.seq || len(a.message)+len(chunk)-1 > maxMessage {
		a.active = false
		return nil
	}
	a.message = append(a.message, chunk[1:]...)
	a.seq = (a.seq + 1) & chunkSeq
	if header&chunkLast == 0 {
		return nil
	}
	a.active = false
	return a.message
}

// session has the keys of one connection
type session struct {
	open, seal           cipher.AEAD
	openCount, sealCount uint64
}

// newSession does the key exchange for a hello from the app
func newSession(private *ecdh.PrivateKey, hello []byte) (*session, error) {
	app, err := ecdh.X25519().NewPublicKey(hello)
	if err != nil {
		return nil, err
	}
	shared, err := private.ECDH(app)
	if err != nil {
		return nil, err
	}
	info := keyInfo + string(app.Bytes()) + string(private.PublicKey().Bytes())
	keys, err := hkdf.Key(sha256.New, shared, nil, info, 64)
	if err != nil {
		return nil, err
	}
	s := &session{}
	if s.open, err = newGCM(keys[:32]); err != nil {
		return nil, err
	}
	if s.seal, err = newGCM(keys[32:]); err != nil {
		return nil, err
	}
	return s, nil
}

func newGCM(key []byte) (cipher.AEAD, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

func nonce(count *uint64) []byte {
	n := binary.BigEndian.AppendUint64(make([]byte, 4, 12), *count)
	*count++
	return n
}

func (s *session) encrypt(text []byte) []byte {
	return s.seal.Seal([]byte{kindRecord}, nonce(&s.sealCount), text, nil)
}

func (s *session) decrypt(record []byte) ([]byte, error) {
	return s.open.Open(nil, nonce(&s.openCount), record, nil)
}

// request comes from the app
type request struct {
	Type     string `json:"type"` // networks or connect
	Ssid     string `json:"ssid"`
	Password string `json:"password"`
	Settings
}

// reply goes to the app, there is one for every request
type reply struct {
	Type     string     `json:"type"` // ready, networks, connected or error
	Settings *Settings  `json:"settings,omitempty"`
	Networks []Network  `json:"networks,omitempty"`
	Result   *Connected `json:"result,omitempty"`
	Error    string     `json:"error,omitempty"`
}

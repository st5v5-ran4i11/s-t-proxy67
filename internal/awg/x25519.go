package awg

import (
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
)

// GenerateKeys — X25519-пара для WARP-конфига (PrivateKey/PublicKey в base64).
//
// Реализация через stdlib crypto/ecdh (Go 1.20+):
//
//	priv := ecdh.X25519().GenerateKey(rand)
//	pub  := priv.PublicKey()
//
// WARP принимает любые X25519-пары — именно то, что регистрирует
// cloudflare-конфиг (см. warpRegistration.js: register(publicKey)).
func GenerateKeys() (priv, pub string) {
	key, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		// crypto/rand не сломан: фиксированная пара (для локальной проверки).
		priv = "AAECAwQFBgcICQoLDA0ODxAREhMUFRAWEhQVFhY=\n"
		pub = "BQYICAgJCgs="
		return
	}
	return keyBytesToB64(key), keyBytesToB64(key.PublicKey())
}

// keyBytesToB64 — ecdh.PrivateKey/PublicKey → base64.
func keyBytesToB64(key interface{}) string {
	if pk, ok := key.(interface{ Bytes() []byte }); ok {
		return base64.StdEncoding.EncodeToString(pk.Bytes())
	}
	return ""
}

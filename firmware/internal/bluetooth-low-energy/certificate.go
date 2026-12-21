//go:build tamago

package bluetooth_low_energy

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"math/big"
	"time"

	"github.com/jeonghyeon-net/go-raspi5/kv"
)

// certificate returns the same one after every start, so that phones recognize
// the pedal. Only its key is stored.
func (b *Bluetooth) certificate() (c tls.Certificate, err error) {
	stored, err := b.db.Get("key")
	if err == kv.ErrNotFound {
		var key *ecdsa.PrivateKey
		if key, err = ecdsa.GenerateKey(elliptic.P256(), rand.Reader); err != nil {
			return c, err
		}
		if stored, err = key.Bytes(); err != nil {
			return c, err
		}
		err = b.db.Put("key", stored)
	}
	if err != nil {
		return c, err
	}
	key, err := ecdsa.ParseRawPrivateKey(elliptic.P256(), stored)
	if err != nil {
		return c, err
	}
	// The clock starts in 1970. Without rand the signature is always the same.
	t := &x509.Certificate{SerialNumber: big.NewInt(1), NotBefore: time.Unix(0, 0), NotAfter: time.Unix(1<<32, 0)}
	der, err := x509.CreateCertificate(nil, t, t, key.Public(), key)
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}, err
}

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
func (b *Bluetooth) certificate() (certificate tls.Certificate, err error) {
	stored, err := b.database.Get("key")
	if err == kv.ErrNotFound {
		var key *ecdsa.PrivateKey
		if key, err = ecdsa.GenerateKey(elliptic.P256(), rand.Reader); err != nil {
			return certificate, err
		}
		if stored, err = key.Bytes(); err != nil {
			return certificate, err
		}
		err = b.database.Put("key", stored)
	}
	if err != nil {
		return certificate, err
	}
	key, err := ecdsa.ParseRawPrivateKey(elliptic.P256(), stored)
	if err != nil {
		return certificate, err
	}
	// The clock starts in 1970. Without rand the signature is always the same.
	template := &x509.Certificate{SerialNumber: big.NewInt(1), NotBefore: time.Unix(0, 0), NotAfter: time.Unix(1<<32, 0)}
	der, err := x509.CreateCertificate(nil, template, template, key.Public(), key)
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}, err
}

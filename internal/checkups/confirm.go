package checkups

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"sync"
	"time"
)

// ConfirmationTTL is how long a confirmation may be used after the preflight issued it.
const ConfirmationTTL = 5 * time.Minute

var errConfirmation = errors.New("the confirmation is missing, has been used, has expired or is for another request; open the confirmation again")

// Confirmations issues and redeems the token that stands between a preflight and a run. A token is bound to one
// user, one cluster and one request, expires after five minutes and works once. It is an HMAC under a secret this
// process made, so another process, or a client that guessed, cannot make one.
type Confirmations struct {
	now    func() time.Time
	secret []byte
	mu     sync.Mutex
	used   map[string]time.Time
}

// NewConfirmations returns a store with a fresh secret.
func NewConfirmations(now func() time.Time) *Confirmations {
	secret := make([]byte, 32)
	if _, err := rand.Read(secret); err != nil {
		panic("no secure random source: " + err.Error())
	}
	return &Confirmations{now: now, secret: secret, used: map[string]time.Time{}}
}

func (c *Confirmations) mac(user, cluster string, req Request, expiry, nonce []byte) []byte {
	m := hmac.New(sha256.New, c.secret)
	for _, part := range [][]byte{[]byte(user), []byte(cluster), []byte(req.canonical()), expiry, nonce} {
		var n [4]byte
		binary.BigEndian.PutUint32(n[:], uint32(len(part)))
		m.Write(n[:])
		m.Write(part)
	}
	return m.Sum(nil)
}

// Issue makes a confirmation of this request for this user.
func (c *Confirmations) Issue(user, cluster string, req Request) string {
	expiry := make([]byte, 8)
	binary.BigEndian.PutUint64(expiry, uint64(c.now().Add(ConfirmationTTL).Unix()))
	nonce := make([]byte, 8)
	if _, err := rand.Read(nonce); err != nil {
		panic("no secure random source: " + err.Error())
	}
	token := append(append(append([]byte{}, expiry...), nonce...), c.mac(user, cluster, req, expiry, nonce)...)
	return base64.RawURLEncoding.EncodeToString(token)
}

// Redeem accepts a confirmation once, for the user, cluster and request it was issued for.
func (c *Confirmations) Redeem(token, user, cluster string, req Request) error {
	raw, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil || len(raw) != 8+8+sha256.Size {
		return errConfirmation
	}
	expiry, nonce, got := raw[:8], raw[8:16], raw[16:]
	if !hmac.Equal(got, c.mac(user, cluster, req, expiry, nonce)) {
		return errConfirmation
	}
	now := c.now()
	if now.Unix() > int64(binary.BigEndian.Uint64(expiry)) {
		return errConfirmation
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	for k, until := range c.used {
		if now.After(until) {
			delete(c.used, k)
		}
	}
	if _, again := c.used[string(got)]; again {
		return errConfirmation
	}
	c.used[string(got)] = now.Add(ConfirmationTTL + time.Minute)
	return nil
}

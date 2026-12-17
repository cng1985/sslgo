package notify

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sync"
)

type vault struct {
	path string
	mu   sync.Mutex
}

func (v *vault) aead(create bool) (cipher.AEAD, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	key, err := os.ReadFile(v.path)
	if os.IsNotExist(err) && create {
		key = make([]byte, 32)
		if _, err = rand.Read(key); err != nil {
			return nil, err
		}
		file, err := os.OpenFile(v.path, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0600)
		if err != nil {
			return nil, err
		}
		_, writeErr := file.Write(key)
		if err := file.Close(); err != nil {
			return nil, err
		}
		if writeErr != nil {
			return nil, writeErr
		}
	} else if err != nil {
		return nil, err
	}
	if len(key) != 32 {
		return nil, errors.New("通知密钥无效")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCMWithRandomNonce(block)
}

func (c Channel) binding() []byte {
	return []byte(fmt.Sprintf("%d:%s:%s:%d:%s", c.TenantID, c.Kind, c.SMTPHost, c.Port, c.Username))
}

func (v *vault) seal(c Channel, cred credentials) ([]byte, error) {
	a, err := v.aead(true)
	if err != nil {
		return nil, err
	}
	data, err := json.Marshal(cred)
	if err != nil {
		return nil, err
	}
	return a.Seal(nil, nil, data, c.binding()), nil
}

func (v *vault) open(c Channel) (credentials, error) {
	var cred credentials
	a, err := v.aead(false)
	if err != nil {
		return cred, err
	}
	data, err := a.Open(nil, nil, c.Ciphertext, c.binding())
	if err != nil {
		return cred, err
	}
	err = json.Unmarshal(data, &cred)
	return cred, err
}

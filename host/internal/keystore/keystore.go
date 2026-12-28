package keystore

import "errors"

var (
	ErrNotFound   = errors.New("secret not found")
	ErrUnreadable = errors.New("this app can't open the saved secret")
)

type Store interface {
	Get(name string) ([]byte, error)
	Set(name string, value []byte) error
	Delete(name string) error
}

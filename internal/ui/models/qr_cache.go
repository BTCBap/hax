package models

import "github.com/BTCBap/hax/internal/ui"

// qrCodeCache memoizes half-block QR rendering for the last data string.
// The pointer is shared across model copies so View can reuse the cached
// rendering without regenerating it every frame.
type qrCodeCache struct {
	data  string
	code  string
	err   error
	ready bool
}

func (c *qrCodeCache) get(data string) (string, error) {
	if c == nil {
		return ui.GenerateQRCodeHalfBlocks(data)
	}
	if c.ready && c.data == data {
		return c.code, c.err
	}
	code, err := ui.GenerateQRCodeHalfBlocks(data)
	*c = qrCodeCache{data: data, code: code, err: err, ready: true}
	return code, err
}

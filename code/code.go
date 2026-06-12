// Package code is used to encode and decode lsl scripts.
//
// An encoded source has several layers:
//
//	Outside: Base64 encoding.  Has a prefix of //64
//	Encryption: IV + Encrypted data.  IV always starts //@@
//	Compression: zlib commpression
//	PlainText
package code

import (
	"bytes"
	"compress/zlib"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"io"
)

// key is our fixed key.  This really doesn't need to be all that secure
// this code should never be published.
var key = []byte{
	0x9b, 0x43, 0xdd, 0xe5, 0x8f, 0xf8, 0x54, 0x32,
	0xa6, 0x58, 0x32, 0x21, 0x28, 0x27, 0x6e, 0xc9,
}

// iv is our fixed IV so we get reproducable results and can do comparisons.
var iv = []byte{
	'/', '/', '@', '@', 0x5a, 0x3e, 0x7a, 0xa0,
	0x3a, 0x92, 0x3c, 0x4d, 0x3b, 0xde, 0xad, 0xe6,
}

const (
	PlainText = iota // Do not encrypt
	Code1            // Encrypt with AES CFB
)

const (
	emagic = "//@@" // magic prefix for encrypted blocks
	bmagic = "//64" // magic prefix for base 64 encoded blocks
)

// Data is used to encrypt/decrpt data.  Encoded is set for Decryption
// and all the other fields are set for Encryption.
type Data struct {
	Decoded    []byte // The plain text
	Encoded    []byte // The encoded text
	Compress   bool   // Should we compress?
	Encryption int    // Type of encryption
}

func Decode(data []byte) ([]byte, error) {
	d := &Data{
		Encoded: data,
	}
	if err := d.Decode(); err != nil {
		return nil, err
	}
	return d.Decoded, nil
}

func Encode(data []byte) ([]byte, error) {
	d := &Data{
		Decoded:    data,
		Compress:   true,
		Encryption: Code1,
	}
	if err := d.Encode(); err != nil {
		return nil, err
	}
	return d.Encoded, nil
}

// Decode decodes the data in d.Encoded and places the decoded results in
// d.Decoded.
func (d *Data) Decode() error {
	d.Compress = false
	d.Encryption = PlainText
	if !bytes.HasPrefix(d.Encoded, []byte(bmagic)) {
		d.Decoded = d.Encoded
		return nil
	}
	ndata := d.Encoded[len(bmagic):]
	if x := bytes.IndexByte(ndata, '\n'); x >= 0 {
		ndata = ndata[:x]
	}
	ndata, err := base64.StdEncoding.DecodeString(string(ndata))
	if err != nil {
		d.Decoded = d.Encoded
		return nil
	}
	if !bytes.HasPrefix(ndata, []byte(emagic)) {
		if bytes.HasPrefix(ndata, []byte("//")) {
			d.Decoded = ndata
			return nil
		}
		z := bytes.NewBuffer(ndata)
		r, err := zlib.NewReader(z)
		if err != nil {
			// Not a zlib stream (the CMF/FLG header check failed), so
			// this is plaintext that happens not to start with "//".
			// A compressed stream always starts with byte 0x78, never
			// "//", so the fast path above cannot shadow this case.
			d.Decoded = ndata
			return nil
		}
		var b bytes.Buffer
		if _, err = io.Copy(&b, r); err != nil {
			return fmt.Errorf("cannot decode: %w", err)
		}
		d.Compress = true
		r.Close()
		ndata = b.Bytes()
		if !bytes.HasPrefix(ndata, []byte(emagic)) {
			d.Decoded = ndata
			return nil
		}
	}

	block, err := aes.NewCipher(key)
	if err != nil {
		return err
	}
	iv := ndata[:aes.BlockSize]
	ndata = ndata[aes.BlockSize:]
	stream := cipher.NewCFBDecrypter(block, iv)
	ddata := make([]byte, len(ndata))
	stream.XORKeyStream(ddata, ndata)
	d.Encryption = Code1
	d.Decoded = ddata
	if bytes.HasPrefix(ddata, []byte("//")) {
		return nil
	}

	z := bytes.NewBuffer(ddata)
	if r, err := zlib.NewReader(z); err == nil {
		var b bytes.Buffer
		if _, err := io.Copy(&b, r); err == nil {
			d.Compress = true
			r.Close()
			// A complete zlib stream is self-validating (Adler-32
			// checksum), so the decompressed bytes ARE the payload.
			// Do not require a "//" prefix here: that heuristic
			// discarded the source of any script that does not begin
			// with a comment, leaving the compressed bytes in Decoded.
			d.Decoded = b.Bytes()
		}
	}
	return nil
}

// Encode encodes the data in d.Decoded and places the encoded results in
// d.Encoded.  If d.Compress is true then decoded data is first compressed.
// If d.Encryption is not PlainText then the data is encrypted.
func (d *Data) Encode() error {
	data := d.Decoded
	if !d.Compress && d.Encryption == PlainText {
		d.Encoded = d.Decoded
	}
	if d.Compress {
		var z bytes.Buffer
		w := zlib.NewWriter(&z)
		w.Write(data)
		w.Close()
		data = z.Bytes()
	}
	if d.Encryption == Code1 {
		block, err := aes.NewCipher(key)
		if err != nil {
			return err
		}
		edata := make([]byte, aes.BlockSize+len(data))
		copy(edata[:aes.BlockSize], iv)
		if false {
			if _, err := io.ReadFull(rand.Reader, iv); err != nil {
				return err
			}
		}
		copy(iv, emagic)
		stream := cipher.NewCFBEncrypter(block, iv)
		stream.XORKeyStream(edata[aes.BlockSize:], data)
		data = edata
	}
	d.Encoded = append([]byte(bmagic), ([]byte)(base64.StdEncoding.EncodeToString(data))...)
	return nil
}

package lsl

import (
	"crypto"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
)

// rsaHash maps an LSL hash-algorithm name to its crypto.Hash, reporting ok for
// the algorithms llSignRSA / llVerifyRSA accept.
func rsaHash(algorithm string) (crypto.Hash, bool) {
	switch algorithm {
	case "sha1":
		return crypto.SHA1, true
	case "sha224":
		return crypto.SHA224, true
	case "sha256":
		return crypto.SHA256, true
	case "sha384":
		return crypto.SHA384, true
	case "sha512":
		return crypto.SHA512, true
	}
	return 0, false
}

// parseRSAPrivateKey parses a PEM private key (PKCS#1 "RSA PRIVATE KEY" or
// PKCS#8 "PRIVATE KEY"), returning nil on any failure.
func parseRSAPrivateKey(pemStr string) *rsa.PrivateKey {
	block, _ := pem.Decode([]byte(pemStr))
	if block == nil {
		return nil
	}
	if k, err := x509.ParsePKCS1PrivateKey(block.Bytes); err == nil {
		return k
	}
	if k, err := x509.ParsePKCS8PrivateKey(block.Bytes); err == nil {
		if rk, ok := k.(*rsa.PrivateKey); ok {
			return rk
		}
	}
	return nil
}

// parseRSAPublicKey parses a PEM public key (PKIX "PUBLIC KEY" or PKCS#1 "RSA
// PUBLIC KEY"), returning nil on any failure.
func parseRSAPublicKey(pemStr string) *rsa.PublicKey {
	block, _ := pem.Decode([]byte(pemStr))
	if block == nil {
		return nil
	}
	if k, err := x509.ParsePKIXPublicKey(block.Bytes); err == nil {
		if rk, ok := k.(*rsa.PublicKey); ok {
			return rk
		}
	}
	if k, err := x509.ParsePKCS1PublicKey(block.Bytes); err == nil {
		return k
	}
	return nil
}

// LLSignRSA returns the base64-encoded RSA PKCS#1 v1.5 signature of msg under
// the PEM private_key, hashing with the named algorithm (sha1/sha224/sha256/
// sha384/sha512).  An unrecognized algorithm or unparseable key yields "".
// PKCS#1 v1.5 is deterministic, so the signature matches SL exactly (in-world
// confirmed: signing "Hello, Avatar!" with sha1 and the wiki key example
// reproduces the documented signature).
func LLSignRSA(privateKey, msg, algorithm String) String {
	h, ok := rsaHash(string(algorithm))
	if !ok {
		return ""
	}
	key := parseRSAPrivateKey(string(privateKey))
	if key == nil {
		return ""
	}
	hh := h.New()
	hh.Write([]byte(string(msg)))
	sig, err := rsa.SignPKCS1v15(nil, key, h, hh.Sum(nil))
	if err != nil {
		return ""
	}
	return String(base64.StdEncoding.EncodeToString(sig))
}

// LLVerifyRSA reports whether signature (base64) is a valid RSA PKCS#1 v1.5
// signature of msg under the PEM public_key and named hash algorithm.  Returns
// TRUE (1) on success, FALSE (0) otherwise (including bad key/algorithm/base64).
func LLVerifyRSA(publicKey, msg, signature, algorithm String) Integer {
	h, ok := rsaHash(string(algorithm))
	if !ok {
		return 0
	}
	key := parseRSAPublicKey(string(publicKey))
	if key == nil {
		return 0
	}
	sig, err := base64.StdEncoding.DecodeString(string(signature))
	if err != nil {
		return 0
	}
	hh := h.New()
	hh.Write([]byte(string(msg)))
	if rsa.VerifyPKCS1v15(key, h, hh.Sum(nil), sig) == nil {
		return 1
	}
	return 0
}

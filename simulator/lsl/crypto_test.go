package lsl

import "testing"

// The RSA key pair and "Hello, Avatar!" example are from the LSL wiki
// (LlSignRSA); the expected signatures were produced with openssl (PKCS#1 v1.5,
// which is deterministic) and the sha1 value matches the wiki's truncated
// "SgqafXI/M70FJr5th0VR3U36L...O76Bg==".
const rsaPrivPEM = `-----BEGIN RSA PRIVATE KEY-----
MIIEogIBAAKCAQEAqxXSIhFHzYO9UNEUvMMXwhB4vf32fPirCxxV/w4m88jKPmFH
QQe9DOwj7illmvg+81vzBNGt+uNYy/2zFegUtwvxKCEioeoanRpPcvn9r/d/kXad
WL/DyKJwHbF1EtTfPAZSl6ZIBIYis8HQ/RAln3olS705AmCKBRkbz3cZ+dTzqX1v
7ohqqPPoCaXQFgLTMYnqU8ZTsq1Sl8BwKK735HPmKLCEjZaMn97lvzGHufY/JdRs
dwdRHqKnpe2w2c0AzNpQtjoRCnPtj7cFgCeztjAcbdtuS8ipJTEIuBLWHCVVXIlD
DQ6jJvIEW7tt+6kde/NUskRASd7Rtoy5AeS7cwIDAQABAoIBABwvix/7stWj55Oh
7oWuqoJZTlsWtP4fxaYd8/kCLt6o7NDcG+4VxUqUuNKq1UdzsINNWbsohD46KE3r
LQ7l3kvN1twioV8Ff370b7RkhSvxXX3sib2uUiYCxO/PZZdFpMVx0TeUuHauVpdA
zhpzB4+/gtd4hCTlHLf8S/2hBJGJA9e37Vo3MqXh43QRFTD8pgjb0mUWa4xJeZlz
3vGmQl0uMS04wX+r7Pq1HKs7gk93WeLrNhEQgRwUPgumrMGHey9eF1kDb14m3O7Z
qWU7MWWME2lxcUV0YT/iHPfvStvLHiEdi1z2TGKkMmlHX7RGpk7Js5GGQfeEKEsv
ihXuFmkCgYEA2y6V2+HCmViA8V1qY907z5dvG3ar9zbm3qfcJDJFoNOzDZNU0NRJ
eZu/LhwTHW7PArAuWhxh7ENu9Bhl5FjvMuyqrMPud1Tf0GsrYKQJITgbW6IC6w/N
a+2ZMm6VDCztS5MNNmWRCTTEecd4lnPLfyX9XYfUvUovzv5mM65Hzl0CgYEAx9Ly
RR1tkjgiIJHmpv95MkaHg4O4NZT0eiyykRz1qENESZOtJ00l+/p4vZSOdQjwPl+q
vjMhlZc9a2292UEy3BsBOPB/nJybLXBDFa0KYUCc3/aHGSgq+ZbUKNhdBq2c83hb
Dpw2ajHluLtXO7D4kDGvEDLPN+/19NElI6EL9A8CgYAVRu5xS/cyH69UvvbG/wEB
Y/f7OIf1FbVPxAfQ07iCpkppdPX018bSMVZbyYnpf4pE/olhYgP3hYxN0diCVEfU
L7lZ0CNkHi8j8mNhnErumJ2/RXj3DK+qXIRUqvt5FRtsDLhpoW508FRqZfzEzjTh
APUZkUgLoBoIBBYzyiVaWQKBgD3GvHmbmHVc/0f8c0drsedWIK0K+tct3ssqqGXu
gw/rA+CPVDfTRQv6qntJwyTxh3xxDRNSMW7S2/0rZ0cUPgoIGz+kMn+TdvH8Q/Ee
lxfr5tPinm+rmGWjOKIMCe53nA81RUlmB/iaxn9vA5ADrUS+53Vlj+SmPe7a/dVf
A5gHAoGAbS4sMlUkUd449PT33rqx26aNKkKLI9PLxgWE7YBfwzaUkG0MBryQqP5L
aIY2a+8ZvUeHxmY0oQfPQkH5KKbAaC0ozaXf+3qX0Gfkt8vxsh41ON5esr0tfcm2
BFdQrdBOACefo2kOFfdMSP6KWKI3HZMJAr9SDcAiL23IQZ/wl/c=
-----END RSA PRIVATE KEY-----`

const rsaPubPEM = `-----BEGIN PUBLIC KEY-----
MIIBIjANBgkqhkiG9w0BAQEFAAOCAQ8AMIIBCgKCAQEAqxXSIhFHzYO9UNEUvMMX
whB4vf32fPirCxxV/w4m88jKPmFHQQe9DOwj7illmvg+81vzBNGt+uNYy/2zFegU
twvxKCEioeoanRpPcvn9r/d/kXadWL/DyKJwHbF1EtTfPAZSl6ZIBIYis8HQ/RAl
n3olS705AmCKBRkbz3cZ+dTzqX1v7ohqqPPoCaXQFgLTMYnqU8ZTsq1Sl8BwKK73
5HPmKLCEjZaMn97lvzGHufY/JdRsdwdRHqKnpe2w2c0AzNpQtjoRCnPtj7cFgCez
tjAcbdtuS8ipJTEIuBLWHCVVXIlDDQ6jJvIEW7tt+6kde/NUskRASd7Rtoy5AeS7
cwIDAQAB
-----END PUBLIC KEY-----`

const sigSHA1 = "SgqafXI/M70FJr5th0VR3U36LVZ66XZja/Wu6WEL7f1ZE/CygfNZfzhluqFUyB29uGcP+ZENasDHcUb8kaIabQJU2mZQTzXgVCsamM9M90m0ozJQGxH7DXoZifv+rdwfOAPBMYC8Xp0MPK7EcFTl7aIzcJGH8sjopHEEiio8Yo/iS6SJ4yRsXIHDlAOXtarhW+Ok9U3NwYGTLBspEr9FESCLs3KZsfA0AH6Bu/hYtAvOvyqgWd+PgM9SSu/ca3ijbb1OryKHB996eqSRU1mWsln2Sx/iymYZQaOriUxo+IHCE81nFQHpVsU7Ie4jxAY+PhG0dyVwBEzdsIAxaO76Bg=="

const sigSHA256 = "gOCKqz5gcUjZX83r2NDg8YCDEZFSpgKB6vT0G7r8GFTDxb4bh1VTAPVBJPZZ1nDcGoOLwY3528OOKMZjzBxwTJOAr4T1rchhu5lZPpvZ54z5mkLyRQmU6I3DOl0zkAD2sbKzvM/3ocD4PW/gOBCWM0aXhcefuVZ6FE9SZjix1d2Z5vF36lkbnCamyeyafiQgIkja2ESTgsl1USWITN9HPZ+Ndxhl//JRGAFWpgprQDgJzHcgogg+JXABzINXw0HirKdHaayeDehVtLk3UcI96rFKLUmn14GsgMbz4Xxmth5/j1CjN3F7YRmryNELOOYXaQrLDufA+TtCrhyntnhiqg=="

func TestSignRSA(t *testing.T) {
	if got := LLSignRSA(rsaPrivPEM, "Hello, Avatar!", "sha1"); string(got) != sigSHA1 {
		t.Errorf("LLSignRSA sha1 = %q", got)
	}
	if got := LLSignRSA(rsaPrivPEM, "Hello, Avatar!", "sha256"); string(got) != sigSHA256 {
		t.Errorf("LLSignRSA sha256 = %q", got)
	}
	if got := LLSignRSA(rsaPrivPEM, "Hello, Avatar!", "bogus"); got != "" {
		t.Errorf("unknown algorithm = %q, want empty", got)
	}
	if got := LLSignRSA("not a key", "Hello, Avatar!", "sha1"); got != "" {
		t.Errorf("bad key = %q, want empty", got)
	}
}

func TestVerifyRSA(t *testing.T) {
	if got := LLVerifyRSA(rsaPubPEM, "Hello, Avatar!", String(sigSHA1), "sha1"); got != 1 {
		t.Errorf("valid sha1 signature: got %d, want 1", got)
	}
	if got := LLVerifyRSA(rsaPubPEM, "Hello, Avatar!", String(sigSHA256), "sha256"); got != 1 {
		t.Errorf("valid sha256 signature: got %d, want 1", got)
	}
	if got := LLVerifyRSA(rsaPubPEM, "Goodbye, Avatar!", String(sigSHA1), "sha1"); got != 0 {
		t.Errorf("wrong message: got %d, want 0", got)
	}
	if got := LLVerifyRSA(rsaPubPEM, "Hello, Avatar!", String(sigSHA1), "sha256"); got != 0 {
		t.Errorf("wrong algorithm: got %d, want 0", got)
	}
	if got := LLVerifyRSA(rsaPubPEM, "Hello, Avatar!", "bm90IGEgc2ln", "sha1"); got != 0 {
		t.Errorf("bad signature: got %d, want 0", got)
	}
	if got := LLVerifyRSA("not a key", "Hello, Avatar!", String(sigSHA1), "sha1"); got != 0 {
		t.Errorf("bad key: got %d, want 0", got)
	}
}

// Round trip: a signature this code produces verifies against the public key.
func TestSignVerifyRoundTrip(t *testing.T) {
	for _, algo := range []String{"sha1", "sha224", "sha256", "sha384", "sha512"} {
		sig := LLSignRSA(rsaPrivPEM, "round trip", algo)
		if sig == "" {
			t.Fatalf("sign with %s returned empty", algo)
		}
		if got := LLVerifyRSA(rsaPubPEM, "round trip", sig, algo); got != 1 {
			t.Errorf("round trip %s: verify got %d, want 1", algo, got)
		}
	}
}

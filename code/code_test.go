package code

import "testing"

const message = `// foo
Lorem ipsum dolor sit amet, consectetur adipiscing elit. Nam venenatis mauris quis dolor placerat tempus. Aliquam sed dictum diam. Proin molestie ornare eleifend. Aenean placerat elit sit amet viverra tempor. Donec vel porta eros. Aliquam quis risus lorem. Cras non est erat. Sed dapibus sodales neque, sit amet auctor lacus ornare non. Aliquam sed magna sed sem fringilla tincidunt ac eu neque.
`

func TestBasic(t *testing.T) {
	cipher, err := Encode([]byte(message))
	if err != nil {
		t.Fatal(err)
	}
	plain, err := Decode(cipher)
	if err != nil {
		t.Fatal(err)
	}
	got := string(plain)
	if got != message {
		t.Errorf("Got:\n%s\nWant:\n%s", got, message)
	}
}

func TestAll(t *testing.T) {
	var d Data
	d.Decoded = []byte(message)
	d.Compress = true
	d.Encryption = Code1
	if err := d.Encode(); err != nil {
		t.Fatal(err)
	}
	t.Logf("Compressed: %v", d.Compress)
	t.Logf("Encryption: %v", d.Encryption)
	t.Logf("Encoded %s", d.Encoded)
	d.Decoded = nil

	if err := d.Decode(); err != nil {
		t.Fatal(err)
	}
	if !d.Compress {
		t.Errorf("Compressed was not set")
	}
	if d.Encryption != Code1 {
		t.Errorf("Encryption was not set: %v", d.Encryption)
	}
	got := string(d.Decoded)
	if got != message {
		t.Errorf("Got %s", got)
	}
}

func TestCompression(t *testing.T) {
	var d Data
	d.Decoded = []byte(message)
	d.Compress = true
	if err := d.Encode(); err != nil {
		t.Fatal(err)
	}
	t.Logf("Compressed: %v", d.Compress)
	t.Logf("Encryption: %v", d.Encryption)
	t.Logf("Encoded %s", d.Encoded)
	d.Decoded = nil

	if err := d.Decode(); err != nil {
		t.Fatal(err)
	}
	if !d.Compress {
		t.Errorf("Compressed was not set")
	}
	if d.Encryption != PlainText {
		t.Errorf("Encryption was set")
	}
	got := string(d.Decoded)
	if got != message {
		t.Errorf("Got %s", got)
	}
}

func TestEncryption(t *testing.T) {
	var d Data
	d.Decoded = []byte(message)
	d.Encryption = Code1
	if err := d.Encode(); err != nil {
		t.Fatal(err)
	}
	t.Logf("Compressed: %v", d.Compress)
	t.Logf("Encryption: %v", d.Encryption)
	t.Logf("Encoded %s", d.Encoded)
	d.Decoded = nil

	if err := d.Decode(); err != nil {
		t.Fatal(err)
	}
	if d.Compress {
		t.Errorf("Compressed was set")
	}
	if d.Encryption != Code1 {
		t.Errorf("Encryption was not set")
	}
	got := string(d.Decoded)
	if got != message {
		t.Errorf("Got %s", got)
	}
}

func TestNone(t *testing.T) {
	var d Data
	d.Decoded = []byte(message)
	if err := d.Encode(); err != nil {
		t.Fatal(err)
	}
	d.Decoded = nil

	if err := d.Decode(); err != nil {
		t.Fatal(err)
	}
	if d.Compress {
		t.Errorf("Compressed is set")
	}
	if d.Encryption != PlainText {
		t.Errorf("Encryption was set")
	}
	got := string(d.Decoded)
	if got != message {
		t.Errorf("Got %s", got)
	}
}

func TestNoEncode(t *testing.T) {
	var d Data
	d.Encoded = []byte(message)
	d.Decoded = nil
	if err := d.Decode(); err != nil {
		t.Fatal(err)
	}
	if d.Compress {
		t.Errorf("Compressed is set")
	}
	if d.Encryption != PlainText {
		t.Errorf("Encryption was set")
	}
	got := string(d.Decoded)
	if got != message {
		t.Errorf("Got %s", got)
	}
}

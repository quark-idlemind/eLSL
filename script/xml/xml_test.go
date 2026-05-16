package xml

import (
	"bytes"
	"fmt"
	"os"
	"testing"
)

var _ = os.Stdout

var someXML = ([]byte)(`
<script>bad&worse</script>

`[:1])

func TestDecode(t *testing.T) {
	n, err := DecodeData(([]byte)(`
<key>value</key>
<!--A comment-->
<?xml
   version = "version_number"
   encoding = "encoding_declaration"
   standalone = "standalone_status"
?>
<!a directive>
Just some text
<script>bad&worse</script>
`))
	if err != nil {
		t.Fatal(err)
	}
	want := `
  CharData: "\n"
  <key> value
    CharData: "value"
  CharData: "\n"
  Comment: "A comment"
  CharData: "\n"
  ProcInst Target xml: "version = \"version_number\"\n   encoding = \"encoding_declaration\"\n   standalone = \"standalone_status\"\n"
  CharData: "\n"
  Directive: "a directive"
  CharData: "\nJust some text\n"
  <script> bad&worse
    CharData: "bad&worse"
  CharData: "\n"
`[1:]
	var buf bytes.Buffer
	n.Print(&buf, "")
	got := buf.String()
	if got != want {
		t.Errorf("Got:\n%sWant: %s\n", got, want)
	}
}

func TestValue(t *testing.T) {
	for _, tt := range []struct {
		xml   string
		value string
		ok    bool
	}{{
		xml:   "a string",
		value: "a string",
		ok:    true,
	}, {
		xml:   "<a>value</a>",
		value: "value",
		ok:    true,
	}, {
		xml: "<a></a>",
		ok:  true,
	}, {
		xml:   "<a><b>value</b></a>",
		value: "value",
		ok:    true,
	}, {
		xml: "<a><b></b></a>",
		ok:  true,
	}, {
		xml: "<a><b/></a>",
		ok:  true,
	}, {
		xml: "<a><b><c/></b></a>",
		ok:  true,
	}, {
		xml: "<a><b/><b/></a>",
	}, {
		xml: "<a><b>value1</b><b>value2</b></a>",
	}, {
		// nothing
	}} {
		n, err := DecodeData(([]byte)(tt.xml))
		if err != nil {
			t.Fatal(err)
		}
		value, ok := n.Value()
		if value != tt.value || ok != tt.ok {
			t.Errorf("XML %q:\nGot %q:%v want %q:%v", tt.xml, value, ok, tt.value, tt.ok)
		}
	}
}

func TestDecodeData(t *testing.T) {
	n, err := DecodeData(([]byte)(`
<map>
  <key>field1</key>
  <string>value1</string>
  <key>field2</key>
  <array>
    <string>line 1</string>
    <string>line 2</string>
  </array>
</map>
`))
	if err != nil {
		t.Fatal(err)
	}
	var buf1, buf2 bytes.Buffer
	n.Print(&buf1, "")
	n.Keep("StartElement")
	n.Print(&buf2, "")

	want1 := `  CharData: "\n"
  <map>
    CharData: "\n  "
    <key> field1
      CharData: "field1"
    CharData: "\n  "
    <string> value1
      CharData: "value1"
    CharData: "\n  "
    <key> field2
      CharData: "field2"
    CharData: "\n  "
    <array>
      CharData: "\n    "
      <string> line 1
        CharData: "line 1"
      CharData: "\n    "
      <string> line 2
        CharData: "line 2"
      CharData: "\n  "
    CharData: "\n"
  CharData: "\n"
`
	want2 := `  <map>
    <key> field1
    <string> value1
    <key> field2
    <array>
      <string> line 1
      <string> line 2
`

	got1 := buf1.String()
	got2 := buf2.String()
	if got1 != want1 {
		t.Errorf("Got Full:\n%sWant: %s\n", got1, want1)
	}
	if got2 != want2 {
		t.Errorf("Got Trimmed:\n%sWant:\n%s\n", got2, want2)
	}
}

var xmlData = ([]byte)(`
<map>
	<key>Field 1</key>
	<string>Value 1</string>
	<key>Field 1</key>
	<string>Value 2</string>
	<key>Field 2</key>
	<map>
		<key>sub1</key>
		<map>
			<key>sub2</key>
			<array>
				<string>one</string>
				<integer>two</integer>
			</array>
			<key>sub3</key>
			<map>
				<key>sub4</key>
				<map>
					<key>sub5</key>
					<string>depths</string>
				</map>
			</map>
		</map>
	</map>
	<key>Field 3</key>
	Some Text
	<key>Field 4a</key>
	<key>Field 4b</key>
	<string></string>
	<key>Field 5</key>
	<span>Spanner</span>
</map>
`)

func TestFindNode(t *testing.T) {
	n, err := DecodeData(xmlData)
	if err != nil {
		t.Fatal(err)
	}
	n.Strip("CharData")
	s3 := n.FindNode("key", "sub3")
	if s3 == nil {
		t.Fatal("node not found")
	}
	p, i := n.FindNodeIndex("key", "sub3")
	if p == nil {
		t.Fatalf("FindNodeIndex found nil, want %v", s3)
	}
	if len(p.Nodes) <= i {
		t.Fatalf("FindNodeIndex returned index %d into %d", i, len(p.Nodes))
	}
	if p.Nodes[i] != s3 {
		t.Errorf("FindNodeIndex found %v, want %v", p.Nodes[i], s3)
	}
}

func TestGetMap(t *testing.T) {
	n, err := DecodeData(xmlData)
	if err != nil {
		t.Fatal(err)
	}
	n.TrimSpace()
	if len(n.Nodes) == 1 {
		n = n.Nodes[0]
	}
	m := n.GetMap()
	n, ok := m.Lookup("Field 1")
	if !ok {
		t.Fatalf(`Lookup("Field 1") returned false, want true`)
	}
	if v, ok := n.Value(); !ok {
		t.Fatalf(`Lookup("Field 1") returned no value`)
	} else if v != "Value 1" {
		t.Fatalf(`Lookup("Field 1") returned %q, want %q`, v, "Value 1")
	}
	vals := m.LookupAll("Field 1")
	if len(vals) != 2 {
		t.Fatalf(`LookupAll("Field 1") got %d values, want %d`, len(vals), 2)
	}
	if v, _ := vals[0].Value(); v != "Value 1" {
		t.Fatalf(`LookupAll("Field 1") got first value %q want %q`, v, "Value 1")
	}
	if v, _ := vals[1].Value(); v != "Value 2" {
		t.Fatalf(`LookupAll("Field 1") got first value %q want %q`, v, "Value 2")
	}
	n, ok = m.Lookup("Field 2")
	if !ok {
		t.Fatalf(`Lookup("Field 2") returned false, want true`)
	}
	if n.Name.Local != "map" {
		t.Fatalf(`Lookup("Field 2") returned a %q, want %q`, n.Name.Local, "map")
	}
	n, ok = m.Lookup("Field 3")
	fmt.Printf("Field 3: %v %#v\n", ok, n)
	n, ok = m.Lookup("Field 4a")
	fmt.Printf("Field 4a: %v %#v\n", ok, n)
	n, ok = m.Lookup("Field 4b")
	fmt.Printf("Field 4b: %v %#v\n", ok, n)
	for _, e := range m.Elements {
		fmt.Printf("Element: %s\n", e.Key)
		v, ok := e.Value.Value()
		if ok {
			fmt.Printf("  Value: %q\n", v)
		} else if e.Value != nil {
			fmt.Printf("  Tree :\n")
			e.Value.Print(os.Stdout, "       : ")
		}
		// fmt.Printf("%s: %d:%s:%#v\n", e.Key, len(e.Value.Nodes), e.Value.Value(), e.Value)
	}
}

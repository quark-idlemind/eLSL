package simulator_test

import (
	"strings"
	"testing"

	"github.com/quark-idlemind/elsl/simulator"
)

// -- G20 Networking (simulated) ----------------------------------------------

// TestHTTPLoopback wires a server prim (grants a URL, echoes requests) and a
// client prim (requests that URL) through the in-process HTTP loopback.
func TestHTTPLoopback(t *testing.T) {
	const serverSrc = `string url;
	default {
		state_entry() { llRequestURL(); }
		http_request(key id, string method, string body) {
			if (method == URL_REQUEST_GRANTED) {
				url = body;
				llOwnerSay("URL:" + url);
			} else {
				llHTTPResponse(id, 200, "echo:" + body);
			}
		}
	}`
	server := simulator.DefaultObject()
	server.Base().Name = "Server"
	server.Base().Inventory = []simulator.InventoryItem{
		{Name: "s.lsl", Type: simulator.InventoryScript, Data: serverSrc},
	}
	var buf strings.Builder
	world := simulator.NewWorld()
	world.SetOutput(&buf)
	world.SetLoader(testLoader)
	world.StartObject(server.Base().Object)
	world.DrainAll() // server gets its URL

	url := capturedURL(buf.String())
	if url == "" {
		t.Fatal("server did not report a granted URL")
	}

	// A client prim posts to the server's URL and prints the response.
	const clientSrc = `default {
		state_entry() { llHTTPRequest("` + "URLHERE" + `", [HTTP_METHOD, "POST"], "ping"); }
		http_response(key id, integer status, list meta, string body) {
			llOwnerSay("RESP:" + (string)status + ":" + body);
		}
	}`
	client := simulator.DefaultObject()
	client.Base().Name = "Client"
	client.Base().Inventory = []simulator.InventoryItem{
		{Name: "c.lsl", Type: simulator.InventoryScript, Data: strings.Replace(clientSrc, "URLHERE", url, 1)},
	}
	world.StartObject(client.Base().Object)
	world.DrainAll()

	if got := buf.String(); !strings.Contains(got, "RESP:200:echo:ping") {
		t.Errorf("HTTP loopback: expected RESP:200:echo:ping, got %q", got)
	}
}

func capturedURL(out string) string {
	for _, line := range strings.Split(out, "\n") {
		if i := strings.Index(line, "URL:"); i >= 0 {
			return strings.TrimSpace(line[i+4:])
		}
	}
	return ""
}

func TestHTTPExternalCanned(t *testing.T) {
	// A request to a non-granted URL gets a canned 200 response, no real fetch.
	src := `default {
		state_entry() { llHTTPRequest("http://example.com/x", [], ""); }
		http_response(key id, integer status, list meta, string body) {
			llOwnerSay("status:" + (string)status);
		}
	}`
	prim := simulator.DefaultObject()
	sim, buf := p2sim(t, src, prim, simulator.NewWorld(prim.Base().Object))
	sim.DrainPending()
	if got := strings.TrimSpace(buf.String()); !strings.Contains(got, "status:200") {
		t.Errorf("external HTTP should get a canned 200, got %q", got)
	}
}

// TestEmailLoopback delivers an email between two in-world prims.
func TestEmailLoopback(t *testing.T) {
	const recvSrc = `default {
		email(string time, string addr, string subj, string body, integer n) {
			llOwnerSay("MAIL:" + subj + ":" + body);
		}
	}`
	receiver := simulator.DefaultObject()
	receiver.Base().Name = "Receiver"
	receiver.Base().Inventory = []simulator.InventoryItem{
		{Name: "r.lsl", Type: simulator.InventoryScript, Data: recvSrc},
	}
	rkey := receiver.Base().UUID

	var buf strings.Builder
	world := simulator.NewWorld()
	world.SetOutput(&buf)
	world.SetLoader(testLoader)
	world.StartObject(receiver.Base().Object)
	world.DrainAll()

	sender := simulator.DefaultObject()
	sender.Base().Name = "Sender"
	const sendSrc = `default { state_entry() {
		llEmail("RKEY@lsl.secondlife.com", "Hi", "there");
	} }`
	sender.Base().Inventory = []simulator.InventoryItem{
		{Name: "snd.lsl", Type: simulator.InventoryScript, Data: strings.Replace(sendSrc, "RKEY", rkey, 1)},
	}
	world.StartObject(sender.Base().Object)
	world.DrainAll()

	if got := buf.String(); !strings.Contains(got, "MAIL:Hi:there") {
		t.Errorf("email loopback: expected MAIL:Hi:there, got %q", got)
	}
}

func TestSimulatorData(t *testing.T) {
	src := `key q;
	default {
		state_entry() { q = llRequestSimulatorData(llGetRegionName(), DATA_SIM_STATUS); }
		dataserver(key id, string data) { if (id == q) llOwnerSay("sim:" + data); }
	}`
	prim := simulator.DefaultObject()
	sim, buf := p2sim(t, src, prim, simulator.NewWorld(prim.Base().Object))
	sim.DrainPending()
	if got := strings.TrimSpace(buf.String()); !strings.Contains(got, "sim:up") {
		t.Errorf("simulator data: got %q", got)
	}
}

// -- G21 Pathfinding ---------------------------------------------------------

func TestNavigateTo(t *testing.T) {
	src := `default {
		state_entry() { llNavigateTo(<50,60,22>, []); }
		path_update(integer t, list reserved) {
			if (t == PU_GOAL_REACHED) llOwnerSay("reached:" + (string)llGetPos());
		}
	}`
	prim := simulator.DefaultObject()
	sim, buf := p2sim(t, src, prim, simulator.NewWorld(prim.Base().Object))
	sim.DrainPending()
	if got := strings.TrimSpace(buf.String()); !strings.Contains(got, "reached:<50.00000, 60.00000, 22.00000>") {
		t.Errorf("navigateTo should reach the goal, got %q", got)
	}
}

func TestStaticPath(t *testing.T) {
	src := `default { state_entry() {
		list p = llGetStaticPath(<0,0,0>, <10,0,0>, 0.5, []);
		llOwnerSay("len:" + (string)llGetListLength(p));
		llOwnerSay("status:" + (string)llList2Integer(p, -1));
	} }`
	prim := simulator.DefaultObject()
	_, buf := p2sim(t, src, prim, simulator.NewWorld(prim.Base().Object))
	got := strings.TrimSpace(buf.String())
	if !strings.Contains(got, "len:3") || !strings.Contains(got, "status:0") {
		t.Errorf("staticPath: got %q", got)
	}
}

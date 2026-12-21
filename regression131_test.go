package main

// Regression for the 32-page + eight-image submission. All bytes are synthetic.
// This exercises the service boundary after extraction, not PDF.js, live model
// availability, network reachability, provider payload limits, or Apple APIs.
import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const (
	model131  = "mock-astronomy"
	page131   = "SYNTHETIC-PAGE-CONTENT"
	note131   = "LOCAL-NOTE-DO-NOT-SEND"
	answer131 = "SYNTHETIC-RESPONSE-CANARY"
)

// A tiny valid PDF is the original on disk. The fixture supplies the page
// strings separately, just as a completed UI extraction would. The eight JPEGs
// are distinct generated test patterns, not crops of an actual document.
func material131(t *testing.T) (Request, string, [][]byte) {
	t.Helper()
	pages := make([]string, 32)
	var pdf bytes.Buffer
	pdf.WriteString("%PDF-1.4\n")
	offsets := []int{0}
	obj := func(value string) {
		offsets = append(offsets, pdf.Len())
		fmt.Fprintf(&pdf, "%d 0 obj\n%s\nendobj\n", len(offsets)-1, value)
	}
	obj("<< /Type /Catalog /Pages 2 0 R >>")
	var kids strings.Builder
	for i := range pages {
		fmt.Fprintf(&kids, "%d 0 R ", 4+2*i)
	}
	obj(fmt.Sprintf("<< /Type /Pages /Count %d /Kids [%s] >>", len(pages), kids.String()))
	obj("<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>")
	var text strings.Builder
	var imgs [][]byte
	for i := range pages {
		n := i + 1
		pages[i] = fmt.Sprintf("%s-%02d. Proof. Add one to both sides.", page131, n)
		fmt.Fprintf(&text, "[页号 %d]\n%s\n", n, pages[i])
		obj(fmt.Sprintf("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 595 842] /Resources << /Font << /F 3 0 R >> >> /Contents %d 0 R >>", 5+2*i))
		ops := "BT /F 12 Tf 40 770 Td (" + pages[i] + ") Tj ET\n"
		obj(fmt.Sprintf("<< /Length %d >>\nstream\n%sendstream", len(ops), ops))
		if n%4 == 0 {
			m := image.NewGray(image.Rect(0, 0, 32, 24))
			for k := range m.Pix {
				m.Pix[k] = byte(k + n*7)
			}
			var img bytes.Buffer
			if err := jpeg.Encode(&img, m, nil); err != nil {
				t.Fatal(err)
			}
			imgs = append(imgs, img.Bytes())
		}
	}
	start := pdf.Len()
	fmt.Fprintf(&pdf, "xref\n0 %d\n0000000000 65535 f \n", len(offsets))
	for _, off := range offsets[1:] {
		fmt.Fprintf(&pdf, "%010d 00000 n \n", off)
	}
	fmt.Fprintf(&pdf, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(offsets), start)
	return Request{Action: "import", Name: "synthetic.pdf", Title: "Synthetic regression", File: pdf.Bytes(), Pages: pages}, text.String(), imgs
}

func checkSubmission131(t *testing.T, r *http.Request, prompt string, imgs [][]byte, b siwcBook) {
	t.Helper()
	if r.Method != http.MethodPost || r.Header.Get("Content-Type") != "application/json" || r.Header.Get("Accept") != "text/event-stream" {
		t.Fatal("bad inference transport headers")
	}
	defer r.Body.Close()
	data, err := io.ReadAll(r.Body)
	if err != nil {
		t.Fatal("request body unreadable")
	}
	for _, s := range []string{b.Accounts[0].Tokens.Access, b.Accounts[0].Tokens.Identity, b.Accounts[0].Tokens.Refresh, b.Host, note131, "%PDF-1.4"} {
		if bytes.Contains(data, []byte(s)) {
			t.Fatal("unexpected private field in body")
		}
	}
	var body struct {
		Model         string
		Store, Stream *bool
		Input         []struct {
			Role    string
			Content []struct {
				Type, Text string
				Image      string `json:"image_url"`
			}
		}
	}
	if json.Unmarshal(data, &body) != nil || body.Model != model131 ||
		body.Store == nil || *body.Store || body.Stream == nil || !*body.Stream ||
		len(body.Input) != 1 || body.Input[0].Role != "user" {
		t.Fatal("wrong model, flags, or message envelope")
	}
	parts := body.Input[0].Content
	if len(parts) != 9 || parts[0].Type != "input_text" || parts[0].Text != prompt || strings.Count(parts[0].Text, page131) != 32 {
		t.Fatal("confirmed text, page count, or part count changed")
	}
	for i, part := range parts[1:] {
		const prefix = "data:image/jpeg;base64,"
		if part.Type != "input_image" || !strings.HasPrefix(part.Image, prefix) {
			t.Fatal("invalid image input")
		}
		decoded, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(part.Image, prefix))
		if err != nil || !bytes.Equal(decoded, imgs[i]) {
			t.Fatal("changed image or image order")
		}
		if _, err = jpeg.Decode(bytes.NewReader(decoded)); err != nil {
			t.Fatal("invalid JPEG")
		}
	}
}

// Force cancellation while a terminal event is in transit, without sleeps or
// a background process. The body still supplies a syntactically complete event.
type cancelReader131 struct {
	cancel context.CancelFunc
	src    io.Reader
}

func (r cancelReader131) Read(p []byte) (int, error) { r.cancel(); return r.src.Read(p) }

func TestRegression131Multimodal(t *testing.T) {
	siwcOffline(t)
	clearCatalog()
	old := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = old; clearCatalog() })
	client := newHubTest(t)
	dir := client.h.dir
	b := syntheticBook()
	saveAccount := func() {
		t.Helper()
		if err := b.save(filepath.Dir(dir)); err != nil {
			t.Fatal(err)
		}
	}
	doc, prompt, imgs := material131(t)
	ctx := context.Background()
	get, post := 0, 0
	var reply func() *http.Response
	http.DefaultTransport = planFakeTransport(func(r *http.Request) (*http.Response, error) {
		t := client.t
		if r.Header.Get("Authorization") != "Bearer "+b.Accounts[0].Tokens.Access {
			t.Fatal("wrong authorization")
		}
		switch r.URL.String() {
		case "https://api.openai.com/v1/models":
			get++
			if r.Method != "GET" || r.Body != nil && r.Body != http.NoBody {
				t.Fatal("catalog received material")
			}
			return planReply(200, "application/json", `{"models":[{"slug":"mock-astronomy","display_name":"Synthetic model","visibility":"list"},{"slug":"unlisted","visibility":"hidden"}]}`), nil
		case "https://api.openai.com/v1/responses":
			post++
			if reply == nil {
				t.Fatal("unexpected or repeated inference")
			}
			checkSubmission131(t, r, prompt, imgs, b)
			f := reply
			reply = nil
			return f(), nil
		default:
			t.Fatal("unapproved destination")
		}
		return nil, context.Canceled
	})
	var addition struct{ ID string }
	client.request(doc, 200, &addition)
	id := addition.ID
	client.request(Request{Action: "note", ID: id, Note: note131}, 200, nil)
	initial := client.load(id)
	original, err := os.ReadFile(client.h.path(id, ".json"))
	if err != nil {
		t.Fatal(err)
	}
	untouched := func() {
		t := client.t
		t.Helper()
		for ext, want := range map[string][]byte{".json": original, ".source": doc.File} {
			data, err := os.ReadFile(client.h.path(id, ext))
			if err != nil || !bytes.Equal(data, want) {
				t.Fatalf("unexpected change to %s", ext)
			}
		}
	}
	catalog := Request{Action: "plan-models", Profile: b.Active}
	ask := Request{Action: "plan-read", Profile: b.Active, Model: model131, Prompt: prompt, Images: imgs}
	b.Accounts[0].Tokens.Scope = "openid"
	saveAccount()
	client.request(catalog, 400, nil)
	if get != 0 || post != 0 {
		t.Fatal("identity-only session sent request")
	}
	b.Accounts[0].Tokens.Scope = siwcScopes
	saveAccount()
	client.request(catalog, 200, nil)
	client.request(ask, 400, nil)
	ask.Confirmed = true
	stale := ask
	stale.Profile = "other"
	client.request(stale, 400, nil)
	stale = ask
	stale.Model = "unlisted"
	client.request(stale, 400, nil)
	if get != 1 || post != 0 {
		t.Fatal("missing confirmation, wrong account or hidden model submitted data")
	}
	untouched()

	a := testReadingMap()
	a.Summary = answer131
	a.Branches[3].Items[0].Quote = doc.Pages[31]
	a.Branches[3].Items[0].Page = 32
	raw, _ := json.Marshal(a)
	terminal, _ := json.Marshal(Map{
		"type": "response.completed",
		"response": Map{
			"object": "response", "status": "completed",
			"output": []Map{{
				"type": "message", "role": "assistant", "status": "completed",
				"content": []Map{{"type": "output_text", "text": string(raw)}},
			}},
		},
	})
	partial := "data: {\"type\":\"response.output_text.delta\",\"delta\":\"" + answer131 + "\"}\n\n"
	complete := "event: response.completed\r\ndata: " + string(terminal) + "\r\n\r\n"
	echo := strings.Join([]string{note131, page131, answer131, b.Accounts[0].Tokens.Access, b.Accounts[0].Tokens.Refresh}, " ")
	for _, v := range []struct {
		name        string
		code        int
		media, body string
	}{
		{"html", 200, "text/html", "<html>" + echo + "</html>"},
		{"nonstream_error", 200, "application/json", `{"error":{"message":"` + echo + `"}}`},
		{"proxy", 502, "text/html", "<html>" + echo + "</html>"},
		{"quota", 429, "application/json", `{"error":{"code":"subscription_sharing_usage_limit_exceeded","message":"` + echo + `"}}`},
		{"truncated", 200, "text/event-stream", partial},
		{"cancelled", 200, "text/event-stream", partial + "data: {\"type\":\"response.cancelled\"}\n\n"},
	} {
		t.Run(v.name, func(t *testing.T) {
			previous := client.t
			client.t = t
			defer func() { client.t = previous }()
			client.request(catalog, 200, nil)
			before := post
			reply = func() *http.Response { return planReply(v.code, v.media, v.body) }
			result := client.request(ask, 400, nil)
			var payload Map
			if json.Unmarshal(result, &payload) != nil || payload["error"] == nil || payload["text"] != nil {
				t.Fatal("bad failure envelope")
			}
			for _, canary := range strings.Fields(echo) {
				if bytes.Contains(result, []byte(canary)) {
					t.Fatal("diagnosis leaked private or upstream data")
				}
			}
			if post != before+1 {
				t.Fatal("inference count")
			}
			untouched()
		})
	}
	client.request(catalog, 200, nil)
	cancelled, cancel := context.WithCancel(ctx)
	defer cancel()
	reply = func() *http.Response {
		response := planReply(200, "text/event-stream", "")
		response.Body = io.NopCloser(io.MultiReader(strings.NewReader(partial), cancelReader131{cancel, strings.NewReader(complete)}))
		return response
	}
	before := post
	got, err := client.h.run(cancelled, ask)
	if !errors.Is(err, context.Canceled) || got != nil || post != before+1 {
		t.Fatal("accepted terminal output after cancellation")
	}
	untouched()

	client.request(catalog, 200, nil)
	reply = func() *http.Response { return planReply(200, "text/event-stream; charset=utf-8", complete) }
	var response struct{ Text string }
	client.request(ask, 200, &response)
	if response.Text != string(raw) || post != before+2 {
		t.Fatal("terminal message not returned exactly once")
	}
	untouched()
	client.start(dir)
	persisted := client.load(id)
	if persisted.Revision != initial.Revision || persisted.Note != note131 {
		t.Fatal("unexpected commit across restart")
	}
	commit := Request{Action: "apply", ID: id, Mode: "plan", Revision: initial.Revision, Raw: response.Text}
	bad := commit
	bad.Raw = `{"summary":"missing branches"}`
	client.request(bad, 400, nil)
	untouched()
	client.request(commit, 200, nil)
	client.request(commit, 400, nil)
	client.start(dir)
	persisted = client.load(id)
	if persisted.Revision != initial.Revision+1 || persisted.Mode != "plan" || persisted.Note != note131 ||
		len(persisted.Data.Branches) != 7 || persisted.Data.Summary != answer131 ||
		persisted.Data.Branches[3].Items[0].Quote != doc.Pages[31] || persisted.Data.Branches[3].Items[0].Page != 32 {
		t.Fatal("explicit commit did not preserve validated output, note or reference")
	}
}

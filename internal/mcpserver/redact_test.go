package mcpserver

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	appstore "github.com/AriOliv/whatsapp-mcp/internal/store"
)

const testCard = "4111 1111 1111 1111"

// The middleware must mask both copies of a result, and errors too.
func TestRedactResults(t *testing.T) {
	ctx := context.Background()
	s := mcp.NewServer(&mcp.Implementation{Name: "t"}, nil)
	s.AddReceivingMiddleware(redactResults)
	mcp.AddTool(s, &mcp.Tool{Name: "ok"}, func(context.Context, *mcp.CallToolRequest, emptyArgs) (*mcp.CallToolResult, any, error) {
		return done(map[string]string{"body": testCard}, nil)
	})
	mcp.AddTool(s, &mcp.Tool{Name: "fail"}, func(context.Context, *mcp.CallToolRequest, emptyArgs) (*mcp.CallToolResult, any, error) {
		return done(nil, errors.New("bad "+testCard))
	})
	a, b := mcp.NewInMemoryTransports()
	if _, err := s.Connect(ctx, a, nil); err != nil {
		t.Fatal(err)
	}
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "c"}, nil).Connect(ctx, b, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer cs.Close()
	for _, name := range []string{"ok", "fail"} {
		res, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: name})
		if err != nil {
			t.Fatal(err)
		}
		raw, _ := json.Marshal(res)
		if strings.Contains(string(raw), "1111") || !strings.Contains(string(raw), "card number hidden") {
			t.Errorf("%s: %s", name, raw)
		}
	}
}

func TestViewsMaskBeforeTruncating(t *testing.T) {
	body := strings.Repeat("x", 110) + " " + testCard
	v := newChatsView([]appstore.Chat{{JID: "a"}}, map[string]appstore.Message{"a": {Body: body}}, nil)
	if strings.Contains(v.Chats[0].Preview, "4111") {
		t.Errorf("preview shows part of a card: %q", v.Chats[0].Preview)
	}
	m := newMessagesView(chatRef{JID: "a"}, []appstore.Message{{Body: "123"}, {Body: testCard}}, nil, false)
	if m.Msgs[0].Body == "123" || strings.Contains(m.Msgs[1].Body, "1111") {
		t.Errorf("messages not masked: %+v", m.Msgs)
	}
}

func TestMediaDownloadIsOffByDefault(t *testing.T) {
	for v, want := range map[string]bool{"": false, "false": false, "1": false, "true": true} {
		t.Setenv("WA_ALLOW_MEDIA_DOWNLOAD", v)
		if got := mediaDownloadAllowed(); got != want {
			t.Errorf("%q: allowed = %v, want %v", v, got, want)
		}
	}
	t.Setenv("WA_ALLOW_MEDIA_DOWNLOAD", "")
	ctx := context.Background()
	a, b := mcp.NewInMemoryTransports()
	// A nil manager: the call must be refused before it is touched.
	if _, err := Build(nil).Connect(ctx, a, nil); err != nil {
		t.Fatal(err)
	}
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "c"}, nil).Connect(ctx, b, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer cs.Close()
	res, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "whatsapp_download_media", Arguments: map[string]any{"id": "x"}})
	if err != nil {
		t.Fatal(err)
	}
	if !res.IsError || !strings.Contains(resultText(res), "media download is off") {
		t.Errorf("download not refused: %q", resultText(res))
	}
}

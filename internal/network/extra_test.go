package network

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestClientListPostsSearchAndRealm(t *testing.T) {
	var gotQuery string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotQuery = r.URL.RawQuery
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`[]`))
	}))
	defer srv.Close()

	c := NewClient(srv.URL)
	if _, err := c.ListPosts(context.Background(), Query{
		QueryString: "island",
		Realm:       "general",
		OnlyMedia:   true,
	}); err != nil {
		t.Fatalf("ListPosts: %v", err)
	}
	for _, want := range []string{"query=island", "realm=general", "media=true"} {
		if !strings.Contains(gotQuery, want) {
			t.Errorf("query %q missing %q", gotQuery, want)
		}
	}
}

func TestClientPublicRealmsAndGetRealm(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/passport/realms/public":
			if !strings.Contains(r.URL.RawQuery, "query=solar") {
				t.Errorf("realms query = %q, want query=solar", r.URL.RawQuery)
			}
			w.Header().Set("X-Total", "1")
			w.Write([]byte(`[{"id":"r1","slug":"solar","name":"Solar Hub","description":"Community space","is_community":true,"boost_level":2}]`))
		case "/passport/realms/solar":
			w.Write([]byte(`{"id":"r1","slug":"solar","name":"Solar Hub","description":"Community space","is_community":true,"boost_level":2}`))
		default:
			t.Errorf("unexpected path %q", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	c := NewClient(srv.URL)
	page, err := c.ListPublicRealms(context.Background(), "solar", 0, 10)
	if err != nil {
		t.Fatalf("ListPublicRealms: %v", err)
	}
	if page.Total != 1 || len(page.Realms) != 1 || page.Realms[0].DisplayName() != "Solar Hub" || page.Realms[0].BoostLevel != 2 {
		t.Fatalf("unexpected realms page: %+v", page)
	}
	realm, err := c.GetRealm(context.Background(), "solar")
	if err != nil {
		t.Fatalf("GetRealm: %v", err)
	}
	if realm.Slug != "solar" {
		t.Errorf("realm slug = %q, want solar", realm.Slug)
	}
}

func TestClientPublicAccountEndpoints(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/passport/accounts/icat/statuses":
			w.Write([]byte(`{"id":"s1","is_online":true,"is_idle":false,"label":"Coding","symbol":"💻"}`))
		case "/passport/accounts/icat/badges":
			w.Write([]byte(`[{"id":"b1","type":"founder","label":"Founder","caption":"Early member"}]`))
		case "/passport/accounts/icat/board":
			w.Write([]byte(`[{"id":"w1","order":1,"kind":0,"widget_key":"bio","is_enabled":true}]`))
		case "/passport/accounts/icat/credits":
			w.Write([]byte(`123.5`))
		case "/passport/accounts/icat/timeline":
			w.Header().Set("X-Total", "1")
			w.Write([]byte(`[{"id":"t1","created_at":"2026-12-31T10:00:00Z","event_type":0,"status":{"label":"Hello","symbol":"✨"}}]`))
		default:
			t.Errorf("unexpected path %q", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	c := NewClient(srv.URL)
	st, err := c.GetAccountStatus(context.Background(), "icat")
	if err != nil || !st.IsOnline || st.Label != "Coding" {
		t.Fatalf("GetAccountStatus: %+v, err=%v", st, err)
	}
	badges, err := c.GetAccountBadges(context.Background(), "icat")
	if err != nil || len(badges) != 1 || badges[0].DisplayLabel() != "Founder" {
		t.Fatalf("GetAccountBadges: %+v, err=%v", badges, err)
	}
	board, err := c.GetAccountBoard(context.Background(), "icat")
	if err != nil || len(board) != 1 || board[0].WidgetKey != "bio" {
		t.Fatalf("GetAccountBoard: %+v, err=%v", board, err)
	}
	credits, err := c.GetAccountCredits(context.Background(), "icat")
	if err != nil || credits != 123.5 {
		t.Fatalf("GetAccountCredits: %v, err=%v", credits, err)
	}
	tl, err := c.ListAccountTimeline(context.Background(), "icat", 0, 10)
	if err != nil || tl.Total != 1 || len(tl.Items) != 1 {
		t.Fatalf("ListAccountTimeline: %+v, err=%v", tl, err)
	}
}

func TestClientAuthHeaderAndWalletAndRealmDetail(t *testing.T) {
	var gotAuth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/stargate/wallets/all":
			w.Write([]byte(`[{"id":"w1","name":"Main","is_primary":true,"pockets":[{"currency":"points","amount":50}]}]`))
		case "/stargate/wallets/transactions":
			w.Write([]byte(`[{"id":"t1","amount":5,"currency":"points","status":2,"remarks":"Tip"}]`))
		case "/stargate/wallets/transactions/t1":
			w.Write([]byte(`{"id":"t1","amount":5,"currency":"points","status":2,"remarks":"Tip"}`))
		case "/stargate/wallets/funds":
			w.Write([]byte(`[{"id":"f1","message":"Pool","currency":"golds","total_amount":10,"is_raising":true,"target_amount":10,"raised_amount":3}]`))
		case "/stargate/wallets/orders":
			w.Write([]byte(`[{"id":"o1","remarks":"Pack","currency":"points","amount":20,"status":1}]`))
		case "/passport/realms/solar/boosts":
			w.Write([]byte(`{"boost_level":3}`))
		case "/passport/realms/solar/labels":
			w.Write([]byte(`[{"id":"l1","name":"Updates"}]`))
		case "/passport/realms/solar/members":
			w.Write([]byte(`[{"id":"m1","nick":"Bob"}]`))
		default:
			t.Errorf("unexpected path %q", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	c := NewClient(srv.URL)
	c.Token = "secret-token"
	ws, err := c.ListWallets(context.Background())
	if err != nil || len(ws) != 1 || ws[0].PocketAmount("points") != 50 {
		t.Fatalf("ListWallets: %+v, err=%v", ws, err)
	}
	if gotAuth != "Bearer secret-token" {
		t.Errorf("Authorization = %q, want Bearer secret-token", gotAuth)
	}
	if txs, err := c.ListTransactions(context.Background(), 0, 10); err != nil || len(txs) != 1 ||
		txs[0].Status != 2 || txs[0].Remarks != "Tip" {
		t.Fatalf("ListTransactions: %+v, err=%v", txs, err)
	}
	if tx, err := c.GetTransaction(context.Background(), "t1"); err != nil || tx.ID != "t1" || tx.Remarks != "Tip" {
		t.Fatalf("GetTransaction: %+v, err=%v", tx, err)
	}
	if funds, err := c.ListWalletFunds(context.Background(), 0, 10); err != nil || len(funds) != 1 ||
		funds[0].RaisedAmount != 3 || funds[0].TargetAmount != 10 || !funds[0].IsRaising {
		t.Fatalf("ListWalletFunds: %+v, err=%v", funds, err)
	}
	if orders, err := c.ListWalletOrders(context.Background(), 0, 10); err != nil || len(orders) != 1 ||
		orders[0].Status != 1 || orders[0].Remarks != "Pack" {
		t.Fatalf("ListWalletOrders: %+v, err=%v", orders, err)
	}
	if st, err := c.GetRealmBoostStatus(context.Background(), "solar"); err != nil || st.BoostLevel != 3 {
		t.Fatalf("GetRealmBoostStatus: %+v, err=%v", st, err)
	}
	if lbs, err := c.ListRealmLabels(context.Background(), "solar"); err != nil || len(lbs) != 1 {
		t.Fatalf("ListRealmLabels: %+v, err=%v", lbs, err)
	}
	if mems, err := c.ListRealmMembers(context.Background(), "solar", 0, 10); err != nil || mems[0].DisplayName() != "Bob" {
		t.Fatalf("ListRealmMembers: %+v, err=%v", mems, err)
	}
}

func TestClientChatNotificationsAndCompose(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/messager/chat":
			w.Write([]byte(`[{"id":"r1","name":"Lobby"}]`))
		case r.Method == http.MethodGet && r.URL.Path == "/messager/chat/r1/messages":
			w.Write([]byte(`[{"id":"m1","room_id":"r1","content":"hi"}]`))
		case r.Method == http.MethodPost && r.URL.Path == "/messager/chat/r1/messages":
			w.Write([]byte(`{"id":"m2","room_id":"r1","content":"yo"}`))
		case r.Method == http.MethodGet && r.URL.Path == "/passport/notifications":
			w.Write([]byte(`[{"id":"n1","title":"Ping","body":"Hello"}]`))
		case r.Method == http.MethodPost && r.URL.Path == "/passport/notifications/n1/read":
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodPost && r.URL.Path == "/sphere/posts":
			w.Write([]byte(`{"id":"p-new","title":"Hi","content":"Body"}`))
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	c := NewClient(srv.URL)
	c.Token = "tok"
	if rooms, err := c.ListChatRooms(context.Background()); err != nil || len(rooms) != 1 || rooms[0].DisplayName() != "Lobby" {
		t.Fatalf("ListChatRooms: %+v, err=%v", rooms, err)
	}
	if msgs, err := c.ListChatMessages(context.Background(), "r1", 0, 10); err != nil || len(msgs) != 1 {
		t.Fatalf("ListChatMessages: %+v, err=%v", msgs, err)
	}
	if msg, err := c.SendChatMessage(context.Background(), "r1", "yo"); err != nil || msg.ID != "m2" {
		t.Fatalf("SendChatMessage: %+v, err=%v", msg, err)
	}
	if ns, err := c.ListNotifications(context.Background(), 0, 10); err != nil || len(ns) != 1 {
		t.Fatalf("ListNotifications: %+v, err=%v", ns, err)
	}
	if err := c.MarkNotificationRead(context.Background(), "n1"); err != nil {
		t.Fatalf("MarkNotificationRead: %v", err)
	}
	if p, err := c.CreatePost(context.Background(), CreatePostRequest{Title: "Hi", Content: "Body"}); err != nil || p.ID != "p-new" {
		t.Fatalf("CreatePost: %+v, err=%v", p, err)
	}
}

func TestClientRichChatEndpoints(t *testing.T) {
	var gotMethod, gotPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod, gotPath = r.Method, r.URL.Path
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/messager/chat":
			// Real DysonNetwork envelope: {"rooms": [...], "groups": [...]}
			w.Write([]byte(`{
				"rooms": [
					{"id":"r-dm","type":1,"members":[
						{"id":"m-me","account_id":"u-me","account":{"id":"u-me","name":"me","nick":"Me"}},
						{"id":"m-peer","account_id":"u-alice","account":{"id":"u-alice","name":"alice","nick":"Alice"}}
					]},
					{"id":"r-grp","name":"Solar Dev","type":0,"is_public":true}
				],
				"groups": [
					{"id":"g1","name":"Work","order":0,"room_ids":["r-grp"]}
				]
			}`))
		case r.Method == http.MethodGet && r.URL.Path == "/messager/chat/unread":
			w.Write([]byte(`7`))
		case r.Method == http.MethodGet && r.URL.Path == "/messager/chat/summary":
			w.Write([]byte(`{
				"r-dm": {"unread_count":2,"has_unread":true,"last_message":{"id":"msg1","chat_room_id":"r-dm","content":"Hey there","created_at":"2026-12-31T10:00:00Z"}}
			}`))
		case r.Method == http.MethodPost && r.URL.Path == "/messager/chat/read-all":
			w.WriteHeader(http.StatusOK)
		case r.Method == http.MethodGet && r.URL.Path == "/messager/chat/r-grp/members/online":
			w.Write([]byte(`{"online_count":3,"online_accounts":[{"id":"u-alice","name":"alice","nick":"Alice"}]}`))
		case r.Method == http.MethodGet && r.URL.Path == "/messager/chat/r-grp/members/me":
			w.Write([]byte(`{"id":"m-me","chat_room_id":"r-grp","account_id":"u-me","nick":"Me"}`))
		case r.Method == http.MethodGet && r.URL.Path == "/messager/chat/r-grp/messages":
			w.Header().Set("X-Total", "42")
			w.Write([]byte(`[{"id":"msg2","chat_room_id":"r-grp","room_sequence":2,"content":"Second","sender_id":"m-peer","created_at":"2026-12-31T10:05:00Z"}]`))
		case r.Method == http.MethodPost && r.URL.Path == "/messager/chat/r-grp/messages":
			w.Write([]byte(`{"id":"msg3","chat_room_id":"r-grp","content":"Reply!","client_message_id":"nonce-1","replied_message_id":"msg2"}`))
		case r.Method == http.MethodPatch && r.URL.Path == "/messager/chat/r-grp/messages/msg3":
			w.Write([]byte(`{"id":"msg3","chat_room_id":"r-grp","content":"Edited!"}`))
		case r.Method == http.MethodDelete && r.URL.Path == "/messager/chat/r-grp/messages/msg3":
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodPost && r.URL.Path == "/messager/chat/r-grp/messages/msg2/reactions":
			w.Write([]byte(`{"id":"rx1","symbol":"heart"}`))
		case r.Method == http.MethodGet && r.URL.Path == "/messager/chat/r-grp/messages/msg2/reactions":
			w.Header().Set("X-Total", "3")
			w.Write([]byte(`[{"id":"rx1","message_id":"msg2","sender_id":"m-peer","symbol":"cat+wave","attitude":1,"sender":{"id":"m-peer","account_id":"u-alice","account":{"id":"u-alice","name":"alice","nick":"Alice"}}}]`))
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	c := NewClient(srv.URL)
	c.Token = "tok"
	ctx := context.Background()

	list, err := c.ListChatRoomsWithGroups(ctx)
	if err != nil {
		t.Fatalf("ListChatRoomsWithGroups: %v", err)
	}
	if len(list.Rooms) != 2 || len(list.Groups) != 1 {
		t.Fatalf("got %d rooms, %d groups; want 2, 1", len(list.Rooms), len(list.Groups))
	}
	if got := list.Rooms[0].TitleFor("u-me"); got != "Alice" {
		t.Errorf("DM TitleFor(u-me) = %q, want Alice", got)
	}

	unread, err := c.GetChatUnreadCount(ctx)
	if err != nil || unread != 7 {
		t.Fatalf("GetChatUnreadCount: %d, err=%v", unread, err)
	}
	sums, err := c.GetChatSummary(ctx)
	if err != nil || sums["r-dm"].UnreadCount != 2 || sums["r-dm"].LastMessage == nil {
		t.Fatalf("GetChatSummary: %+v, err=%v", sums, err)
	}
	if err := c.MarkAllChatsRead(ctx); err != nil {
		t.Fatalf("MarkAllChatsRead: %v", err)
	}
	online, err := c.GetChatOnlineStatus(ctx, "r-grp")
	if err != nil || online.OnlineCount != 3 || len(online.OnlineAccounts) != 1 {
		t.Fatalf("GetChatOnlineStatus: %+v, err=%v", online, err)
	}
	me, err := c.GetChatRoomIdentity(ctx, "r-grp")
	if err != nil || me.ID != "m-me" {
		t.Fatalf("GetChatRoomIdentity: %+v, err=%v", me, err)
	}
	page, err := c.ListChatMessagesPage(ctx, "r-grp", 0, 40)
	if err != nil || page.Total != 42 || len(page.Messages) != 1 || page.Messages[0].EffectiveRoomID() != "r-grp" {
		t.Fatalf("ListChatMessagesPage: %+v, err=%v", page, err)
	}
	replyID := "msg2"
	sent, err := c.SendChatMessageWithOptions(ctx, "r-grp", SendChatMessageRequest{
		Content:          "Reply!",
		ClientMessageID:  "nonce-1",
		RepliedMessageID: &replyID,
	})
	if err != nil || sent.ID != "msg3" || sent.ClientMessageID != "nonce-1" {
		t.Fatalf("SendChatMessageWithOptions: %+v, err=%v", sent, err)
	}
	edited, err := c.UpdateChatMessage(ctx, "r-grp", "msg3", "Edited!")
	if err != nil || edited.Content != "Edited!" {
		t.Fatalf("UpdateChatMessage: %+v, err=%v", edited, err)
	}
	if err := c.DeleteChatMessage(ctx, "r-grp", "msg3"); err != nil {
		t.Fatalf("DeleteChatMessage: %v", err)
	}
	if err := c.ToggleChatReaction(ctx, "r-grp", "msg2", "heart", 0); err != nil {
		t.Fatalf("ToggleChatReaction: %v", err)
	}
	if gotMethod != http.MethodPost || !strings.HasSuffix(gotPath, "/reactions") {
		t.Errorf("last request = %s %s", gotMethod, gotPath)
	}
	rxPage, err := c.ListChatReactions(ctx, "r-grp", "msg2", "cat+wave", 0, 20)
	if err != nil || rxPage.Total != 3 || len(rxPage.Reactions) != 1 {
		t.Fatalf("ListChatReactions: %+v, err=%v", rxPage, err)
	}
	rx := rxPage.Reactions[0]
	if rx.Symbol != "cat+wave" || rx.Attitude != 1 || rx.Sender == nil || rx.Sender.DisplayName() != "Alice" {
		t.Errorf("chat reaction = %+v", rx)
	}
}

package store

import (
	"context"
	"errors"
	"testing"
	"time"
)

func open(t *testing.T) *Store {
	t.Helper()
	s, err := Open(context.Background(), ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func user(fb, first string) User {
	return User{FirstName: first, SecondName: "test", Gender: "MALE", Role: "STUDENT", AuthorityRole: "USER", FB: fb, IsShown: true}
}

func TestUsers(t *testing.T) {
	ctx := context.Background()
	s := open(t)
	a, err := s.CreateUser(ctx, user("Omar.Eloui", "omar"), Action{Action: "Add"})
	if err != nil {
		t.Fatal(err)
	}
	if len(a.ID) != 24 {
		t.Fatalf("id %q", a.ID)
	}
	if _, err := s.CreateUser(ctx, user("omar.eloui", "dup"), Action{}); !errors.Is(err, ErrConflict) {
		t.Fatalf("duplicate fb (other case): %v", err)
	}
	b, _ := s.CreateUser(ctx, user("b", "ahmed"), Action{})

	got, err := s.UserByFB(ctx, "OMAR.ELOUI")
	if err != nil || got.ID != a.ID {
		t.Fatalf("UserByFB: %v %v", got.ID, err)
	}
	if err := s.SetCredentials(ctx, a.ID, "Omar", "hash"); err != nil {
		t.Fatal(err)
	}
	if err := s.SetCredentials(ctx, b.ID, "omar", "hash"); !errors.Is(err, ErrConflict) {
		t.Fatalf("duplicate username: %v", err)
	}
	if u, err := s.UserByUsername(ctx, "OMAR"); err != nil || !u.IsRegistered() {
		t.Fatalf("UserByUsername: %v", err)
	}

	b.IG = "Insta"
	if err := s.UpdateUser(ctx, b, Action{Action: "Edit", Fields: []ActionField{{"ig", "", "Insta"}}}); err != nil {
		t.Fatal(err)
	}
	if taken, _ := s.SocialTaken(ctx, "ig", "insta", a.ID); !taken {
		t.Error("ig should be taken")
	}
	if taken, _ := s.SocialTaken(ctx, "ig", "insta", b.ID); taken {
		t.Error("own ig isn't taken")
	}

	list, _ := s.ListShown(ctx, "STUDENT")
	if len(list) != 2 || list[0].FirstName != "ahmed" {
		t.Fatalf("ListShown not sorted: %+v", list)
	}

	if err := s.ResetCredentials(ctx, a.ID, Action{Action: "Reset"}); err != nil {
		t.Fatal(err)
	}
	if u, _ := s.UserByID(ctx, a.ID); u.IsRegistered() {
		t.Error("still registered after reset")
	}

	actions, err := s.ListActions(ctx)
	if err != nil || len(actions) != 4 {
		t.Fatalf("actions: %d %v", len(actions), err)
	}
	var edit *Action
	for i := range actions {
		if actions[i].Action == "Edit" {
			edit = &actions[i]
		}
	}
	if edit == nil || len(edit.Fields) != 1 || edit.Fields[0].To != "Insta" || edit.AffectedUserID != b.ID {
		t.Fatalf("edit action: %+v", edit)
	}
}

func TestMessagesAndFriends(t *testing.T) {
	ctx := context.Background()
	s := open(t)
	a, _ := s.CreateUser(ctx, user("a", "a"), Action{})
	b, _ := s.CreateUser(ctx, user("b", "b"), Action{})

	m1, _ := s.CreateMessage(ctx, Message{AuthorID: a.ID, ReceiverID: b.ID, Body: "hi", CreatedAt: time.Now().Add(-time.Hour)})
	m2, _ := s.CreateMessage(ctx, Message{AuthorID: a.ID, ReceiverID: b.ID, Body: "anon", IsAnonymous: true})

	from, total, _ := s.UnreadFrom(ctx, b.ID)
	if total != 2 || from[a.ID] != 1 {
		t.Fatalf("unread: %v %d", from, total)
	}
	inbox, _ := s.Inbox(ctx, b.ID)
	if len(inbox) != 2 || inbox[0].ID != m2.ID {
		t.Fatalf("inbox order: %+v", inbox)
	}
	if err := s.MarkRead(ctx, b.ID, []string{m1.ID, m2.ID}); err != nil {
		t.Fatal(err)
	}
	if _, total, _ := s.UnreadFrom(ctx, b.ID); total != 0 {
		t.Fatal("still unread")
	}

	s.AddCloseFriend(ctx, a.ID, b.ID)
	s.AddCloseFriend(ctx, a.ID, b.ID)
	ids, _ := s.CloseFriendIDs(ctx, a.ID)
	if !ids[b.ID] || len(ids) != 1 {
		t.Fatalf("friends: %v", ids)
	}
	act, _ := s.UserActivity(ctx, b.ID)
	if act != (Activity{IncomingMessages: 2, IncomingCloseFriends: 1}) {
		t.Fatalf("activity: %+v", act)
	}
	st, err := s.Stats(ctx)
	if err != nil || st.TotalMessages != 2 || st.Anonymous != 1 || st.TopSenders[0].User.ID != a.ID || st.TopIsCloseFrnd[0].Count != 1 {
		t.Fatalf("stats: %+v %v", st, err)
	}
	s.RemoveCloseFriend(ctx, a.ID, b.ID)
	if ids, _ := s.CloseFriendIDs(ctx, a.ID); len(ids) != 0 {
		t.Fatal("not removed")
	}
}

func TestImport(t *testing.T) {
	ctx := context.Background()
	s := open(t)
	u := user("x", "x")
	u.ID = "5f69215c60c3b625c4b77c42"
	d := Dump{Users: []User{u}}
	if err := s.Import(ctx, d, false); err != nil {
		t.Fatal(err)
	}
	if err := s.Import(ctx, d, false); err == nil {
		t.Fatal("import into a non-empty database should fail")
	}
	if err := s.Import(ctx, d, true); err != nil {
		t.Fatal(err)
	}
	if ts, ok := IDTime(u.ID); !ok || ts.Year() != 2020 {
		t.Fatalf("IDTime: %v", ts)
	}
}

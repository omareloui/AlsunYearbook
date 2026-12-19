package main

import (
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
)

func TestConvert(t *testing.T) {
	id := func(n byte) bson.ObjectID {
		var o bson.ObjectID
		o[0], o[11] = 0x5f, n
		return o
	}
	f := false
	var a, b, dup, nofb mongoUser
	a.ID, a.Name.First, a.Name.Second, a.Gender, a.SocialMedia.FB = id(1), " Omar ", "Eloui", "MALE", "omar"
	a.SocialMedia.IG, a.Username, a.Password = "insta", "omar", "$2b$14$x"
	a.Image.Original, a.Image.Thumbnail = "//res.cloudinary.com/x/yearbook/a.jpg", "http://res.cloudinary.com/x/yearbook/a_t.png"
	b.ID, b.Name.First, b.Name.Second, b.Gender, b.SocialMedia.FB, b.IsShown = id(2), "Sara", "Ali", "FEMALE", "sara", &f
	b.SocialMedia.IG, b.Username = "INSTA", "nopassword"
	dup.ID, dup.Name.First, dup.Name.Second, dup.Gender, dup.SocialMedia.FB = id(3), "Dup", "Dup", "MALE", "OMAR"
	nofb.ID, nofb.Name.First, nofb.Name.Second, nofb.Gender = id(4), "No", "Fb", "MALE"

	now := time.Now().UTC()
	msgs := []mongoMessage{
		{ID: id(10), Author: id(1), Receiver: id(2), Message: " hi ", CreatedAt: now},
		{ID: id(11), Author: id(1), Receiver: id(9), Message: "to a deleted user"},
	}
	cfs := []mongoCloseFriend{{ID: id(20), User: id(1), CloseFriend: id(2)}, {ID: id(21), User: id(3), CloseFriend: id(1)}}
	var act mongoAction
	act.ID, act.Action, act.Signature, act.Affected.User = id(30), "Edit", id(1), id(9)
	act.Affected.Fields = append(act.Affected.Fields, struct {
		Field string `bson:"field"`
		From  string `bson:"from"`
		To    string `bson:"to"`
	}{"quote", "a", "b"})

	d, imgs, warns := convert([]mongoUser{b, dup, a, nofb}, msgs, cfs, []mongoAction{act})

	if len(d.Users) != 2 {
		t.Fatalf("users: %+v", d.Users)
	}
	ua, ub := d.Users[0], d.Users[1]
	if ua.FirstName != "Omar" || ua.Role != "STUDENT" || ua.AuthorityRole != "USER" || !ua.IsShown || ua.Username != "omar" {
		t.Errorf("a: %+v", ua)
	}
	if ub.IsShown || ub.IG != "" || ub.Username != "" {
		t.Errorf("b: shown/dup ig/username without password should be cleared: %+v", ub)
	}
	if got := imgs[ua.ID]; got[0] != "https://res.cloudinary.com/x/yearbook/a.jpg" || got[1] != "https://res.cloudinary.com/x/yearbook/a_t.png" {
		t.Errorf("images: %v", got)
	}
	if len(d.Messages) != 1 || d.Messages[0].Body != "hi" || !d.Messages[0].UpdatedAt.Equal(now) {
		t.Errorf("messages: %+v", d.Messages)
	}
	if len(d.CloseFriends) != 1 {
		t.Errorf("close friends: %v", d.CloseFriends)
	}
	if len(d.Actions) != 1 || d.Actions[0].AffectedUserID != "" || d.Actions[0].SignatureID != ua.ID || len(d.Actions[0].Fields) != 1 {
		t.Errorf("actions: %+v", d.Actions)
	}
	if len(warns) < 4 {
		t.Errorf("warnings: %v", warns)
	}
	if o, th := fileNames("u", [2]string{"https://x/a.PNG?x=1", "https://x/b"}); o != "u.png" || th != "u_thumb.jpg" {
		t.Errorf("fileNames: %s %s", o, th)
	}
	if dbName("mongodb+srv://u:p@h.net/AlsunYearbook?retryWrites=true") != "AlsunYearbook" || dbName("mongodb://h") != "test" {
		t.Error("dbName")
	}
}

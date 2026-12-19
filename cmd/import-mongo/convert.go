package main

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"

	"github.com/omareloui/AlsunYearbook/internal/store"
)

// The MongoDB documents, as the old mongoose models wrote them.

type mongoUser struct {
	ID       bson.ObjectID `bson:"_id"`
	Username string        `bson:"username"`
	Password string        `bson:"password"`
	Name     struct {
		First    string `bson:"first"`
		Second   string `bson:"second"`
		Third    string `bson:"third"`
		Nickname string `bson:"nickname"`
	} `bson:"name"`
	Gender string `bson:"gender"`
	Image  struct {
		Original  string `bson:"original"`
		Thumbnail string `bson:"thumbnail"`
	} `bson:"image"`
	Role        string `bson:"role"`
	SocialMedia struct {
		FB  string `bson:"fb"`
		TWT string `bson:"twt"`
		IG  string `bson:"ig"`
		YT  string `bson:"yt"`
	} `bson:"socialMedia"`
	CurrentJob    string `bson:"currentJob"`
	Quote         string `bson:"quote"`
	AuthorityRole string `bson:"authorityRole"`
	// Pointer: mongoose's default (true) applies when the field is missing.
	IsShown *bool `bson:"isShown"`
}

type mongoMessage struct {
	ID          bson.ObjectID `bson:"_id"`
	Author      bson.ObjectID `bson:"author"`
	Receiver    bson.ObjectID `bson:"receiver"`
	Message     string        `bson:"message"`
	IsAnonymous bool          `bson:"isAnonymous"`
	IsFavorite  bool          `bson:"isFavorite"`
	IsRead      bool          `bson:"isRead"`
	CreatedAt   time.Time     `bson:"createdAt"`
	UpdatedAt   time.Time     `bson:"updatedAt"`
}

type mongoCloseFriend struct {
	ID          bson.ObjectID `bson:"_id"`
	User        bson.ObjectID `bson:"user"`
	CloseFriend bson.ObjectID `bson:"closeFriend"`
}

type mongoAction struct {
	ID        bson.ObjectID `bson:"_id"`
	Action    string        `bson:"action"`
	Signature bson.ObjectID `bson:"signature"`
	Affected  struct {
		User   bson.ObjectID `bson:"user"`
		Fields []struct {
			Field string `bson:"field"`
			From  string `bson:"from"`
			To    string `bson:"to"`
		} `bson:"fields"`
	} `bson:"affected"`
	CreatedAt time.Time `bson:"createdAt"`
}

// images maps a user id to its Cloudinary image URLs (original, thumbnail).
type images map[string][2]string

// convert turns the Mongo documents into a store.Dump. Rows pointing at missing users are
// dropped, and duplicated unique values (which Mongo let through) are cleared on the later
// rows; both are reported as warnings.
func convert(users []mongoUser, msgs []mongoMessage, cfs []mongoCloseFriend, acts []mongoAction) (store.Dump, images, []string) {
	var d store.Dump
	var warns []string
	imgs := images{}
	warn := func(format string, a ...any) { warns = append(warns, fmt.Sprintf(format, a...)) }

	// Oldest first, so the earlier account keeps a duplicated value.
	sort.Slice(users, func(i, j int) bool { return users[i].ID.Hex() < users[j].ID.Hex() })

	exists := map[string]bool{}
	seen := map[string]map[string]string{"fb": {}, "username": {}, "ig": {}, "twt": {}, "yt": {}}
	dedupe := func(field, id, v string) string {
		if v == "" {
			return ""
		}
		k := strings.ToLower(v)
		if other, ok := seen[field][k]; ok {
			warn("user %s: %s %q already used by %s, cleared", id, field, v, other)
			return ""
		}
		seen[field][k] = id
		return v
	}

	for _, mu := range users {
		id := mu.ID.Hex()
		u := store.User{
			ID:            id,
			Username:      strings.TrimSpace(mu.Username),
			PasswordHash:  mu.Password,
			FirstName:     strings.TrimSpace(mu.Name.First),
			SecondName:    strings.TrimSpace(mu.Name.Second),
			ThirdName:     strings.TrimSpace(mu.Name.Third),
			Nickname:      strings.TrimSpace(mu.Name.Nickname),
			Gender:        mu.Gender,
			Role:          or(mu.Role, "STUDENT"),
			AuthorityRole: or(mu.AuthorityRole, "USER"),
			FB:            strings.TrimSpace(mu.SocialMedia.FB),
			IG:            strings.TrimSpace(mu.SocialMedia.IG),
			TWT:           strings.TrimSpace(mu.SocialMedia.TWT),
			YT:            strings.TrimSpace(mu.SocialMedia.YT),
			CurrentJob:    strings.TrimSpace(mu.CurrentJob),
			Quote:         strings.TrimSpace(mu.Quote),
			IsShown:       mu.IsShown == nil || *mu.IsShown,
			CreatedAt:     mu.ID.Timestamp(),
		}
		if u.FB == "" {
			warn("user %s (%s %s): no Facebook id, skipped", id, u.FirstName, u.SecondName)
			continue
		}
		if u.FB = dedupe("fb", id, u.FB); u.FB == "" {
			warn("user %s (%s %s): skipped (duplicated Facebook id)", id, u.FirstName, u.SecondName)
			continue
		}
		if u.Gender != "MALE" && u.Gender != "FEMALE" {
			warn("user %s: gender %q, set to MALE", id, u.Gender)
			u.Gender = "MALE"
		}
		u.Username = dedupe("username", id, u.Username)
		if u.Username == "" || u.PasswordHash == "" {
			u.Username, u.PasswordHash = "", ""
		}
		u.IG = dedupe("ig", id, u.IG)
		u.TWT = dedupe("twt", id, u.TWT)
		u.YT = dedupe("yt", id, u.YT)
		if orig, thumb := imageURL(mu.Image.Original), imageURL(mu.Image.Thumbnail); orig != "" || thumb != "" {
			if orig == "" {
				orig = thumb
			}
			if thumb == "" {
				thumb = orig
			}
			imgs[id] = [2]string{orig, thumb}
		}
		exists[id] = true
		d.Users = append(d.Users, u)
	}

	for _, mm := range msgs {
		id := mm.ID.Hex()
		author, receiver := mm.Author.Hex(), mm.Receiver.Hex()
		if !exists[author] || !exists[receiver] {
			warn("message %s: author %s or receiver %s missing, skipped", id, author, receiver)
			continue
		}
		if strings.TrimSpace(mm.Message) == "" {
			warn("message %s: empty, skipped", id)
			continue
		}
		created := mm.CreatedAt
		if created.IsZero() {
			created = mm.ID.Timestamp()
		}
		updated := mm.UpdatedAt
		if updated.IsZero() {
			updated = created
		}
		d.Messages = append(d.Messages, store.Message{
			ID: id, AuthorID: author, ReceiverID: receiver, Body: strings.TrimSpace(mm.Message),
			IsAnonymous: mm.IsAnonymous, IsFavorite: mm.IsFavorite, IsRead: mm.IsRead,
			CreatedAt: created, UpdatedAt: updated,
		})
	}

	for _, cf := range cfs {
		u, f := cf.User.Hex(), cf.CloseFriend.Hex()
		if !exists[u] || !exists[f] {
			warn("close friend %s: user %s or friend %s missing, skipped", cf.ID.Hex(), u, f)
			continue
		}
		d.CloseFriends = append(d.CloseFriends, [2]string{u, f})
	}

	for _, ma := range acts {
		a := store.Action{ID: ma.ID.Hex(), Action: ma.Action, CreatedAt: ma.CreatedAt}
		if a.CreatedAt.IsZero() {
			a.CreatedAt = ma.ID.Timestamp()
		}
		// The log outlives the users it mentions: unknown ones become NULL.
		if sig := ma.Signature.Hex(); exists[sig] {
			a.SignatureID = sig
		}
		if aff := ma.Affected.User; !aff.IsZero() && exists[aff.Hex()] {
			a.AffectedUserID = aff.Hex()
		}
		for _, f := range ma.Affected.Fields {
			a.Fields = append(a.Fields, store.ActionField{Field: f.Field, From: f.From, To: f.To})
		}
		d.Actions = append(d.Actions, a)
	}

	return d, imgs, warns
}

// imageURL makes a stored image link absolute (some were saved protocol-relative).
func imageURL(s string) string {
	s = strings.TrimSpace(s)
	switch {
	case s == "":
		return ""
	case strings.HasPrefix(s, "//"):
		return "https:" + s
	case strings.HasPrefix(s, "http://"):
		return "https://" + strings.TrimPrefix(s, "http://")
	}
	return s
}

func or(s, fallback string) string {
	if s = strings.TrimSpace(s); s != "" {
		return s
	}
	return fallback
}

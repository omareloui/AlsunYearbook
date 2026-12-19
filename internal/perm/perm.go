// Package perm holds the yearbook's role rules: who is in the yearbook and what each
// authority role may do (ports of the old useAuthorityHelper / useUserIsInYearbook).
package perm

const (
	Student        = "STUDENT"
	Professor      = "PROFESSOR"
	SpecialMention = "SPECIAL_MENTION"
	Visitor        = "VISITOR"

	Admin            = "ADMIN"
	AssistantAdmin   = "ASSISTANT_ADMIN"
	AssistantToAdmin = "ASSISTANT_TO_ADMIN"
	Moderator        = "MODERATOR"
	User             = "USER"

	Male   = "MALE"
	Female = "FEMALE"
)

// Roles, Authorities and Genders are listed in the order the forms show them.
var (
	Roles       = []string{Student, Professor, SpecialMention, Visitor}
	Authorities = []string{Admin, AssistantAdmin, AssistantToAdmin, Moderator, User}
	Genders     = []string{Female, Male}
)

var powers = map[string]int{
	User:             10,
	Moderator:        20,
	AssistantToAdmin: 30,
	AssistantAdmin:   40,
	Admin:            100,
}

// Power is the rank of an authority role (0 for an unknown one).
func Power(authority string) int { return powers[authority] }

// HasAccess reports whether current ranks at least as high as min.
func HasAccess(min, current string) bool {
	p, ok := powers[current]
	return ok && p >= powers[min]
}

// HasAuthority reports whether the authority role is above a plain user (dashboard access).
func HasAuthority(authority string) bool { return HasAccess(Moderator, authority) }

// InYearbook reports whether a role gets a yearbook page (and an inbox).
func InYearbook(role string) bool { return role == Student || role == Professor }

func ValidRole(r string) bool      { return contains(Roles, r) }
func ValidAuthority(a string) bool { return contains(Authorities, a) }
func ValidGender(g string) bool    { return contains(Genders, g) }

// Section is a yearbook tab: its URL name and the role it lists.
type Section struct {
	Name string
	Role string
}

var Sections = []Section{{"students", Student}, {"professors", Professor}}

// SectionOf returns the section with the given name, defaulting to students.
func SectionOf(name string) Section {
	for _, s := range Sections {
		if s.Name == name {
			return s
		}
	}
	return Sections[0]
}

// SectionForRole returns the section listing role.
func SectionForRole(role string) Section {
	for _, s := range Sections {
		if s.Role == role {
			return s
		}
	}
	return Sections[0]
}

// CanSetAuthority checks an authority change of target (from old to new) made by actor
// (ported from the old couldUpdateAuthority). It returns the error message, or "".
func CanSetAuthority(actorID, actorAuthority, targetID, oldAuthority, newAuthority string) string {
	if oldAuthority == newAuthority {
		return ""
	}
	if actorID == targetID {
		return "You can't update your authority role."
	}
	if Power(newAuthority) > Power(actorAuthority) {
		return "You can't update any user to a role above your authority role."
	}
	if Power(oldAuthority) > Power(actorAuthority) {
		return "You can't change the authority to any admin above your rank."
	}
	return ""
}

func contains(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

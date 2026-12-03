package entity

// Role is the effective access level in a project, independent of its repository sources.
type Role string

const (
	None  Role = "none"
	Read  Role = "read"
	Write Role = "write"
	Admin Role = "admin"
)

func (r Role) CanRead() bool   { return r == Read || r.CanWrite() }
func (r Role) CanWrite() bool  { return r == Write || r == Admin }
func (r Role) ValidBase() bool { return r == None || r == Read || r == Write }

func (r Role) With(other Role) Role {
	switch {
	case r == Admin || other == Admin:
		return Admin
	case r == Write || other == Write:
		return Write
	case r == Read || other == Read:
		return Read
	default:
		return None
	}
}

type Grant struct {
	SubjectType      string
	SubjectID        string
	Role             Role
	MemberGeneration int64
}

type AccessChange struct {
	Version                int64
	Visibility             string
	BaseRole               Role
	SubjectType, SubjectID string
	Role                   Role
}

func (c AccessChange) Valid(kind string) bool {
	if c.Version < 1 || c.Version >= MaxVersion {
		return false
	}
	if c.SubjectType == "" {
		return c.SubjectID == "" && c.Role == "" && (c.Visibility == "public" || c.Visibility == "private") && c.BaseRole.ValidBase() && (kind == "organization" || c.BaseRole == None)
	}
	return c.Visibility == "" && c.BaseRole == "" && (c.Role == "" || c.Role.CanRead()) &&
		(c.SubjectType == "user" && ValidTypedOwner("user", c.SubjectID) || c.SubjectType == "team" && kind == "organization" && ValidTypedOwner("organization", c.SubjectID))
}

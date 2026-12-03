package organization

// Scope is the organization projection needed for parent qualification and team assignment.
type Scope struct {
	Name, EnterpriseID     string
	EnterpriseLinkRevision int64
	Disabled               bool
}

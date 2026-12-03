package dto

type TeamGrant struct {
	TeamID string
	Role   string
}

type TeamRepositoryAccess struct {
	ID, Name  string
	Sources   []TeamGrant
	CanRemove bool
}

type TeamRepositoriesPage struct {
	Items      []TeamRepositoryAccess
	NextCursor string
}

type TeamGrantOption struct {
	TeamGrant
	Name string
}

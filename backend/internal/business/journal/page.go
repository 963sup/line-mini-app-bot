package journal

type (
	Filter struct{ RepositoryID, WorkDate, Cursor string }
	Page   struct {
		Items      []Entry
		NextCursor string
	}
)

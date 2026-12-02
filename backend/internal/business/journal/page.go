package journal

type (
	Filter struct{ GroupID, RepositoryID, WorkDate, Cursor string }
	Page   struct {
		Items      []Entry
		NextCursor string
	}
)

package entity

// Item retains source identity only; display fields are resolved for each read.
type Item struct {
	Archived                                                          bool
	ItemStatus                                                        string
	SourceVersion                                                     int64
	ID, SourceType, SourceID, SourceRepositoryID                      string
	SourceUnavailable                                                 bool
	SourceTitle, SourceState, Quantity, Unit, CompletedQuantity, Type string
}

const InitialItemStatus = "todo"

func ValidItemStatus(status string) bool {
	return status == InitialItemStatus || status == "in_progress" || status == "done"
}

func (r Item) SupportsInspection() bool {
	return r.SourceType == "object"
}

func ValidItemSource(r Item) bool {
	if !ValidID(r.SourceID) {
		return false
	}
	switch r.SourceType {
	case "object", "issue", "discussion":
		return true
	default:
		return false
	}
}

package policy

func ValidState(state string) bool {
	return state == "open" || state == "closed"
}

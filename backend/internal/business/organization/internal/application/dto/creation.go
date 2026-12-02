package dto

type CreationReply struct{ Text, Kind, ID string }

type OwnerGovernance struct {
	Revision int64
	Owners   []string
}

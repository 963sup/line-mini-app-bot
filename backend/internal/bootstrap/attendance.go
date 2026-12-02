package bootstrap

import (
	"fmt"

	"cloud.google.com/go/firestore"
	attendancecomposition "github.com/963sup/line-mini-app-bot/internal/business/attendance/composition"
)

func newAttendance(firestoreConfigured bool, getFirestore func() (*firestore.Client, error), channel string) (*attendancecomposition.Attendance, error) {
	if !firestoreConfigured || channel == "" {
		return nil, nil
	}
	if !validChannelID(channel) {
		return nil, fmt.Errorf("attendance requires LINE_MESSAGING_API_CHANNEL_ID")
	}
	client, err := getFirestore()
	if err != nil {
		return nil, fmt.Errorf("cannot initialize attendance database")
	}
	return attendancecomposition.New(client, channel, nil)
}

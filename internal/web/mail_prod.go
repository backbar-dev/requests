//go:build !dev

package web

import "time"

func roomRequest(roomForm, time.Time) (string, string, string) { return "", "", "" }

const demoMail = false

func (*threadView) draftRoomReply(string) {}

func readLetter(string) (string, string, error) { return "", "", nil }

func (*inboxView) compareRoomHours() {}

func (threadView) RoomEnquiry() bool { return false }

func (inboxView) RoomSummary(int) string { return "" }

func (inboxView) ClashLink() string { return "" }

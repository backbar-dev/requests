package web

import (
	"strings"
	"testing"

	"github.com/backbar-dev/requests/internal/store"
)

func TestCurrentRound(t *testing.T) {
	view := threadView{Confirm: true, Timeline: []store.Entry{
		{Status: store.InProgress}, {Body: "First repair"}, {Status: store.Resolved},
		{Body: "Still slips"}, {Status: store.InProgress}, {Body: "Fitted buckle"}, {Status: store.Resolved},
	}}
	if got := view.CurrentRound(); got != 3 {
		t.Fatalf("want the follow-up at 3, got %d", got)
	}
	view.Confirm = false
	if view.CurrentRound() != 0 {
		t.Fatal("collapsed history outside confirmation")
	}
	view.Confirm = true
	view.Timeline = view.Timeline[3:]
	if view.CurrentRound() != 0 {
		t.Fatal("collapsed an incomplete history")
	}
}

func TestFollowUpStart(t *testing.T) {
	v := threadView{Request: store.Request{Status: store.Resolved}}
	for _, tc := range []struct {
		timeline []store.Entry
		want     int
	}{
		{nil, 0},
		{[]store.Entry{{Body: "No visible transition"}}, 1},
		{[]store.Entry{{Status: store.Resolved}, {Body: "Still loose"}}, 1},
		{[]store.Entry{{Status: store.Resolved}, {Body: "Still loose"}, {Status: store.InProgress}, {Body: "Repaired"}, {Status: store.Resolved}}, 5},
	} {
		v.Timeline = tc.timeline
		if got := v.FollowUpStart(); got != tc.want {
			t.Fatalf("follow-up begins at %d, want %d", got, tc.want)
		}
	}
	v.Request.Status = store.Closed
	v.Timeline = append(v.Timeline, store.Entry{Body: "Thank you"})
	if v.FollowUpStart() != len(v.Timeline) {
		t.Fatal("closed conversation split")
	}
}

func TestFollowUpPreview(t *testing.T) {
	v := threadView{Request: store.Request{Status: store.Resolved}, Timeline: []store.Entry{{Body: "Older comment"}}, Earlier: true}
	if v.FollowUpPreview().Known {
		t.Fatal("resolution missing from window")
	}
	v.Timeline = append(v.Timeline, store.Entry{Status: store.Resolved})
	if got := v.FollowUpPreview(); !got.Known || got.Latest != nil {
		t.Fatal("no later comment expected")
	}
	text := strings.Repeat("é", 181)
	v.Timeline = append(v.Timeline, store.Entry{Body: "First reply"}, store.Entry{Body: text})
	if got := v.FollowUpPreview(); got.Latest == nil || got.Latest.Body != strings.Repeat("é", 180)+"…" || v.Timeline[3].Body != text {
		t.Fatal("expected bounded, independent latest reply")
	}
	v.Request.Status = store.InProgress
	if v.FollowUpPreview().Latest != nil {
		t.Fatal("stale resolved preview")
	}
}

func TestLatestRoundComment(t *testing.T) {
	v := threadView{Confirm: true, Timeline: []store.Entry{{Body: "First repair"}, {Status: store.Resolved}, {Status: store.InProgress}, {Status: store.Resolved}}}
	if v.LatestRoundComment() != nil {
		t.Fatal("linked to a previous repair")
	}
	v.Timeline = append(v.Timeline[:3], store.Entry{ID: "rack", Body: "Label fitted"}, store.Entry{Status: store.Resolved})
	if got := v.LatestRoundComment(); got == nil || got.ID != "rack" {
		t.Fatal(got)
	}
	v.Timeline = append(v.Timeline, store.Entry{ID: "later", Body: "Still loose"})
	if got := v.LatestRoundComment(); got == nil || got.ID != "later" {
		t.Fatal(got)
	}
}

func TestInboxReply(t *testing.T) {
	v := threadView{Request: store.Request{Status: store.InProgress}, Admin: true}
	if got := v.InboxReply(); !got.Known || got.Latest != nil {
		t.Fatal(got)
	}
	v.Earlier = true
	if v.InboxReply().Known {
		t.Fatal("no claim about omitted comments")
	}
	body := strings.Repeat("é", 181)
	v.Timeline = []store.Entry{{Body: "Which day?"}, {ID: "answer", Name: "Alex", Body: body}, {Status: store.InProgress}}
	got := v.InboxReply()
	if !got.Known || got.Latest == nil || got.Latest.ID != "answer" || got.Latest.Name != "Alex" || got.Latest.Body != strings.Repeat("é", 180)+"…" || v.Timeline[1].Body != body {
		t.Fatal(got)
	}
	v.Request.Status = store.Resolved
	v.Timeline = append(v.Timeline, store.Entry{Status: store.Resolved})
	if got := v.InboxReply(); !got.Known || got.Latest != nil {
		t.Fatal("old comment shown as a follow-up")
	}
	v.Request.Status = store.Closed
	if got := v.InboxReply(); got.Latest != nil {
		t.Fatal("stale comment on a closed request")
	}
}

func TestInboxReplyAcrossRounds(t *testing.T) {
	v := threadView{Admin: true, Request: store.Request{Status: store.Submitted}, Timeline: []store.Entry{{ID: "details", Body: "The wheel is on the bench."}}}
	if got := v.InboxReply(); got.Latest == nil || got.Latest.ID != "details" {
		t.Error("missing comment before work started")
	}
	v.Request.Status = store.InProgress
	v.Timeline = append(v.Timeline, store.Entry{Status: store.InProgress}, store.Entry{Body: "Wheel replaced"}, store.Entry{Status: store.Resolved}, store.Entry{Status: store.InProgress})
	if got := v.InboxReply(); !got.Known || got.Latest != nil {
		t.Error("previous repair offered as current")
	}
	v.Timeline = append(v.Timeline[:4], store.Entry{ID: "again", Body: "Still loose"}, store.Entry{Status: store.InProgress})
	if got := v.InboxReply(); got.Latest == nil || got.Latest.ID != "again" {
		t.Error("lost the follow-up that reopened the job")
	}
	v.Timeline = append(v.Timeline, store.Entry{Status: store.Resolved}, store.Entry{Status: store.InProgress})
	v.Earlier = true
	if got := v.InboxReply(); !got.Known || got.Latest != nil {
		t.Error("did not respect latest visible resolution")
	}
	if v.CurrentRound() != 0 {
		t.Error("admin timeline was folded")
	}
}

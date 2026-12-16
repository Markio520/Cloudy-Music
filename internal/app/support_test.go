package app

import (
	"net/url"
	"strings"
	"testing"
)

// The issue is written with what was typed: its first line the title, all
// of it and the versions the body. Nothing typed, the templates open; too
// long for an address, the body is left to paste.
func TestFeedbackIssueURL(t *testing.T) {
	link, long := feedbackIssueURL("  桌面歌词偶尔会闪\n切歌的时候  ")
	if long {
		t.Fatal("a short message is long")
	}
	u, err := url.Parse(link)
	if err != nil {
		t.Fatal(err)
	}
	if u.Host != "github.com" || u.Path != "/Markio520/Cloudy-Music/issues/new" {
		t.Errorf("link %q", link)
	}
	if got := u.Query().Get("title"); got != "桌面歌词偶尔会闪" {
		t.Errorf("title %q", got)
	}
	if body := u.Query().Get("body"); !strings.HasPrefix(body, "桌面歌词偶尔会闪\n切歌的时候\n\n——\nCloudy ") {
		t.Errorf("body %q", body)
	}
	if link, _ := feedbackIssueURL("   "); link != feedbackIssues+"/choose" {
		t.Errorf("empty: %q", link)
	}
	link, long = feedbackIssueURL(strings.Repeat("很长的反馈", 600))
	if !long || len(link) > feedbackIssueMost || strings.Contains(link, "body=") {
		t.Errorf("long: %v, %d bytes", long, len(link))
	}
}

func TestFeedbackToIssue(t *testing.T) {
	oldCopy, oldOpen := copyText, openURL
	defer func() { copyText, openURL = oldCopy, oldOpen }()
	var copied, opened string
	copyText = func(s string) error { copied = s; return nil }
	openURL = func(u string) error { opened = u; return nil }
	a := newTestApp()
	a.feedback.text = "想要一个睡眠定时"
	a.feedbackToIssue()
	if !strings.HasPrefix(opened, feedbackIssues+"?") || copied != "" || a.feedback.failed {
		t.Errorf("opened %q copied %q note %q", opened, copied, a.feedback.note)
	}
	a.feedback.text = strings.Repeat("很长的反馈", 600)
	a.feedbackToIssue()
	if !strings.HasPrefix(copied, "很长的反馈") || a.feedback.failed {
		t.Errorf("long: copied %d bytes, note %q", len(copied), a.feedback.note)
	}
}

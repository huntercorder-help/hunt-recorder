package app

import (
	"net/url"
	"regexp"
	"strings"

	"huntrecorder/internal/library"
)

// GitHub refuses addresses of more than about 8000 characters.
const issueLimit = 7000

var folders = regexp.MustCompile(`(?:[A-Za-z]:|~)[\\/](?:[^\\/\n"<>|]*[\\/])*`)

// IssueURL is the page for a new issue about this app, already filled in. The
// player sees it there and decides whether to submit it. Issues are public, so
// folders are left out, and only the latest lines of the log fit.
func (a *App) IssueURL(what string) string {
	return issueURL(what, a.Diagnostics())
}

func issueURL(what, report string) string {
	what = strings.TrimSpace(what)
	if r := []rune(what); len(r) > 400 {
		what = string(r[:400]) + " (shortened)"
	}
	title := strings.TrimSpace(strings.SplitN(what, "\n", 2)[0])
	if r := []rune(title); len(r) > 60 {
		title = string(r[:60]) + "..."
	}
	head, log, _ := strings.Cut(folders.ReplaceAllString(report, ""), "\n\n")
	make := func(lines []string) string {
		body := "### What happened\n\n" + what + "\n\n### Technical report\n\n~~~~\n" + head + "\n\n" + strings.Join(lines, "\n") + "\n~~~~\n"
		return "https://github.com/" + library.UpdateSource + "/issues/new?" + url.Values{"title": {title}, "body": {body}}.Encode()
	}
	var keep []string
	all := strings.Split(strings.TrimSpace(log), "\n")
	for i := len(all) - 1; i >= 0; i-- {
		l := []rune(all[i])
		if len(l) > 220 { // mostly the command line of FFmpeg
			l = append(l[:220], []rune("...")...)
		}
		next := append([]string{string(l)}, keep...)
		if len(make(next)) > issueLimit {
			break
		}
		keep = next
	}
	return make(keep)
}

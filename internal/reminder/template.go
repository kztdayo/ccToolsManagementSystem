package reminder

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Line is one kind of tool borrowed on one day.
type Line struct {
	Tool               string
	Count              int
	Borrowed, Deadline time.Time
}

// Template is the text of the reminder, as the settings screen keeps it.
type Template struct{ Subject, Body string }

// Default is the text until another one is saved.
var Default = Template{
	Subject: "【返却のお願い】工具の返却期限が過ぎています",
	Body: "{name}さん\n" +
		"次の工具の返却期限が過ぎています。\n" +
		"・{kougu} ×{kazu}（貸出 {kashidashi}、期限 {kigen}）\n" +
		"早めに返却してください。返却済みの場合は担当者にお知らせください。",
}

// The words a template can use: the borrower, and those about one tool.
const person = "{name}"

var aboutATool = []string{"{kougu}", "{kazu}", "{kashidashi}", "{kigen}"}

// Full-width braces are matched too: typed by mistake, they would go out as
// they are.
var braced = regexp.MustCompile(`[{｛][^{}｛｝\n]*[}｝]`)

// Check refuses words in braces that nothing would fill in.
func (t Template) Check() error {
	for _, word := range braced.FindAllString(t.Subject, -1) {
		if word != person {
			return fmt.Errorf("件名で使えるのは %s だけです: %s", person, word)
		}
	}
	for _, word := range braced.FindAllString(t.Body, -1) {
		if word != person && !slices.Contains(aboutATool, word) {
			return fmt.Errorf("本文に使えない項目があります: %s（使えるのは %s %s）",
				word, person, strings.Join(aboutATool, " "))
		}
	}
	return nil
}

func namesATool(line string) bool {
	return slices.ContainsFunc(aboutATool, func(word string) bool { return strings.Contains(line, word) })
}

// Render writes the mail to one person. Lines about a tool that follow each
// other are written again, together, for every tool.
func (t Template) Render(name string, lines []Line) (subject, body string) {
	fill := strings.NewReplacer(person, name)
	source := strings.Split(t.Body, "\n")
	var out []string
	for i := 0; i < len(source); {
		if !namesATool(source[i]) {
			out = append(out, fill.Replace(source[i]))
			i++
			continue
		}
		end := i + 1
		for end < len(source) && namesATool(source[end]) {
			end++
		}
		for _, l := range lines {
			// One pass, so a tool or a person named like a word stays as is.
			one := strings.NewReplacer(person, name,
				"{kougu}", l.Tool,
				"{kazu}", strconv.Itoa(l.Count),
				"{kashidashi}", l.Borrowed.Format("01/02"),
				"{kigen}", l.Deadline.Format("01/02"))
			for _, line := range source[i:end] {
				out = append(out, one.Replace(line))
			}
		}
		i = end
	}
	return fill.Replace(t.Subject), strings.Join(out, "\n") + "\n"
}

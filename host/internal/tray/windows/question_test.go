//go:build windows

package windows

import (
	"slices"
	"testing"
)

const removeQuestion = "Remove access for “Tom & Ann's phone”?"

func askAboutRemoval(t *testing.T) (a *app, question uintptr) {
	t.Helper()
	a = open(t, true, accessState)
	a.visit(a.tray.views.ShowSettings)
	a.click(a.settings(), "button Remove…, Tom & Ann's phone")
	question = a.window(removeQuestion)
	a.expectFocus("button Cancel")
	return a, question
}

func TestRemovingAccessAsksFirst(t *testing.T) {
	a, question := askAboutRemoval(t)
	want := []string{
		"label " + removeQuestion, "label Fingerprint AB12. It can't connect until it signs in again.",
		"button Remove access", "button Cancel",
	}
	if got := contentOf(question); !slices.Equal(got, want) {
		t.Errorf("the question shows %q", got)
	}
	if call(isWindowEnabled, a.settings()) != 0 || call(isWindowEnabled, a.home()) != 0 {
		t.Error("the windows behind the question still take input")
	}
	a.click(question, "button Remove access")
	a.Expect(t, "remove one")
	a.expectAnswered()
	a.expectFocus("button Remove…, Tom & Ann's phone")
}

func TestAQuestionIsCancelledSafely(t *testing.T) {
	for name, answer := range map[string]func(*app, uintptr){
		"the Cancel button": func(a *app, question uintptr) { a.click(question, "button Cancel") },
		"Enter":             func(a *app, _ uintptr) { a.press(keyReturn) },
		"Escape":            func(a *app, _ uintptr) { a.press(keyEscape) },
		"closing it":        func(_ *app, question uintptr) { call(postMessage, question, wmClose, 0, 0) },
	} {
		t.Run(name, func(t *testing.T) {
			a, question := askAboutRemoval(t)
			answer(a, question)
			a.expectAnswered()
			a.Expect(t)
		})
	}
}

func TestQuittingEndsAnOpenQuestion(t *testing.T) {
	a, _ := askAboutRemoval(t)
	a.end()
	a.Expect(t)
}

func TestAQuestionStaysInFrontOfWindowsOpenedLater(t *testing.T) {
	a, question := askAboutRemoval(t)
	call(postMessage, a.host, uintptr(showMessage()), 0, 0)
	a.expectVisible(mainTitle, true)
	a.settle()
	if active := threadOf(t, a.host).active; active != question {
		t.Errorf("%s is in front", describe(active))
	}
	if call(isWindowEnabled, a.home()) != 0 {
		t.Error("the main window takes input during a question")
	}
}

func (a *app) expectAnswered() {
	a.t.Helper()
	eventually(a.t, "the question closes", func() bool { return windowTitled(removeQuestion) == 0 })
	a.settle()
	if call(isWindowEnabled, a.settings()) == 0 || call(isWindowEnabled, a.home()) == 0 {
		a.t.Error("the windows stay disabled")
	}
}

package layout

import (
	"image"
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/lucideproxy/opendesk/host/internal/tray/panel"
	"github.com/lucideproxy/opendesk/host/internal/tray/panel/paneltest"
)

var testWords = panel.Words{
	ThisMachine: "this PC", LockedPairing: "Windows can't unlock it.", StartAtLogin: "Start with Windows",
	FitScreen: "Match resolution", HowItFits: "Changes this PC's resolution to the closest fit for your device, and back after you leave.",
}

func pretendGrid(scale, letter float64) Grid {
	sizes := [FontCount]float64{FontStrong: 14, FontBody: 14, FontDetail: 12, FontCode: 18, FontSmallCode: 14}
	return Grid{Scale: Scale(scale), Measure: func(font Font, text string, width int) image.Point {
		advance := sizes[font] * scale * letter
		wide, lines := 0, 0
		for _, paragraph := range strings.Split(text, "\n") {
			used := 0
			for _, word := range strings.Fields(paragraph) {
				length := int(math.Ceil(float64(len([]rune(word))) * advance))
				if used > 0 && used+int(advance)+length > width {
					lines, used = lines+1, 0
				}
				if used > 0 {
					used += int(advance)
				}
				used += length
				wide = max(wide, min(used, width))
			}
			lines++
		}
		return image.Pt(wide, lines*int(math.Ceil(sizes[font]*scale*1.33)))
	}}
}

func ofKind(plan Plan, kinds ...Kind) []Part {
	return slices.DeleteFunc(slices.Clone(plan.Parts), func(part Part) bool { return !slices.Contains(kinds, part.Kind) })
}

func everyPlan(t *testing.T, check func(t *testing.T, grid Grid, plan Plan)) {
	t.Helper()
	for _, scale := range []float64{1, 1.25, 1.5, 1.75, 2, 2.5} {
		for _, letter := range []float64{0.4, 0.5, 0.65, 0.9} {
			grid := pretendGrid(scale, letter)
			for _, sample := range paneltest.Samples() {
				t.Run(sample.Name, func(t *testing.T) { check(t, grid, Page(sample.Page(testWords), grid)) })
			}
		}
	}
}

func TestNothingOverlapsOrLeavesItsCard(t *testing.T) {
	everyPlan(t, func(t *testing.T, grid Grid, plan Plan) {
		cards, controls := ofKind(plan, KindCard), slices.DeleteFunc(slices.Clone(plan.Parts), func(part Part) bool {
			return !part.Kind.IsControl()
		})
		padding := grid.Pixels(cardPadding)
		for index, part := range controls {
			inside := slices.ContainsFunc(cards, func(card Part) bool { return part.Area.In(card.Area.Inset(padding)) })
			if !inside || part.Area.Empty() {
				t.Errorf("%q at %v is outside every card", part.Text, part.Area)
			}
			for _, other := range controls[:index] {
				if part.Area.Overlaps(other.Area) {
					t.Errorf("%q at %v covers %q at %v", part.Text, part.Area, other.Text, other.Area)
				}
			}
		}
		for index, card := range cards {
			if index > 0 && card.Area.Min.Y-cards[index-1].Area.Max.Y != grid.Pixels(cardGap) {
				t.Errorf("card %d starts at %v after %v", index, card.Area, cards[index-1].Area)
			}
			if !card.Area.In(image.Rectangle{Max: plan.Size}) {
				t.Errorf("card %v is outside %v", card.Area, plan.Size)
			}
		}
		if last := cards[len(cards)-1].Area.Max.Y; plan.Size.Y-last != grid.Pixels(cardGap)+grid.Pixels(pageMargin-cardGap) {
			t.Errorf("the page ends at %d, the last card at %d", plan.Size.Y, last)
		}
	})
}

func TestButtonsFitTheirTitles(t *testing.T) {
	everyPlan(t, func(t *testing.T, grid Grid, plan Plan) {
		for _, part := range ofKind(plan, KindButton) {
			if part.Area.Dx() < grid.length(part.Font, part.Text)+grid.Pixels(buttonPadding) {
				t.Errorf("%q doesn't fit in %v", part.Text, part.Area)
			}
		}
	})
}

func TestTheWindowKeepsItsWidth(t *testing.T) {
	everyPlan(t, func(t *testing.T, grid Grid, plan Plan) {
		if plan.Size.X != grid.Pixels(420) {
			t.Errorf("%d wide at %v", plan.Size.X, grid.Scale)
		}
	})
}

func sample(name string) panel.Page {
	all := paneltest.Samples()
	return all[slices.IndexFunc(all, func(candidate paneltest.Sample) bool { return candidate.Name == name })].Page(testWords)
}

func titles(parts []Part) string {
	var all []string
	for _, part := range parts {
		all = append(all, part.Text)
	}
	return strings.Join(all, ", ")
}

func TestThePrimaryButtonComesFirstAndSharesTheRow(t *testing.T) {
	buttons := ofKind(Page(sample("pairing"), pretendGrid(1, 0.5)), KindButton)
	if got := titles(buttons); got != "Sign In, Change Server…, Show Code…" {
		t.Fatalf("buttons %s", got)
	}
	first, second := buttons[0].Area, buttons[1].Area
	if first.Dx() != second.Dx() || first.Min.Y != second.Min.Y || second.Min.X-first.Max.X != buttonGap {
		t.Errorf("buttons at %v and %v", first, second)
	}
}

func TestLongTitlesStackTheButtons(t *testing.T) {
	buttons := ofKind(Page(sample("notice"), pretendGrid(1, 1.1)), KindButton)
	if len(buttons) != 3 {
		t.Fatalf("buttons %s", titles(buttons))
	}
	first, second := buttons[1].Area, buttons[2].Area
	if first.Min.X != second.Min.X || first.Dx() != second.Dx() || second.Min.Y-first.Max.Y != buttonGap {
		t.Errorf("buttons at %v and %v", first, second)
	}
}

func TestOnlySettingsAreDivided(t *testing.T) {
	grid := pretendGrid(1, 0.5)
	for name, want := range map[string]int{"settings": 2, "settings-crowded": 14, "ready": 0, "pairing": 0} {
		if got := len(ofKind(Page(sample(name), grid), KindDivider)); got != want {
			t.Errorf("%s has %d dividers, want %d", name, got, want)
		}
	}
}

func TestALongCodeTakesTheSmallerFont(t *testing.T) {
	page := sample("pairing")
	page.Cards = []panel.Card{{{Kind: panel.KindCode, Text: "ABCDE-FGHJK-MNPQR-STVWX"}}}
	for letter, want := range map[float64]Font{0.6: FontCode, 0.9: FontSmallCode} {
		if got := ofKind(Page(page, pretendGrid(1, letter)), KindCode)[0]; got.Font != want {
			t.Errorf("letters %v wide gave font %d", letter, got.Font)
		}
	}
}

func TestThePictureCanBeLeftOut(t *testing.T) {
	grid := pretendGrid(1, 0.5)
	with := Page(sample("ready"), grid)
	grid.HidePicture = true
	without := Page(sample("ready"), grid)
	if len(ofKind(with, KindPicture)) != 1 || len(ofKind(without, KindPicture)) != 0 {
		t.Error("the picture ignores the setting")
	}
	if got := with.Size.Y - without.Size.Y; got != pictureHeight+pictureGap-pageTop {
		t.Errorf("the picture takes %d pixels", got)
	}
}

func TestTheStatusDotSitsBesideTheFirstLine(t *testing.T) {
	plan := Page(sample("long-names"), pretendGrid(1, 0.65))
	labels, dot := ofKind(plan, KindLabel), ofKind(plan, KindDot)[0].Area
	status := labels[1].Area
	if status.Dy() <= 16 {
		t.Fatalf("the status takes one line: %v", status)
	}
	if dot.Max.X != status.Min.X-dotGap || dot.Min.Y < status.Min.Y || dot.Max.Y > status.Min.Y+16 {
		t.Errorf("dot at %v, status at %v", dot, status)
	}
}

func TestAQuestionShowsBothAnswers(t *testing.T) {
	answers := []panel.Button{{Title: "Unpair", Style: panel.StyleDanger}, {Title: "Cancel"}}
	asked := panel.Confirmation{Question: "Unpair this PC?", Detail: "Nobody can connect until you pair it again."}
	for _, scale := range []float64{1, 1.5, 2} {
		grid := pretendGrid(scale, 0.5)
		plan := Question(asked, answers, grid)
		if got := titles(plan.Parts); got != "Unpair this PC?, "+asked.Detail+", Unpair, Cancel" {
			t.Errorf("question %s", got)
		}
		last := plan.Parts[len(plan.Parts)-1].Area
		if margin := grid.Pixels(questionMargin); plan.Size.X-last.Max.X != margin || plan.Size.Y-last.Max.Y != margin {
			t.Errorf("the last button ends at %v in %v", last.Max, plan.Size)
		}
	}
}

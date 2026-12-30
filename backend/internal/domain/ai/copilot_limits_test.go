package ai

import (
	"strconv"
	"strings"
	"testing"

	"github.com/govstack-mn/nexus-govstack/backend/internal/platform/llm/gemini"
)

// Audit №34: the client-supplied history is bounded in entries and in length.
func TestHistoryIsCappedToTheLastEntries(t *testing.T) {
	history := make([]ChatMessage, 0, 50)
	for i := 0; i < 50; i++ {
		history = append(history, ChatMessage{Role: "user", Text: "m" + strconv.Itoa(i)})
	}
	history = append(history, ChatMessage{Role: "model", Text: strings.Repeat("ө", 5000)})

	got := historyContents(history, true)
	if len(got) != maxHistory {
		t.Fatalf("got %d history entries, want %d", len(got), maxHistory)
	}
	if first := got[0].Parts[0].Text; first != "m"+strconv.Itoa(51-maxHistory) {
		t.Fatalf("the oldest kept entry is %q; the cap must keep the most recent ones", first)
	}
	if n := len([]rune(got[len(got)-1].Parts[0].Text)); n != 5000 {
		t.Fatalf("%d runes of an answer of 5000 reached the model", n)
	}
}

// The history has one budget, spent on the newest turns first; what is cut is
// said in the text the model reads.
func TestHistoryHasABudgetAndSaysWhatWasCut(t *testing.T) {
	half := strings.Repeat("ө", maxHistoryRunes/2+10)
	got := historyContents([]ChatMessage{{Role: "user", Text: "dropped"}, {Role: "user", Text: half}, {Role: "model", Text: half}}, true)
	if len(got) != 2 || got[0].Role != "user" || got[1].Parts[0].Text != half {
		t.Fatalf("%d entries were kept, or not the newest whole", len(got))
	}
	if cutText := got[0].Parts[0].Text; !strings.Contains(cutText, "[20 more characters were left out") {
		t.Fatalf("the cut is not said: …%s", cutText[len(cutText)-120:])
	}
}

// A question carries the documents chat accepts whole.
func TestAQuestionReachesTheModelWhole(t *testing.T) {
	model := &scripted{call: gemini.FunctionCall{Name: "nothing"}}
	s := blindService(t, model)
	prompt := strings.Repeat("a", 4*256<<10) + " THE END"
	if _, err := s.Query(asMember(false), CopilotRequest{Prompt: prompt, WorkspaceID: "workspace-1"}); err != nil {
		t.Fatal(err)
	}
	turns := model.got[0].Contents
	if text := turns[len(turns)-1].Parts[0].Text; !strings.HasSuffix(text, "THE END") {
		t.Fatalf("the question was cut to %d bytes", len(text))
	}
}

func TestTheFallbackSpeaksTheReadersLanguage(t *testing.T) {
	s := &CopilotService{}
	if got := s.localFallback(t.Context(), CopilotRequest{Lang: "en"}).Answer; !strings.HasPrefix(got, "The AI service") {
		t.Errorf("en: %q", got)
	}
	if got := s.localFallback(t.Context(), CopilotRequest{}).Answer; !strings.HasPrefix(got, "AI үйлчилгээ") {
		t.Errorf("mn: %q", got)
	}
}

// Under the local policy the answer carries the deployment's own model's name.
func TestLocalAnswersCarryTheLocalModelsName(t *testing.T) {
	s := blindService(t, &scripted{})
	t.Setenv("AI_DATA_POLICY", "local")
	t.Setenv("AI_LOCAL_MODEL", "qwen3:8b")
	if _, name := s.clientForModel(t.Context(), "", ""); name != "local:qwen3:8b" {
		t.Errorf("the answer is signed %q", name)
	}
}

func TestEscapeLikeNeutralisesWildcards(t *testing.T) {
	cases := map[string]string{
		"100%":      `100\%`,
		"a_b":       `a\_b`,
		`c:\path`:   `c:\\path`,
		`\%`:        `\\\%`,
		"энгийн үг": "энгийн үг",
	}
	for in, want := range cases {
		if got := escapeLike(in); got != want {
			t.Errorf("escapeLike(%q) = %q, want %q", in, got, want)
		}
	}
}

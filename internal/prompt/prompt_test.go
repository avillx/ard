package prompt_test

import (
	"ard/internal/prompt"
	"testing"
)

func TestPublicFunctionsDoNotPanic(t *testing.T) {
	prompt.SummarizationAgent()
	prompt.ActivityLoggerSystemMessage()
	prompt.ActivityLoggerRequestMessage()
	prompt.Compaction()
	prompt.EmptyAnswerCaution()
	prompt.ToolUsageGuide()
	prompt.DefaultAgentProfile()
	prompt.SubAgentGuidance()
	prompt.GetAutonomousGuidance()
	prompt.InterruptionExplanation()
	prompt.PersistentMemory("some memory index")
	prompt.SkillGuidance("some skills")
	prompt.SummaryExplanation("some summary")
	prompt.ExcludedUnsupportedModality("some modality")
	prompt.FileSystemInstruction()
	prompt.UndoneTodosCaution("some todos")
}

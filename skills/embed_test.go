package skillsfs_test

import (
	skillsfs "ard/skills"
	"testing"
)

func TestEmbedNotPanic(t *testing.T) {
	defer func() {
		if p := recover(); p != nil {
			t.Fatalf("skills embedding panics: %v", p)
		}
	}()
	_ = skillsfs.MustSkills()
}

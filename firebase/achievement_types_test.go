package firebase

import "testing"

func TestEmbeddedAchievementTypesLoad(t *testing.T) {
	types, err := loadAchievementTypes()
	if err != nil {
		t.Fatalf("embedded achievement catalog must decode: %v", err)
	}
	if len(types) == 0 {
		t.Fatal("embedded achievement catalog is empty")
	}
}

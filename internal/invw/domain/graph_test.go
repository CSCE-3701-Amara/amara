package domain

import (
	"reflect"
	"testing"
	"time"
)

func TestGraphValidation(t *testing.T) {
	stages := []Stage{}
	for _, id := range []string{"a", "b", "c", "d"} {
		stages = append(stages, Stage{ID: id, Name: id, Type: AssessmentStage, Rule: "manual", ModuleIDs: []string{"module"}, OpensAt: time.Now(), Deadline: time.Now().Add(time.Hour)})
	}
	g := Graph{Stages: stages, Links: []Link{{"a", "b"}, {"a", "c"}, {"b", "d"}, {"c", "d"}}}
	if err := g.Validate(); err != nil {
		t.Fatal(err)
	}
	for _, e := range []Link{{"d", "a"}, {"a", "a"}, {"missing", "a"}, {"a", "b"}} {
		bad := g
		bad.Links = append(append([]Link{}, g.Links...), e)
		if bad.Validate() == nil {
			t.Errorf("accepted invalid edge %+v", e)
		}
	}
}

func TestGraphRejectsOutOfBoundsPosition(t *testing.T) {
	g := Graph{Stages: []Stage{{ID: "a", Name: "a", Type: AssessmentStage, Rule: "manual", ModuleIDs: []string{"module"}, OpensAt: time.Now(), Deadline: time.Now().Add(time.Hour), X: 100001}}}
	if g.Validate() == nil {
		t.Fatal("accepted oversized canvas")
	}
}

func TestGraphStructureReportsIndependentIssues(t *testing.T) {
	g := Graph{
		Stages: []Stage{{ID: "a", X: -1}, {ID: "b", Y: 100001}, {ID: "c"}},
		Links: []Link{{From: "a", To: "b"}, {From: "b", To: "a"},
			{From: "a", To: "b"}, {From: "missing", To: "c"}, {From: "c", To: "c"}},
	}
	counts := map[string]int{}
	for _, issue := range g.StructureIssues() {
		counts[issue.Code]++
	}
	if counts["stage_coordinates"] != 2 || counts["invalid_connection"] != 3 || counts["cycle"] != 2 {
		t.Fatalf("unexpected structural issues: %+v", g.StructureIssues())
	}
	// Repeated calls should produce stable messages and ordering.
	first, second := g.StructureIssues(), g.StructureIssues()
	if !reflect.DeepEqual(first, second) {
		t.Fatalf("unstable issues: %+v vs %+v", first, second)
	}
}

func TestGraphStructureFindsOverlappingCycles(t *testing.T) {
	g := Graph{
		Stages: []Stage{{ID: "a"}, {ID: "b"}, {ID: "c"}, {ID: "d"}},
		Links: []Link{{From: "a", To: "b"}, {From: "b", To: "a"},
			{From: "b", To: "c"}, {From: "c", To: "a"}, {From: "c", To: "d"}},
	}
	var cyclic []Link
	for _, issue := range g.StructureIssues() {
		if issue.Code == "cycle" {
			cyclic = append(cyclic, *issue.Link)
		}
	}
	if !reflect.DeepEqual(cyclic, g.Links[:4]) {
		t.Fatalf("cyclic connections: got %+v, want %+v", cyclic, g.Links[:4])
	}
}

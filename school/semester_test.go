package school

import "testing"

func TestPickSemesterPrefersRequestedOrCurrent(t *testing.T) {
	semesters := []Semester{
		{ID: 1, SemesterCn: "Older"},
		{ID: 2, SemesterCn: "Current", IsLast: true},
	}

	current, err := PickSemester(semesters, 0)
	if err != nil {
		t.Fatal(err)
	}
	if current.ID != 2 {
		t.Fatalf("current semester ID = %d, want 2", current.ID)
	}

	selected, err := PickSemester(semesters, 1)
	if err != nil {
		t.Fatal(err)
	}
	if selected.ID != 1 {
		t.Fatalf("selected semester ID = %d, want 1", selected.ID)
	}
}

func TestPickSemesterFallsBackToHighestID(t *testing.T) {
	semesters := []Semester{
		{ID: 381},
		{ID: 362},
		{ID: 221},
	}

	current, err := PickSemester(semesters, 0)
	if err != nil {
		t.Fatal(err)
	}
	if current.ID != 381 {
		t.Fatalf("current semester ID = %d, want 381", current.ID)
	}
}

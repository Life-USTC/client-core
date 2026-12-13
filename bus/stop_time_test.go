package bus

import "testing"

func TestTimeAt(t *testing.T) {
	// Saturday route 8, trip 7082, East → West → Institute → Gaoxin.
	trip := []*int{new(770), new(780), nil, new(820)}
	gaps := []*int{new(0), nil, nil, new(5), new(10)}
	for _, tc := range []struct {
		name    string
		minutes []*int
		index   int
		want    StopTime
	}{
		{"published", trip, 1, StopTime{Minutes: 780}},
		{"institute", trip, 2, StopTime{Minutes: 800, Estimated: true}},
		{"midnight", gaps, 0, StopTime{Minutes: 0}},
		{"first gap rounds up", gaps, 1, StopTime{Minutes: 3, Estimated: true}},
		{"second gap uses the same bounds", gaps, 2, StopTime{Minutes: 3, Estimated: true}},
		{"equal bounds", []*int{new(1439), nil, new(1439)}, 1, StopTime{Minutes: 1439, Estimated: true}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got, ok := TimeAt(tc.minutes, tc.index); !ok || got != tc.want {
				t.Fatalf("TimeAt = %+v, %v, want %+v, true", got, ok, tc.want)
			}
		})
	}
	if trip[2] != nil || gaps[1] != nil || gaps[2] != nil {
		t.Fatal("an estimate changed a published timetable")
	}
}

func TestTimeAtUnknown(t *testing.T) {
	for _, tc := range []struct {
		name    string
		minutes []*int
		index   int
	}{
		{"no trip", nil, 0},
		{"negative index", []*int{new(0)}, -1},
		{"past last stop", []*int{new(0)}, 1},
		{"no clocks", []*int{nil, nil}, 0},
		{"no earlier clock", []*int{nil, new(20)}, 0},
		{"no later clock", []*int{new(20), nil}, 1},
		{"crosses midnight", []*int{new(1430), nil, new(15)}, 1},
		{"negative bound", []*int{new(-1), nil, new(5)}, 1},
		{"following day", []*int{new(1439), nil, new(1440)}, 1},
		{"invalid exact time", []*int{new(1440)}, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got, ok := TimeAt(tc.minutes, tc.index); ok {
				t.Fatalf("unexpected time %+v", got)
			}
		})
	}
}

package analysis

import "testing"

// Expected outputs are the transformations the tests describe (written by hand from the input),
// not values taken from a reference implementation.
func TestFlashFill(t *testing.T) {
	cases := []struct {
		name     string
		examples []FlashFillExample
		apply    [][]string
		want     []string
	}{
		{
			name:     "full name to initials",
			examples: []FlashFillExample{{Sources: []string{"Иванов Иван Иванович"}, Output: "Иванов И. И."}},
			apply:    [][]string{{"Петров Сергей Андреевич"}, {"Сидорова Анна Борисовна"}},
			want:     []string{"Петров С. А.", "Сидорова А. Б."},
		},
		{
			name:     "iso date to russian",
			examples: []FlashFillExample{{Sources: []string{"2024-01-15"}, Output: "15.01.2024"}},
			apply:    [][]string{{"2025-12-31"}, {"2023-07-04"}},
			want:     []string{"31.12.2025", "04.07.2023"},
		},
		{
			name:     "join first and last name",
			examples: []FlashFillExample{{Sources: []string{"Иван", "Петров"}, Output: "Петров Иван"}},
			apply:    [][]string{{"Анна", "Сидорова"}},
			want:     []string{"Сидорова Анна"},
		},
		{
			name:     "email domain",
			examples: []FlashFillExample{{Sources: []string{"ivan.petrov@alfa.ru"}, Output: "alfa.ru"}},
			apply:    [][]string{{"anna@beta-group.com"}, {"x@mail.gamma.org"}},
			want:     []string{"beta-group.com", "mail.gamma.org"},
		},
		{
			name: "upper case code with two examples",
			examples: []FlashFillExample{
				{Sources: []string{"заказ альфа-17"}, Output: "АЛЬФА"},
				{Sources: []string{"заказ бета-204"}, Output: "БЕТА"},
			},
			apply: [][]string{{"заказ гамма-3"}},
			want:  []string{"ГАММА"},
		},
		{
			name:     "missing piece leaves row empty",
			examples: []FlashFillExample{{Sources: []string{"Иванов Иван Иванович"}, Output: "Иванов И. И."}},
			apply:    [][]string{{"Альфа"}},
			want:     []string{""},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			prog, ok := LearnFlashFill(tc.examples)
			if !ok {
				t.Fatalf("no program learned")
			}
			for i, src := range tc.apply {
				got, _ := prog.Apply(src)
				if got != tc.want[i] {
					t.Errorf("Apply(%q) = %q, want %q", src, got, tc.want[i])
				}
			}
		})
	}
}

func TestFlashFillInconsistentExamples(t *testing.T) {
	_, ok := LearnFlashFill([]FlashFillExample{
		{Sources: []string{"Альфа"}, Output: "1"},
		{Sources: []string{"Бета"}, Output: "2"},
	})
	if ok {
		t.Fatal("expected no program for unrelated examples")
	}
}

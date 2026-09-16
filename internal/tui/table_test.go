package tui

import "testing"

func TestBuildColumns(t *testing.T) {
	tests := []struct {
		name        string
		labelKeys   []string
		width       int
		wantFlex    bool
		wantFixedW  int // only checked when wantFlex is false
		wantNumCols int
	}{
		{
			name:        "no label columns",
			labelKeys:   nil,
			width:       120,
			wantNumCols: 3,
		},
		{
			name:        "labels flex once a width is known",
			labelKeys:   []string{"env", "region", "category1", "category2", "category3", "team"},
			width:       120,
			wantFlex:    true,
			wantNumCols: 9,
		},
		{
			name:        "zero width falls back to a fixed floor",
			labelKeys:   []string{"env"},
			width:       0,
			wantFlex:    false,
			wantFixedW:  minLabelWidth,
			wantNumCols: 4,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cols := buildColumns(tt.labelKeys, tt.width)
			if len(cols) != tt.wantNumCols {
				t.Fatalf("got %d columns, want %d", len(cols), tt.wantNumCols)
			}
			for _, key := range tt.labelKeys {
				found := false
				for _, c := range cols {
					if c.Key() != key {
						continue
					}
					found = true
					if c.IsFlex() != tt.wantFlex {
						t.Errorf("column %q IsFlex() = %v, want %v", key, c.IsFlex(), tt.wantFlex)
					}
					if !tt.wantFlex && c.Width() != tt.wantFixedW {
						t.Errorf("column %q width = %d, want %d", key, c.Width(), tt.wantFixedW)
					}
				}
				if !found {
					t.Errorf("expected column %q not found", key)
				}
			}
		})
	}
}

func TestTargetTableWidth(t *testing.T) {
	tests := []struct {
		name         string
		numLabelCols int
		numCols      int
		width        int
		wantAtLeast  int // the floor, when it should win over width
		wantExactly  int // width itself, when width should win over the floor
	}{
		{
			name:         "generous width passes through unchanged",
			numLabelCols: 2,
			numCols:      5,
			width:        120,
			wantExactly:  120, // floor is 100, well under 120
		},
		{
			name:         "many labels get floored up past a narrow width",
			numLabelCols: 6,
			numCols:      9,
			width:        120,
			wantAtLeast:  144, // floor: 74 fixed + 60 labels + 10 border overhead
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := targetTableWidth(tt.numLabelCols, tt.numCols, tt.width)
			if tt.wantExactly != 0 && got != tt.wantExactly {
				t.Errorf("got %d, want exactly %d", got, tt.wantExactly)
			}
			if tt.wantAtLeast != 0 && got != tt.wantAtLeast {
				t.Errorf("got %d, want floor %d", got, tt.wantAtLeast)
			}
		})
	}
}

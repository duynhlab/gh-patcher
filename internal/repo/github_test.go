package repo

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestParseRawCodeownerFile(t *testing.T) {
	testCases := []struct {
		name     string
		content  string
		expected map[string][]string
	}{
		{
			name:    "Single owner",
			content: "* @owner1\n",
			expected: map[string][]string{
				"*": {"@owner1"},
			},
		},
		{
			name:    "Multiple owners",
			content: "* @owner1 @owner2\n",
			expected: map[string][]string{
				"*": {"@owner1", "@owner2"},
			},
		},
		{
			name:    "Multiple patterns",
			content: "* @owner1\n/subdir/ @owner2\n",
			expected: map[string][]string{
				"*":        {"@owner1"},
				"/subdir/": {"@owner2"},
			},
		},
		{
			name:    "Empty line",
			content: "* @owner1\n\n/subdir/ @owner2\n",
			expected: map[string][]string{
				"*":        {"@owner1"},
				"/subdir/": {"@owner2"},
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			result := parseRawCodeownerFile(tc.content)
			assert.Equal(t, tc.expected, result)
		})
	}
}

func TestGetMissingCodeowners(t *testing.T) {
	testCases := []struct {
		name     string
		current  map[string][]string
		desired  map[string][]string
		expected map[string][]string
	}{
		{
			name:    "No current owners",
			current: map[string][]string{},
			desired: map[string][]string{
				"*": {"@owner1"},
			},
			expected: map[string][]string{
				"*": {"@owner1"},
			},
		},
		{
			name: "All owners present",
			current: map[string][]string{
				"*": {"@owner1"},
			},
			desired: map[string][]string{
				"*": {"@owner1"},
			},
			expected: map[string][]string{},
		},
		{
			name: "Some owners missing",
			current: map[string][]string{
				"*": {"@owner1"},
			},
			desired: map[string][]string{
				"*": {"@owner1", "@owner2"},
			},
			expected: map[string][]string{
				"*": {"@owner2"},
			},
		},
		{
			name: "Different patterns",
			current: map[string][]string{
				"*":        {"@owner1"},
				"/subdir/": {"@owner2"},
			},
			desired: map[string][]string{
				"*":        {"@owner1", "@owner2"},
				"/subdir/": {"@owner1"},
			},
			expected: map[string][]string{
				"*":        {"@owner2"},
				"/subdir/": {"@owner1"},
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			result := getMissingCodeowners(tc.current, tc.desired)
			assert.Equal(t, tc.expected, result)
		})
	}
}

func TestFillCodeowners(t *testing.T) {
	testCases := []struct {
		name     string
		raw      string
		fill     map[string][]string
		expected string
	}{
		{
			name: "Fill single owner",
			raw:  "* @owner1\n* @owner3",
			fill: map[string][]string{
				"*": {"@owner2"},
			},
			expected: "* @owner1 @owner2\n* @owner3\n",
		},
		{
			name: "Fill multiple owners",
			raw:  "* @owner1\n",
			fill: map[string][]string{
				"*": {"@owner2", "@owner3"},
			},
			expected: "* @owner1 @owner2 @owner3\n",
		},
		{
			name: "Fill multiple patterns",
			raw:  "* @owner1\n/subdir/ @owner2\n",
			fill: map[string][]string{
				"*":        {"@owner3"},
				"/subdir/": {"@owner4"},
			},
			expected: "* @owner1 @owner3\n/subdir/ @owner2 @owner4\n",
		},
		{
			name: "Fill non-existent pattern",
			raw:  "* @owner1\n",
			fill: map[string][]string{
				"/subdir/": {"@owner2"},
			},
			expected: "* @owner1\n/subdir/ @owner2\n",
		},
		{
			name: "Fill existing and non-existing patterns",
			raw:  "* @owner1\n/subdir/ @owner2\n",
			fill: map[string][]string{
				"*":        {"@owner3"},
				"/subdir/": {"@owner4"},
				"/other/":  {"@owner5", "@owner6"},
			},
			expected: "* @owner1 @owner3\n/subdir/ @owner2 @owner4\n/other/ @owner5 @owner6\n",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			result := fillCodeowners(tc.raw, tc.fill)
			assert.Equal(t, tc.expected, result)
		})
	}
}

package main

import (
	"reflect"
	"testing"
)

func TestParseAdditionalWords(t *testing.T) {
	testCases := []struct {
		name     string
		input    string
		expected []string
	}{
		{name: "empty", input: "", expected: []string{}},
		{name: "only_whitespace", input: "  \t ", expected: []string{}},
		{name: "only_commas", input: ",,", expected: []string{}},
		{name: "single_word", input: "shipit", expected: []string{"shipit"}},
		{name: "words_are_trimmed", input: " shipit , go for it ", expected: []string{"shipit", "go for it"}},
		{name: "trailing_comma", input: "shipit,", expected: []string{"shipit"}},
		{name: "leading_and_doubled_commas", input: ",shipit,, ,✅", expected: []string{"shipit", "✅"}},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			actual := parseAdditionalWords(testCase.input)
			if !reflect.DeepEqual(testCase.expected, actual) {
				t.Fatalf("expected %q actual %q", testCase.expected, actual)
			}
		})
	}
}

// With a trailing comma in additional-approved-words the word list used to
// gain an empty entry, and a comment of only punctuation counted as approval.
func TestTrailingCommaDoesNotApprovePunctuation(t *testing.T) {
	savedApproved, savedDenied := approvedWords, deniedWords
	defer func() { approvedWords, deniedWords = savedApproved, savedDenied }()
	approvedWords = append([]string{"approved"}, parseAdditionalWords("shipit,")...)
	deniedWords = append([]string{"denied"}, parseAdditionalWords("nope, ,")...)

	for _, body := range []string{"!!", ".", "...", "!", " ", "\n"} {
		if approved, err := isApproved(body); err != nil || approved {
			t.Errorf("isApproved(%q) = %v, %v; want false, nil", body, approved, err)
		}
		if denied, err := isDenied(body); err != nil || denied {
			t.Errorf("isDenied(%q) = %v, %v; want false, nil", body, denied, err)
		}
	}
	if approved, _ := isApproved("shipit!"); !approved {
		t.Error("isApproved(\"shipit!\") = false, want true")
	}
}

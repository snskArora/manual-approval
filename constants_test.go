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

// With additional-words-as-regex set to false, custom words are literal text.
func TestCustomWordsAreMatchedLiterallyWhenRegexIsDisabled(t *testing.T) {
	testCases := []struct {
		name        string
		word        string
		commentBody string
		expected    bool
	}{
		{name: "plus_one", word: "+1", commentBody: "+1", expected: true},
		{name: "plus_one_with_punctuation", word: "+1", commentBody: "+1!", expected: true},
		{name: "plus_one_is_case_insensitive_text", word: "+1 OK", commentBody: "+1 ok", expected: true},
		{name: "thumbs_up_shortcode", word: ":+1:", commentBody: ":+1:", expected: true},
		{name: "question_mark", word: "ship it?", commentBody: "ship it?", expected: true},
		{name: "parentheses", word: "ok (prod)", commentBody: "OK (prod).", expected: true},
		{name: "dot_is_not_a_wildcard", word: "ship.it", commentBody: "shipXit", expected: false},
		{name: "dot_matches_itself", word: "ship.it", commentBody: "ship.it", expected: true},
		{name: "pipe_is_not_alternation", word: "go|anything", commentBody: "anything", expected: false},
		{name: "star_is_not_a_quantifier", word: "a*", commentBody: "aaaa", expected: false},
		{name: "unbalanced_paren_does_not_error", word: "(ok", commentBody: "(ok", expected: true},
	}

	savedApproved, savedDenied, savedAsRegex := approvedWords, deniedWords, additionalWordsAsRegex
	defer func() {
		approvedWords, deniedWords, additionalWordsAsRegex = savedApproved, savedDenied, savedAsRegex
	}()
	additionalWordsAsRegex = false

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			approvedWords = []string{"approved", testCase.word}
			deniedWords = []string{"denied", testCase.word}

			approved, err := isApproved(testCase.commentBody)
			if err != nil {
				t.Fatalf("isApproved returned an error: %v", err)
			}
			if approved != testCase.expected {
				t.Errorf("isApproved(%q) with word %q = %v, want %v", testCase.commentBody, testCase.word, approved, testCase.expected)
			}

			denied, err := isDenied(testCase.commentBody)
			if err != nil {
				t.Fatalf("isDenied returned an error: %v", err)
			}
			if denied != testCase.expected {
				t.Errorf("isDenied(%q) with word %q = %v, want %v", testCase.commentBody, testCase.word, denied, testCase.expected)
			}
		})
	}
}

// The default (additional-words-as-regex true) keeps the behavior from before
// the input existed: custom words are regular expressions.
func TestCustomWordsAreRegexByDefault(t *testing.T) {
	if !additionalWordsAsRegex {
		t.Fatal("additionalWordsAsRegex must default to true to stay backward compatible")
	}

	testCases := []struct {
		name        string
		word        string
		commentBody string
		expected    bool
		expectError bool
	}{
		{name: "plain_word", word: "shipit", commentBody: "ShipIt!", expected: true},
		{name: "optional_space", word: "ship ?it", commentBody: "ship it", expected: true},
		{name: "optional_space_absent", word: "ship ?it", commentBody: "shipit", expected: true},
		{name: "group_alternation", word: "(ok|fine)", commentBody: "fine.", expected: true},
		{name: "dot_is_a_wildcard", word: "ship.it", commentBody: "shipXit", expected: true},
		{name: "plus_one_does_not_match_itself", word: "+1", commentBody: "+1", expected: false},
		{name: "invalid_pattern_is_an_error", word: "(ok", commentBody: "(ok", expectError: true},
	}

	savedApproved, savedDenied := approvedWords, deniedWords
	defer func() { approvedWords, deniedWords = savedApproved, savedDenied }()

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			approvedWords = []string{testCase.word}
			deniedWords = []string{testCase.word}

			approved, err := isApproved(testCase.commentBody)
			if testCase.expectError {
				if err == nil {
					t.Fatalf("isApproved with word %q returned no error", testCase.word)
				}
				return
			}
			if err != nil {
				t.Fatalf("isApproved returned an error: %v", err)
			}
			if approved != testCase.expected {
				t.Errorf("isApproved(%q) with word %q = %v, want %v", testCase.commentBody, testCase.word, approved, testCase.expected)
			}

			denied, err := isDenied(testCase.commentBody)
			if err != nil {
				t.Fatalf("isDenied returned an error: %v", err)
			}
			if denied != testCase.expected {
				t.Errorf("isDenied(%q) with word %q = %v, want %v", testCase.commentBody, testCase.word, denied, testCase.expected)
			}
		})
	}
}
